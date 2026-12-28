//go:build ignore

// Serve the optional two-browser build and GGPO lobby on one loopback origin.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/ikemen-engine/ggpo/signaling"
)

func main() {
	port := flag.Int("port", 8080, "loopback port (0 to choose an available port)")
	flag.Parse()
	ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatal(err)
	}
	address := ln.Addr().String()
	origin := "http://" + address
	lobby := signaling.NewServer().Handler()
	queue := newMatchQueue(12 * time.Second)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		site := r.Header.Get("Sec-Fetch-Site")
		if r.Host != address || (site != "" && site != "none" && site != "same-origin") ||
			(r.Header.Get("Origin") != "" && r.Header.Get("Origin") != origin) {
			http.Error(w, "Loopback only", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		switch r.URL.Path {
		case "/":
			http.ServeFile(w, r, "index.html")
		case "/find":
			queue.ServeHTTP(w, r)
		case "/find.html", "/find.js", "/find.css", "/tabs.css", "/main.js", "/wasm_exec.js", "/fs-shim.js", "/loader.js", "/touch.js", "/version.txt", "/content.zip", "/LICENCE.txt":
			http.ServeFile(w, r, "."+r.URL.Path)
		case "/ikemen.wasm":
			w.Header().Set("Content-Type", "application/wasm")
			http.ServeFile(w, r, "ikemen.wasm")
		default:
			r.Body = http.MaxBytesReader(w, r.Body, 65536)
			lobby.ServeHTTP(w, r)
		}
	})
	fmt.Println(origin)
	server := http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	log.Fatal(server.Serve(ln))
}
