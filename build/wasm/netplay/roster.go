//go:build ignore

package main

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type asset struct {
	ID, Name string
}

type catalog struct {
	StageFiles       map[string][]string
	Fighters, Stages []asset
}

type roster struct {
	catalog
	file    *os.File
	size    int64
	version string
}

func (r *roster) close() {
	if r != nil && r.file != nil {
		r.file.Close()
		os.Remove(r.file.Name())
	}
}

func (r *roster) serve(w http.ResponseWriter, req *http.Request) {
	http.ServeContent(w, req, "content.zip", time.Time{}, io.NewSectionReader(r.file, 0, r.size))
}

var assetID = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_ .-]{0,79}$`)
var resourceExt = regexp.MustCompile(`(?i)^\.(def|sff|snd|air|cmd|cns|const|st|zss|dat|act|pal|glb|gltf|bin|png|jpg|jpeg|pcx|anim|fnt|ttf)$`)

// Preserve redistribution notices while excluding personal notes in add-ons.
var creditFile = regexp.MustCompile(`(?i)^(licen[cs]es?|copying|credits?|readme|notices?)(\.txt|\.md)?$`)

func fields(f *zip.File) (map[string]string, error) {
	if f.UncompressedSize64 > 2<<20 {
		return nil, fmt.Errorf("definition too large: %s", f.Name)
	}
	h, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer h.Close()
	buf, err := io.ReadAll(io.LimitReader(h, 2<<20+1))
	if err != nil {
		return nil, err
	}
	result := map[string]string{}
	section := ""
	for _, line := range strings.Split(strings.TrimPrefix(string(buf), "\ufeff"), "\n") {
		line, _, _ = strings.Cut(line, ";")
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(line)
			continue
		}
		if section != "[info]" && section != "[files]" && section != "[bgdef]" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if ok {
			result[strings.ToLower(strings.TrimSpace(k))] = strings.Trim(strings.TrimSpace(v), "\"")
		}
	}
	return result, nil
}

// Only read ZIPs chosen on the host. Nothing is extracted into the game directory.
func addPack(w *zip.Writer, src string, seen map[string]bool, budget *uint64) error {
	z, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	if len(z.File) > 4096 {
		return fmt.Errorf("too many files")
	}
	prefix := ""
	folder := ""
	root := ""
	for _, f := range z.File {
		n := strings.TrimSuffix(f.Name, "/")
		if !fs.ValidPath(n) || strings.ContainsAny(n, ":\\\x00") || f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe entry %q", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		parts := strings.Split(n, "/")
		if parts[0] == "chars" || parts[0] == "stages" {
			root = "game"
			continue
		}
		if len(parts) == 1 && strings.EqualFold(path.Ext(n), ".def") {
			id := strings.TrimSuffix(n, path.Ext(n))
			if id != "intro" && id != "ending" && assetID.MatchString(id) {
				info, err := fields(f)
				if err != nil {
					return err
				}
				if info["sprite"] != "" {
					prefix = "chars/" + id + "/"
					folder = id
				}
				if info["spr"] != "" {
					prefix = "stages/"
					folder = id
				}
			}
		}
		if len(parts) == 2 && parts[1] == parts[0]+".def" && assetID.MatchString(parts[0]) {
			prefix = "chars/"
			folder = parts[0]
		}
	}
	if root == "game" {
		prefix = ""
	} else if folder == "" {
		return fmt.Errorf("expected chars/<id>/<id>.def or stages/<id>.def")
	}
	count := 0
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if prefix == "chars/" && !strings.HasPrefix(f.Name, folder+"/") {
			continue
		}
		n := prefix + f.Name
		parts := strings.Split(n, "/")
		if (!resourceExt.MatchString(path.Ext(n)) && !creditFile.MatchString(path.Base(n))) || !((len(parts) >= 3 && parts[0] == "chars" && assetID.MatchString(parts[1])) || (len(parts) >= 2 && parts[0] == "stages")) {
			continue
		}
		for _, part := range parts {
			if strings.EqualFold(part, "save") || strings.HasPrefix(part, ".") || strings.IndexFunc(part, func(r rune) bool { return r < 32 }) >= 0 {
				return fmt.Errorf("unexpected entry %q", n)
			}
		}
		key := strings.ToLower(n)
		if len(n) > 240 || seen[key] {
			return fmt.Errorf("duplicate or oversized path %q", n)
		}
		if f.UncompressedSize64 > *budget || len(seen) >= 10000 {
			return fmt.Errorf("add-ons exceed the file or size limit")
		}
		*budget -= f.UncompressedSize64
		seen[key] = true
		if path.Ext(key) == ".def" && ((len(parts) == 3 && parts[0] == "chars" && parts[2] == parts[1]+".def") || (len(parts) == 2 && parts[0] == "stages")) {
			count++
		}
		h, err := f.Open()
		if err != nil {
			return err
		}
		dst, err := w.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Store})
		if err == nil {
			_, err = io.Copy(dst, io.LimitReader(h, int64(f.UncompressedSize64)+1))
		}
		h.Close()
		if err != nil {
			return err
		}
	}
	if count == 0 {
		return fmt.Errorf("no character or stage definition found")
	}
	return nil
}

func inspectPack(z *zip.Reader, custom map[string]bool) (catalog, error) {
	cat := catalog{StageFiles: make(map[string][]string)}
	files := map[string]bool{}
	for _, entry := range z.File {
		files[entry.Name] = true
	}
	for _, f := range z.File {
		parts := strings.Split(f.Name, "/")
		char := len(parts) == 3 && parts[0] == "chars" && parts[2] == parts[1]+".def"
		stage := len(parts) == 2 && parts[0] == "stages" && strings.HasSuffix(parts[1], ".def")
		if !char && !stage {
			continue
		}
		id := strings.TrimSuffix(parts[1], ".def")
		if !assetID.MatchString(id) {
			return cat, fmt.Errorf("unsupported ID %q", id)
		}
		info, err := fields(f)
		if err != nil {
			return cat, err
		}
		label := info["name"]
		if label == "" || len(label) > 80 || !safeText(label, 80) {
			label = id
		}
		if char && label == "Kung Fu Man" && id == "kfm_zss" {
			label += " (ZSS)"
		}
		if custom[strings.ToLower(f.Name)] {
			required := []string{"spr"}
			if char {
				required = []string{"sprite", "anim"}
			}
			for _, key := range required {
				s := strings.ReplaceAll(info[key], "\\", "/")
				if !files[path.Join(path.Dir(f.Name), s)] && !files[s] {
					return cat, fmt.Errorf("%s needs %s %q", f.Name, key, s)
				}
			}
		}
		if char {
			cat.Fighters = append(cat.Fighters, asset{id, label})
		} else {
			cat.StageFiles[f.Name] = []string{f.Name}
			for _, key := range []string{"spr", "model"} {
				s := strings.ReplaceAll(info[key], "\\", "/")
				if s == "" {
					continue
				}
				for _, name := range []string{s, path.Join(path.Dir(f.Name), s)} {
					if files[name] {
						cat.StageFiles[f.Name] = append(cat.StageFiles[f.Name], name)
						break
					}
				}
			}
			cat.Stages = append(cat.Stages, asset{f.Name, label})
		}
	}
	if len(cat.Fighters) == 0 || len(cat.Stages) == 0 {
		return cat, fmt.Errorf("include at least one fighter and stage")
	}
	sort.SliceStable(cat.Fighters, func(i, j int) bool { return cat.Fighters[i].ID == "kfm" && cat.Fighters[j].ID != "kfm" })
	sort.SliceStable(cat.Stages, func(i, j int) bool {
		return cat.Stages[i].ID == "stages/stage0.def" && cat.Stages[j].ID != "stages/stage0.def"
	})
	return cat, nil
}

func loadRoster(stock, dir string) (*roster, error) {
	z, err := zip.OpenReader(stock)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	file, err := os.CreateTemp("", "ikemen-room-*.zip")
	if err != nil {
		return nil, err
	}
	r := &roster{file: file}
	ok := false
	defer func() {
		if !ok {
			r.close()
		}
	}()
	seen := map[string]bool{}
	out := zip.NewWriter(file)
	for _, f := range z.File {
		seen[strings.ToLower(f.Name)] = true
		if err := out.Copy(f); err != nil {
			return nil, err
		}
	}
	custom := map[string]bool{}
	if dir != "" {
		entries, err := os.ReadDir(dir)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		var budget uint64 = 256 << 20
		for _, entry := range entries {
			if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(entry.Name()), ".zip") {
				continue
			}
			if err := addPack(out, filepath.Join(dir, entry.Name()), seen, &budget); err != nil {
				return nil, fmt.Errorf("%s: %w", entry.Name(), err)
			}
		}
	}
	if err := out.Close(); err != nil {
		return nil, err
	}
	stat, err := file.Stat()
	if err != nil {
		return nil, err
	}
	r.size = stat.Size()
	reader, err := zip.NewReader(file, r.size)
	if err != nil {
		return nil, err
	}
	for _, f := range reader.File[len(z.File):] {
		custom[strings.ToLower(f.Name)] = true
	}
	r.catalog, err = inspectPack(reader, custom)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(file, 0, r.size)); err != nil {
		return nil, err
	}
	r.version = fmt.Sprintf("%x", h.Sum(nil)[:8])
	ok = true
	return r, nil
}
