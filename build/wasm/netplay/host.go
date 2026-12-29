//go:build ignore

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

var tunnelOrigin = regexp.MustCompile("https://[a-z0-9-]+[.]trycloudflare[.]com")

func connector() string {
	if runtime.GOOS == "windows" {
		for _, name := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
			root := os.Getenv(name)
			path := filepath.Join(root, "cloudflared", "cloudflared.exe")
			if f, err := os.Stat(path); err == nil && !f.IsDir() && filepath.IsAbs(root) {
				return path
			}
		}
	}
	path, err := exec.LookPath("cloudflared")
	if err != nil || !filepath.IsAbs(path) {
		return ""
	}
	return path
}

// Wait for registration as well as the hostname. Never print connector logs.
func quickTunnel(ctx context.Context, stop context.CancelFunc, children *sync.WaitGroup, local string) (string, error) {
	path := connector()
	if path == "" {
		return "", errors.New("install cloudflared from Cloudflare and restart the host, or choose 1")
	}
	cmd := exec.CommandContext(ctx, path, "tunnel", "--no-autoupdate", "--metrics", "127.0.0.1:0", "--url", local)
	for _, item := range os.Environ() {
		name := strings.ToUpper(item)
		if !strings.HasPrefix(name, "TUNNEL_") && !strings.HasPrefix(name, "CLOUDFLARE_") && !strings.HasPrefix(name, "CF_") {
			cmd.Env = append(cmd.Env, item)
		}
	}
	log, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return "", err
	}
	ready := make(chan string, 1)
	children.Add(1)
	go func() {
		defer children.Done()
		s := bufio.NewScanner(log)
		var origin string
		var registered, sent bool
		for s.Scan() {
			if sent {
				continue
			}
			if u := tunnelOrigin.FindString(s.Text()); u != "" {
				origin = u
			}
			if strings.Contains(s.Text(), "Registered tunnel connection") {
				registered = true
			}
			if registered && origin != "" {
				sent = true
				ready <- origin
			}
		}
		stop()
		cmd.Wait()
	}()
	select {
	case origin := <-ready:
		return origin, nil
	case <-ctx.Done():
		return "", errors.New("the temporary connection closed")
	case <-time.After(90 * time.Second):
		return "", errors.New("timed out waiting for a temporary connection")
	}
}

// Quick Tunnel registration can finish several minutes before the public
// name resolves. Recreating the tunnel would restart that wait.
func landingTimeout(origin string) time.Duration {
	if origin != "" && tunnelOrigin.FindString(origin) == origin {
		return 18 * time.Minute
	}
	return 3 * time.Minute
}

// Check the public landing page before showing an invitation. The probe
// never sends the secret or follows redirects.
func reachable(ctx context.Context, origin string) bool {
	client := http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	timeout := landingTimeout(origin)
	limit, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	started := time.Now()
	nextNotice := time.Minute
	delay := 3 * time.Second
	for {
		req, err := http.NewRequestWithContext(limit, "GET", origin+"/", nil)
		if err != nil {
			return false
		}
		if r, err := client.Do(req); err == nil {
			body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
			r.Body.Close()
			if err == nil && r.StatusCode == http.StatusOK && strings.Contains(string(body), "Open the full invitation link") {
				return true
			}
		}
		if elapsed := time.Since(started); elapsed >= nextNotice && timeout > 3*time.Minute {
			fmt.Printf("Waiting for the public game address (%d of %d minutes). Press Enter to stop.\n",
				int(elapsed/time.Minute), int(timeout/time.Minute))
			nextNotice += time.Minute
			delay = 10 * time.Second
		}
		select {
		case <-limit.Done():
			return false
		case <-time.After(delay):
		}
	}
}

func interactiveHost(ln net.Listener, origin, version string, assets *roster) error {
	fmt.Println("IKEMEN GO  /  QUICK MATCH")
	in := bufio.NewScanner(os.Stdin)
	choice := "1"
	if *studioMode {
		fmt.Println("Local studio only. Use separate browser profiles and let both fighters opt into video.")
	} else {
		fmt.Println("1  This PC only. Use two separate browsers or browser profiles.")
		fmt.Println("2  Internet test via Cloudflare. Anyone with the full link can join.")
		fmt.Println("   Cloudflare handles traffic. Direct play can reveal your IP to your opponent.")
		fmt.Println("   If a direct connection fails, the host relays the game and chat.")
		fmt.Println("Choose 1 or 2, then press Enter. Press Enter alone to cancel.")
		if !in.Scan() {
			return nil
		}
		choice = strings.TrimSpace(in.Text())
		if choice != "1" && choice != "2" {
			return nil
		}
	}

	ctx, interrupt := signal.NotifyContext(context.Background(), os.Interrupt)
	defer interrupt()
	ctx, stop := context.WithTimeout(ctx, lifetime)
	// Let CommandContext close and reap the connector before the host exits.
	var children sync.WaitGroup
	defer children.Wait()
	defer stop()
	go func() {
		in.Scan()
		stop()
	}()
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		last := time.Now().Unix()
		for {
			select {
			case <-ctx.Done():
				return
			case t := <-ticker.C:
				if t.Unix()-last > 55 || t.Unix() < last-2 {
					stop()
					return
				}
				last = t.Unix()
			}
		}
	}()
	if choice == "2" {
		fmt.Println("Starting a temporary connection. Press Enter to stop.")
		var err error
		origin, err = quickTunnel(ctx, stop, &children, origin)
		if err != nil {
			return err
		}
	}
	game := newTest(origin, version)
	game.assets = assets
	srv := gameServer(game)
	defer srv.Close()
	go func() {
		srv.Serve(ln)
		stop()
	}()
	if choice == "2" {
		fmt.Println("Checking the public game address. This can take several minutes. Keep this window open.")
	}
	if !reachable(ctx, origin) {
		if ctx.Err() != nil {
			fmt.Println("Host stopped.")
			return nil
		}
		return errors.New("the game did not become reachable, so the host stopped")
	}
	if *studioMode {
		view, err := game.startStudio()
		if err != nil {
			return err
		}
		defer view.Close()
	}
	deadline, _ := ctx.Deadline()
	fmt.Println("Organiser link for the host only. Keep this private.")
	fmt.Println(origin + "/#" + game.admin)
	fmt.Println("Player invitation. Share this link with trusted friends.")
	fmt.Println(origin + "/#" + game.secret)
	fmt.Println("Use Copy invite or QR in the game to share only the player link.")
	fmt.Println("Choose Fight for quick play or open registration for a tournament.")
	fmt.Println("Press Enter to stop. Expires at", deadline.Local().Format("15:04:05 MST"))
	<-ctx.Done()
	fmt.Println("Host stopped.")
	return nil
}
