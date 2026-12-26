package main

import (
	"crypto/subtle"
	"database/sql"
	"embed"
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
	Mode    string
	Sites   []string
	Extra   string
	Exclude string
	Hours   int
}

type SkippedNetwork struct {
	Site string
	CIDR string
}

type State struct {
	Config
	Networks     []string
	Skipped      []SkippedNetwork `json:"Skipped,omitempty"`
	NetworkCount int              `json:"NetworkCount,omitempty"`
	At           time.Time
	Reason       string
	ID           int64
}

type App struct {
	progress applyProgress
	mu       sync.Mutex
	db       *sql.DB
	router   *router
	preview  *Preview
	token    string
	lastErr  map[string]string
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}

	return d
}

func parse(raw string) ([]string, error) {
	return parseNetworks(raw, nil)
}

func parseNetworks(raw string, skipBroad func(string)) ([]string, error) {
	parts := strings.FieldsFunc(raw, func(c rune) bool { return strings.ContainsRune(", \t\r\n", c) })

	if len(parts) == 0 || len(parts) > 5000 {
		return nil, errors.New("invalid_list")
	}

	networks := parts[:0]

	for _, x := range parts {
		if !strings.Contains(x, "/") {
			x += "/32"
		}

		p, e := netip.ParsePrefix(x)

		if e != nil || !p.Addr().Is4() || p.Masked() != p {
			return nil, fmt.Errorf("invalid_network: %.50s", x)
		}

		if p.Bits() < 8 && skipBroad != nil {
			skipBroad(p.String())
			continue
		}

		if p.Bits() < 8 || !p.Addr().IsGlobalUnicast() || p.Addr().IsPrivate() {
			return nil, fmt.Errorf("invalid_network: %.50s", x)
		}

		networks = append(networks, p.String())
	}

	if len(networks) == 0 {
		return nil, errors.New("no_usable_networks")
	}

	slices.Sort(networks)
	return slices.Compact(networks), nil
}

var source = "https://iplist.opencck.org/"

func build(c Config) (State, error) {
	s := State{Config: c, Networks: []string{}}

	if !slices.Contains([]int{0, 6, 12, 24}, c.Hours) || !slices.Contains([]string{"direct", "split", "full"}, c.Mode) {
		return s, errors.New("invalid_mode")
	}

	if c.Mode == "full" {
		var err error
		s.Networks, err = exclude([]string{"0.0.0.0/0"}, c.Exclude)
		return s, err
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

		networks, e := parseNetworks(string(b), func(cidr string) {
			s.Skipped = append(s.Skipped, SkippedNetwork{Site: site, CIDR: cidr})
		})

		if e != nil {
			return s, fmt.Errorf("%w: %s", e, site)
		}

		raw.WriteString("\n")
		raw.WriteString(strings.Join(networks, ","))
	}

	var e error
	s.Networks, e = parse(raw.String())

	if e == nil {
		s.Networks, e = exclude(s.Networks, c.Exclude)
	}

	return s, e
}

func main() {
	a := &App{router: newRouter(), lastErr: map[string]string{}}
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

	if e = a.initDB(); e != nil {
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
