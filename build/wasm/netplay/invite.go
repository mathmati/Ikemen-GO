//go:build ignore

// A temporary, invitation-only playtest. Only a separate loopback instance
// can be exposed. The development lobby and its file picker stay private.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ikemen-engine/ggpo/signaling"
	"golang.org/x/net/websocket"
)

const lifetime = 2 * time.Hour

type playtest struct {
	messages    []message
	nextMessage int
	cup         *tournament
	turn        int
	owner       *viewer
	admin       string
	rules       rules
	assets      *roster
	origin      string
	secret      string
	until       time.Time
	build       string
	queue       *matchQueue
	mu          sync.Mutex
	sessions    map[string]*viewer
	rooms       map[string]*pair
}

type viewer struct {
	removed             bool
	cancelSearch        context.CancelFunc
	muted               bool
	lastMessage         time.Time
	share               bool
	name, fighter, game string
	seen                time.Time
	stats               record
	reserved            string
	searching           bool
	last                time.Time
}

type pair struct {
	feed     *feed
	picks    lineup
	finished bool
	duel     duel
	game     string
	signal   http.Handler
	members  [2]*viewer
	joined   bool
	stream   *bridge
	expires  time.Time
}

func newTest(origin, build string) *playtest {
	return &playtest{
		origin: origin, build: build, admin: rand.Text() + rand.Text(), secret: rand.Text() + rand.Text(), until: time.Now().Add(lifetime),
		queue: newMatchQueue(45 * time.Second), sessions: make(map[string]*viewer), rooms: make(map[string]*pair),
	}
}

func (s *playtest) cookieName() string {
	if strings.HasPrefix(s.origin, "https://") {
		return "__Host-ikemen"
	}
	// Browser cookies share a hostname across loopback ports.
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(s.origin, "http://"))
	return "ikemen-local-" + port
}

func (s *playtest) enter(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128))
	admin := subtle.ConstantTimeCompare(data, []byte(s.admin)) == 1
	if err != nil || (!admin && subtle.ConstantTimeCompare(data, []byte(s.secret)) != 1) {
		http.Error(w, "Invalid invitation", http.StatusForbidden)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("X-Player-Invite", s.secret)
	if c, err := r.Cookie(s.cookieName()); err == nil && s.sessions[c.Value] != nil {
		if s.sessions[c.Value].removed {
			http.Error(w, "This session has been removed", http.StatusForbidden)
			return
		}
		if admin {
			s.owner = s.sessions[c.Value]
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if len(s.sessions) >= 32 {
		http.Error(w, "The invitation is full", http.StatusTooManyRequests)
		return
	}
	id := rand.Text()
	s.sessions[id] = &viewer{stats: record{Player: len(s.sessions) + 1}}
	if admin {
		s.owner = s.sessions[id]
	}
	http.SetCookie(w, &http.Cookie{Name: s.cookieName(), Value: id, Path: "/", Secure: strings.HasPrefix(s.origin, "https://"), HttpOnly: true, SameSite: http.SameSiteStrictMode, Expires: s.until})
	w.WriteHeader(http.StatusNoContent)
}

func newPair(game string, now time.Time) *pair {
	p := &pair{game: game, signal: signaling.NewServer().Handler(), stream: newBridge(), expires: now.Add(2 * time.Minute)}
	p.duel.deadline = now.Add(18 * time.Second)
	return p
}

func (s *playtest) find(w http.ResponseWriter, r *http.Request, v *viewer) {
	key := r.URL.Query().Get("game")
	if !matchKey.MatchString(key) || !strings.HasPrefix(key, s.build+"/") {
		http.Error(w, "Check the game version", http.StatusConflict)
		return
	}
	s.mu.Lock()
	now := time.Now()
	if (s.assets != nil && (s.cup != nil || v.game != key)) || s.rooms[v.reserved].holdsSeats(now) {
		s.mu.Unlock()
		http.Error(w, "Check your fighter selection or current match", http.StatusConflict)
		return
	}
	// Keep recent results available for acknowledgements without charging
	// them against the limit for simultaneous matches.
	active := 0
	for id, room := range s.rooms {
		if !now.Before(room.expires) {
			room.feed.stop()
			delete(s.rooms, id)
		} else if room.holdsSeats(now) {
			active++
		}
	}
	if v.searching || active >= 32 || now.Sub(v.last) < 300*time.Millisecond {
		s.mu.Unlock()
		http.Error(w, "Try again shortly", http.StatusTooManyRequests)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	v.reserved = ""
	v.cancelSearch = cancel
	v.searching = true
	v.last = now
	s.mu.Unlock()
	result, ok := s.queue.match(ctx, key)
	s.mu.Lock()
	v.cancelSearch = nil
	if v.removed {
		ok = false
	}
	v.searching = false
	if ok && !result.CPU {
		room := s.rooms[result.Room]
		if room == nil {
			room = newPair(strings.SplitN(key, "/", 2)[1], time.Now())
			s.rooms[result.Room] = room
		}
		v.reserved = result.Room
		if result.Host {
			room.members[0] = v
		} else {
			room.members[1] = v
		}
	}
	s.mu.Unlock()
	if !ok {
		http.Error(w, "Search cancelled", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// Only the assigned pair may touch their GGPO lobby. Limit it to one guest.
// Treat SDP as opaque and let GGPO handle offers and answers.
func (s *playtest) room(w http.ResponseWriter, r *http.Request, v *viewer) {
	q := r.URL.Query()
	id := q.Get("lobby_id")
	if strings.HasPrefix(r.URL.Path, "/lobby/") {
		id = q.Get("id")
	}
	if r.URL.Path == "/bridge" {
		id = q.Get("room")
	}
	name, hash, _ := strings.Cut(id, "-")
	s.mu.Lock()
	p := s.rooms[name]
	if p == nil || p.finished || !p.duel.started || time.Now().After(p.expires) || (r.URL.Path != "/bridge" && hash != p.game) {
		s.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	host, guest := p.members[0] == v, p.members[1] == v
	seat := 0
	if guest {
		seat = 1
	}
	allowed := false
	switch r.Method + " " + r.URL.Path {
	case "GET /bridge":
		allowed = (host || guest) && id == name
	case "POST /lobby/hostWithId", "GET /lobby/unregisteredPlayers", "GET /lobby/delete":
		allowed = host
	case "GET /lobby/join":
		allowed = guest && !p.joined
	case "POST /offer/post", "GET /answer/get":
		allowed = guest && q.Get("player_id") == "1"
	case "POST /answer/post", "GET /offer/get":
		allowed = host && q.Get("player_id") == "1"
	}
	if !allowed {
		s.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	if r.URL.Path == "/bridge" {
		s.mu.Unlock()
		websocket.Handler(func(c *websocket.Conn) { p.stream.attach(c, seat) }).ServeHTTP(w, r)
		return
	}
	if p.stream.requiresRelay.Load() && r.URL.Path != "/lobby/delete" {
		s.mu.Unlock()
		w.Header().Set("X-Ikemen-Relay", "1")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// Serialize guest assignment until GGPO confirms that the host exists.
	if r.URL.Path == "/lobby/join" {
		defer s.mu.Unlock()
		reply := &joinReply{w, false}
		p.signal.ServeHTTP(reply, r)
		p.joined = reply.ok
		return
	}
	s.mu.Unlock()
	r.Body = http.MaxBytesReader(w, r.Body, 32768)
	p.signal.ServeHTTP(w, r)
}

type joinReply struct {
	http.ResponseWriter
	ok bool
}

func (j *joinReply) WriteHeader(code int) {
	j.ok = code == http.StatusOK
	j.ResponseWriter.WriteHeader(code)
}
func (j *joinReply) Write(data []byte) (int, error) {
	if strings.TrimSpace(string(data)) == "1" {
		j.ok = true
	}
	return j.ResponseWriter.Write(data)
}

func (s *playtest) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Permissions-Policy", "microphone=(), camera=(), geolocation=()")
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; connect-src 'self' "+strings.Replace(s.origin, "http", "ws", 1)+"; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	public := strings.HasPrefix(s.origin, "https://")
	if time.Now().After(s.until) || r.Host != strings.SplitN(s.origin, "//", 2)[1] || (public && r.Header.Get("X-Forwarded-Proto") != "https") {
		http.NotFound(w, r)
		return
	}
	path := r.URL.Path
	if r.Method == "GET" && (path == "/" || path == "/enter.js") {
		if path == "/" {
			http.ServeFile(w, r, "enter.html")
		} else {
			http.ServeFile(w, r, "enter.js")
		}
		return
	}
	origin := r.Header.Get("Origin")
	site := r.Header.Get("Sec-Fetch-Site")
	if (origin != "" && origin != s.origin) || ((r.Method == "POST" || path == "/bridge" || path == "/watch") && origin != s.origin) || (site != "" && site != "none" && site != "same-origin") {
		http.Error(w, "Open the original invitation", http.StatusForbidden)
		return
	}
	if r.Method == "POST" && path == "/enter" {
		s.enter(w, r)
		return
	}
	var v *viewer
	if c, err := r.Cookie(s.cookieName()); err == nil {
		s.mu.Lock()
		v = s.sessions[c.Value]
		removed := v != nil && v.removed
		s.mu.Unlock()
		if removed {
			http.Error(w, "This session has been removed", http.StatusGone)
			return
		}
	}
	if v == nil {
		http.Error(w, "Open the original invitation.", http.StatusForbidden)
		return
	}
	if s.assets != nil {
		switch r.Method + " " + path {
		case "GET /room", "POST /room":
			s.roomState(w, r, v)
			return
		case "GET /watch":
			s.watch(w, r, v)
			return
		case "GET /catalog":
			h.Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(s.assets.catalog)
			return
		case "GET /content.zip", "HEAD /content.zip":
			h.Set("Cache-Control", "private, max-age=3600, no-transform")
			h.Set("ETag", fmt.Sprintf("%q", s.assets.version))
			s.assets.serve(w, r)
			return
		}
	}
	if r.Method == "POST" && path == "/duel" {
		s.duelState(w, r, v)
		return
	}
	if r.Method == "GET" && path == "/standings" {
		s.standings(w, v)
		return
	}
	if r.Method == "POST" && path == "/find" {
		s.find(w, r, v)
		return
	}
	if r.Method == "GET" || r.Method == "HEAD" {
		switch path {
		case "/invite-card.js", "/ikemen.svg", "/tournament.js", "/watch.js", "/chat.js", "/room.js", "/room.css", "/challenge.js", "/find.html", "/find.js", "/find.css", "/tabs.css", "/main.js", "/touch.js", "/loader.js", "/fs-shim.js", "/version.txt", "/wasm_exec.js", "/bridge.js", "/LICENCE.txt", "/NOTICES.txt", "/ikemen.wasm", "/content.zip":
			if path == "/content.zip" || path == "/ikemen.wasm" {
				h.Set("Cache-Control", "private, max-age=3600, no-transform")
			}
			if path == "/ikemen.wasm" {
				h.Set("Content-Type", "application/wasm")
				h.Set("Vary", "Accept-Encoding")
				if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") && r.Header.Get("Range") == "" {
					// Let clients detect an incomplete compressed transfer.
					if f, err := os.Stat("ikemen.wasm.gz"); err == nil {
						h.Set("Content-Length", fmt.Sprint(f.Size()))
					}
					h.Set("Content-Encoding", "gzip")
					http.ServeFile(w, r, "ikemen.wasm.gz")
					return
				}
			}
			if strings.HasSuffix(path, ".js") {
				h.Set("Content-Type", "application/javascript; charset=utf-8")
			}
			if strings.HasSuffix(path, ".css") {
				h.Set("Content-Type", "text/css; charset=utf-8")
			}
			http.ServeFile(w, r, "."+path)
			return
		}
	}
	s.room(w, r, v)
}

func gameServer(test *playtest) *http.Server {
	return &http.Server{Handler: test, ReadHeaderTimeout: 6 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 95 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
}

func main() {
	interactive := flag.Bool("interactive", false, "choose local or internet play")
	addons := flag.String("addons", "", "folder of trusted add-on ZIPs")
	port := flag.Int("port", 0, "loopback port")
	preview := flag.Bool("preview", false, "local browser test")
	flag.Parse()
	data, err := os.ReadFile("version.txt")
	if err != nil {
		log.Fatal(err)
	}
	assets, err := loadRoster("content.zip", *addons)
	if err != nil {
		log.Fatal(err)
	}
	defer assets.close()
	if *interactive {
		fmt.Println("Room content")
		for _, list := range [][]asset{assets.Fighters, assets.Stages} {
			names := []string{}
			for _, item := range list {
				names = append(names, item.Name)
			}
			fmt.Println(strings.Join(names, " / "))
		}
		fmt.Println("Everyone with the link can download these files. Share only trusted content you have permission to distribute.")
	}
	ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		assets.close()
		log.Fatal(err)
	}
	origin := "http://" + ln.Addr().String()
	defer ln.Close()
	if *interactive {
		if err := interactiveHost(ln, origin, strings.TrimSpace(string(data)), assets); err != nil {
			log.Print(err)
			assets.close()
			os.Exit(1)
		}
		return
	}
	fmt.Println(origin)
	if !*preview {
		// Wait for the launcher to confirm the exact public origin before serving.
		if _, err := fmt.Scanln(&origin); err != nil {
			return
		}
		if !regexp.MustCompile("^https://[a-z0-9-]+[.]trycloudflare[.]com$").MatchString(origin) {
			return
		}
	}
	test := newTest(origin, strings.TrimSpace(string(data)))
	test.assets = assets
	fmt.Println(test.origin + "/#" + url.PathEscape(test.secret))
	fmt.Println(test.origin + "/#" + test.admin)
	srv := gameServer(test)
	time.AfterFunc(lifetime, func() { srv.Close() })
	if err := srv.Serve(ln); err != http.ErrServerClosed {
		log.Print("Playtest stopped")
	}
}
