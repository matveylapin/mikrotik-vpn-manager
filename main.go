package main

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed web/dist
var web embed.FS

type Config struct {
	Mode  string
	Sites []string
	Extra string
	Hours int
}

type State struct {
	Config
	Networks []string
	At       time.Time
	Reason   string
	ID       int64
}

type App struct {
	mu      sync.Mutex
	db      *sql.DB
	router  *router
	preview *State
	token   string
	lastErr string
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}

	return d
}

func parse(raw string) ([]string, error) {
	parts := strings.FieldsFunc(raw, func(c rune) bool { return strings.ContainsRune(", \t\r\n", c) })

	if len(parts) == 0 || len(parts) > 5000 {
		return nil, errors.New("invalid_list")
	}

	for i, x := range parts {
		if !strings.Contains(x, "/") {
			x += "/32"
		}

		p, e := netip.ParsePrefix(x)

		if e != nil || !p.Addr().Is4() || p.Bits() < 8 || !p.Addr().IsGlobalUnicast() || p.Addr().IsPrivate() || p.Masked() != p {
			return nil, fmt.Errorf("invalid_network: %.50s", x)
		}

		parts[i] = p.String()
	}

	slices.Sort(parts)
	return slices.Compact(parts), nil
}

var source = "https://iplist.opencck.org/"

func build(c Config) (State, error) {
	s := State{Config: c, Networks: []string{}}

	if !slices.Contains([]int{0, 6, 12, 24}, c.Hours) || !slices.Contains([]string{"direct", "split", "full"}, c.Mode) {
		return s, errors.New("invalid_mode")
	}

	if c.Mode != "split" {
		return s, nil
	}

	var raw strings.Builder
	raw.WriteString(c.Extra)

	if len(c.Sites) > 20 {
		return s, errors.New("too_many_sites")
	}

	client := http.Client{Timeout: 15 * time.Second}

	for _, site := range c.Sites {
		if !strings.Contains(site, ".") || len(site) > 100 || strings.Trim(site, "abcdefghijklmnopqrstuvwxyz0123456789.-") != "" {
			return s, errors.New("invalid_domain")
		}

		res, e := client.Get(source + "?format=comma&data=cidr4&site=" + url.QueryEscape(site))

		if e != nil {
			return s, fmt.Errorf("iplist_error: %s: %w", site, e)
		}

		b, e := io.ReadAll(io.LimitReader(res.Body, 250001))
		res.Body.Close()

		if e != nil || len(b) > 250000 || res.StatusCode != 200 {
			return s, fmt.Errorf("iplist_error: %s (%d)", site, res.StatusCode)
		}

		if _, e = parse(string(b)); e != nil {
			return s, fmt.Errorf("%w: %s", e, site)
		}

		raw.WriteString("\n")
		raw.Write(b)
	}

	var e error
	s.Networks, e = parse(raw.String())
	return s, e
}

func (a *App) history() ([]State, error) {
	rows, e := a.db.Query("SELECT id, body FROM history ORDER BY id DESC LIMIT 20")

	if e != nil {
		return nil, e
	}

	defer rows.Close()
	h := []State{}

	for rows.Next() {
		var s State
		var b []byte
		var id int64

		if e = rows.Scan(&id, &b); e != nil {
			return nil, e
		}

		if e = json.Unmarshal(b, &s); e != nil {
			return nil, e
		}

		s.ID = id
		h = append(h, s)
	}

	return h, rows.Err()
}

func (a *App) save(s State, reason string) error {
	s.At = time.Now()
	s.Reason = reason
	b, e := json.Marshal(s)

	if e != nil {
		return e
	}

	tx, e := a.db.Begin()

	if e != nil {
		return e
	}

	defer tx.Rollback()

	if _, e = tx.Exec("INSERT INTO history(body) VALUES(?)", b); e != nil {
		return e
	}

	if _, e = tx.Exec("DELETE FROM history WHERE id <= (SELECT max(id)-20 FROM history)"); e != nil {
		return e
	}

	if e = a.router.apply(s); e != nil {
		return e
	}

	a.lastErr = ""
	a.preview = nil

	if e = tx.Commit(); e != nil {
		return fmt.Errorf("history_failed: %w", e)
	}

	return nil
}

func (a *App) refresh() {
	a.mu.Lock()
	defer a.mu.Unlock()
	h, e := a.history()

	if e != nil || len(h) == 0 {
		return
	}

	old := h[0]

	if old.Hours == 0 || old.Mode != "split" || time.Since(old.At) < time.Duration(old.Hours)*time.Hour {
		return
	}

	s, e := build(old.Config)

	if e == nil {
		if len(s.Networks)*2 < len(old.Networks) || len(s.Networks) > 2*len(old.Networks) {
			e = errors.New("size_changed")
		} else {
			e = a.save(s, "scheduled")
		}
	}

	if e != nil {
		a.lastErr = e.Error()
		log.Print(e)
	}
}

func (a *App) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	if !a.mu.TryLock() {
		http.Error(w, "busy", 409)
		return
	}

	defer a.mu.Unlock()
	h, e := a.history()

	if e != nil {
		http.Error(w, e.Error(), 500)
		return
	}

	var current State

	if len(h) > 0 {
		current = h[0]
	}

	if r.Method == "POST" && r.Header.Get("X-VPM") == "1" {
		var in struct {
			Config
			Token       string
			ID, Version int64
		}

		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&in) != nil || in.Version != current.ID {
			http.Error(w, "stale", 409)
			return
		}

		switch r.URL.Path {
		case "/api/preview":
			a.preview = nil
			var s State
			s, e = build(in.Config)

			if e == nil {
				a.preview = &s
				var key [16]byte
				rand.Read(key[:])
				a.token = hex.EncodeToString(key[:])
				json.NewEncoder(w).Encode(map[string]any{"state": s, "token": a.token})
				return
			}

		case "/api/apply":
			if a.preview == nil || a.token != in.Token {
				http.Error(w, "expired", 409)
				return
			}

			e = a.save(*a.preview, "manual")

		case "/api/rollback":
			i := slices.IndexFunc(h, func(x State) bool { return x.ID == in.ID })

			if i < 1 {
				http.Error(w, "missing", 400)
				return
			}

			e = a.save(h[i], "rollback")

		default:
			http.NotFound(w, r)
			return
		}

		if e != nil {
			http.Error(w, e.Error(), 502)
			return
		}

		h, e = a.history()

		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
	} else if r.Method != "GET" || r.URL.Path != "/api/state" {
		http.Error(w, "Method not allowed", 405)
		return
	}

	status := "demo"
	mode := ""

	if a.router.base != "" {
		x, err := a.router.rule()

		if err != nil {
			status = err.Error()
		} else {
			status = "RouterOS"
			mode = "split"

			if x["disabled"] == "true" {
				mode = "direct"
			} else if x["dst-address-list"] == "vpm-full" {
				mode = "full"
			}
		}
	}

	json.NewEncoder(w).Encode(map[string]any{"history": h, "status": status, "mode": mode, "error": a.lastErr})
}

func main() {
	a := &App{router: newRouter()}
	addr := env("LISTEN", "127.0.0.1:8787")
	pass := os.Getenv("ADMIN_PASSWORD")

	if a.router.base != "" {
		u, e := url.Parse(a.router.base)

		if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || a.router.password == "" || a.router.user == "" {
			log.Fatal("Check ROUTER_URL (HTTPS), ROUTER_USER and ROUTER_PASSWORD")
		}
	}

	if (a.router.base != "" || !strings.HasPrefix(addr, "127.0.0.1:")) && len(pass) < 12 {
		log.Fatal("ADMIN_PASSWORD must be at least 12 characters")
	}

	dbPath := env("DB_PATH", "vpn.db")

	if a.router.base == "" {
		dbPath += ".demo"
	}

	db, e := sql.Open("sqlite", dbPath)

	if e != nil {
		log.Fatal(e)
	}

	defer db.Close()
	a.db = db

	if _, e = db.Exec("CREATE TABLE IF NOT EXISTS history(id INTEGER PRIMARY KEY AUTOINCREMENT,body BLOB NOT NULL)"); e != nil {
		log.Fatal(e)
	}

	go func() {
		for range time.Tick(10 * time.Minute) {
			a.refresh()
		}
	}()

	dist, _ := fs.Sub(web, "web/dist")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(dist))
	mux.HandleFunc("/api/", a.api)
	srv := http.Server{Addr: addr, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")

		if pass == "" && r.Host != addr && r.Host != "localhost:"+strings.TrimPrefix(addr, "127.0.0.1:") {
			http.Error(w, "Invalid host", 403)
			return
		}

		if pass != "" {
			user, p, _ := r.BasicAuth()

			if user != "admin" || subtle.ConstantTimeCompare([]byte(p), []byte(pass)) != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="VPN Manager"`)
				http.Error(w, "Login required", 401)
				return
			}
		}

		mux.ServeHTTP(w, r)
	})}
	log.Printf("Listening on %s (demo=%t)", addr, a.router.base == "")
	log.Fatal(srv.ListenAndServe())
}
