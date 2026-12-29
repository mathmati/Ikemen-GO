//go:build ignore

package main

import (
	"archive/zip"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func testZip(t *testing.T, file string, files map[string]string) {
	t.Helper()
	h, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(h)
	for name, data := range files {
		dst, e := w.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = dst.Write([]byte(data)); e != nil {
			t.Fatal(e)
		}
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	h.Close()
}

func TestRoster(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		valid bool
	}{
		{"folder", map[string]string{"extra/extra.def": "[Info]\nName = Guest\n[Files]\nsprite=a.sff\nanim=a.air", "extra/a.sff": "a", "extra/a.air": "b", "extra/note.txt": "private", "misc/misc.sff": "private", "extra/license.txt": "credit"}, true},
		{"bare", map[string]string{"extra.def": "[Files]\nsprite=a.sff\nanim=a.air", "a.sff": "a", "a.air": "b"}, true},
		{"stage", map[string]string{"stages/y.def": "[BGDef]\nspr = stages/y.sff", "stages/y.sff": "s", "save/personal.sff": "private", "external/script/main.lua": "private"}, true},
		{"duplicate", map[string]string{"chars/kfm/kfm.def": "x"}, false},
		{"traversal", map[string]string{"chars/../x": "foo"}, false},
		{"missing", map[string]string{"chars/test/test.def": "[Files]\nsprite=gone.sff"}, false},
		{"empty", map[string]string{"save/private.txt": "s"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			base := filepath.Join(root, "stock.zip")
			add := filepath.Join(root, "add")
			os.Mkdir(add, 0700)
			testZip(t, base, map[string]string{"chars/kfm/kfm.def": "[Info]\nname = KFM", "stages/stage0.def": "[Info]\nname = Test"})
			testZip(t, filepath.Join(add, "extra.zip"), tc.files)
			r, err := loadRoster(base, add)
			if !tc.valid {
				if err == nil {
					r.close()
					t.Fatal("accepted invalid pack")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer r.close()
			if tc.name == "stage" && len(r.StageFiles["stages/y.def"]) != 2 {
				t.Fatal("stage prefetch missing")
			}
			if len(r.Stages)+len(r.Fighters) != 3 {
				t.Fatal(r.catalog)
			}
			z, err := zip.NewReader(r.file, r.size)
			if err != nil {
				t.Fatal(err)
			}
			credited := false
			for _, item := range z.File {
				if item.Name == "chars/extra/license.txt" {
					credited = true
				}
				if item.Name == "chars/extra/note.txt" || item.Name == "chars/misc/misc.sff" {
					t.Fatal("unrelated file")
				}
				if item.Name == "save/personal.sff" || item.Name == "external/script/main.lua" {
					t.Fatal("leaked file")
				}
			}
			if tc.name == "folder" && !credited {
				t.Fatal("missing licence")
			}
			w := httptest.NewRecorder()
			req := httptest.NewRequest("GET", "/content.zip", nil)
			req.Header.Set("Range", "bytes=0-3")
			r.serve(w, req)
			if w.Code != 206 || w.Body.String() != "PK\x03\x04" {
				t.Fatal("missing partial access")
			}
		})
	}
}
