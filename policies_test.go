package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"testing"
)

func testApp(t *testing.T) *App {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "app.db"))

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { db.Close() })
	return &App{router: &router{}, db: db, lastErr: map[string]string{}}
}

func TestLegacyMigrationAndHistoryIsolation(t *testing.T) {
	a := testApp(t)
	_, err := a.db.Exec(`CREATE TABLE history(id INTEGER PRIMARY KEY AUTOINCREMENT,body BLOB NOT NULL);
 INSERT INTO history(body) VALUES('{"Mode":"split","Networks":["1.1.1.1/32"]}')`)

	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err = a.initDB(); err != nil {
			t.Fatal(err)
		}
	}

	p := Policy{ID: "1234", Table: "vpn-table"}

	if err = a.editPolicy(p, "Media", true); err != nil {
		t.Fatal(err)
	}

	for range 23 {
		if err = a.persist(p, State{Config: Config{Mode: "direct"}}, "manual", nil, false); err != nil {
			t.Fatal(err)
		}
	}

	inv, err := a.inventory()

	if err != nil {
		t.Fatal(err)
	}

	if len(inv.Policies) != 2 || len(inv.find("default").History) != 1 || inv.find("default").current().ID != 1 || len(inv.find(p.ID).History) != 20 {
		t.Fatal("history isolation")
	}

	if err = a.editPolicy(p, "Home", false); err != nil {
		t.Fatal(err)
	}

	if h, err := a.history(p.ID); err != nil || len(h) != 20 {
		t.Fatal("rename lost history")
	}
}

func TestMembershipAndPreview(t *testing.T) {
	a := testApp(t)

	if err := a.initDB(); err != nil {
		t.Fatal(err)
	}

	inv, err := a.inventory()

	if err != nil {
		t.Fatal(err)
	}

	in := input{Config: Config{Mode: "full"}, Policy: "default", Members: inv.members("default")}
	_, err = a.change("/api/preview", in, inv)

	if err != nil {
		t.Fatal(err)
	}

	in.Token = a.token
	t.Setenv("PROTECTED_IPS", "192.168.1.99,192.168.1.98")

	if err = a.assign(inv, "192.168.1.99", "", "default", "", false); err == nil {
		t.Fatal("protected IP accepted")
	}

	if err = a.assign(inv, "192.168.1.35", "", "default", inv.Devices[1].MAC, false); err != nil {
		t.Fatal(err)
	}

	inv, err = a.inventory()

	if err != nil {
		t.Fatal(err)
	}

	if _, err = a.change("/api/apply", in, inv); err == nil {
		t.Fatal("stale preview applied")
	}

	in.Members = inv.members("default")

	if _, err = a.change("/api/apply", in, inv); err == nil {
		t.Fatal("preview reused for different devices")
	}

	if err = a.assign(inv, "192.168.1.35", "", "default", inv.Devices[1].MAC, false); err == nil {
		t.Fatal("duplicate assignment")
	}
}

func TestScopedProvisionAndMove(t *testing.T) {
	var requests []row
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			json.NewEncoder(w).Encode([]row{})
			return
		}

		var body row

		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}

		if r.Method == "PATCH" && r.URL.Path != "/rest"+lists+"/*7" {
			t.Error("wrong assignment")
		}

		requests = append(requests, body)
		json.NewEncoder(w).Encode(row{".id": "*1"})
	}))
	defer srv.Close()
	a := testApp(t)
	a.router = &router{srv.URL, "test", "test", srv.Client()}
	r := a.router.scope("123")

	if err := r.provision("vpn-table"); err != nil {
		t.Fatal(err)
	}

	inv := Inventory{Policies: []View{{Policy: Policy{ID: "default"}}, {Policy: Policy{ID: "123"}}}, Devices: []Device{{IP: "192.168.1.25", Policy: "default", entry: "*7"}}}

	if err := a.assign(inv, "192.168.1.25", "default", "123", "", false); err != nil {
		t.Fatal(err)
	}

	if len(requests) != 3 || requests[0]["dst-address-list"] != "vpn-exclusions" || requests[1]["disabled"] != "true" || requests[1]["src-address-list"] != "vpm-123-clients" || requests[2]["list"] != "vpm-123-clients" {
		t.Fatal(requests)
	}
}

func TestExclude(t *testing.T) {
	state, err := build(Config{Mode: "full", Exclude: "8.8.8.8"})

	if err != nil || len(state.Networks) != 32 {
		t.Fatal(err, state.Networks)
	}

	for _, cidr := range state.Networks {
		if netip.MustParsePrefix(cidr).Contains(netip.MustParseAddr("8.8.8.8")) {
			t.Fatal(cidr)
		}
	}

	state, err = build(Config{Mode: "split", Extra: "8.8.8.0/24", Exclude: "8.8.8.128/25"})

	if err != nil || len(state.Networks) != 1 || state.Networks[0] != "8.8.8.0/25" {
		t.Fatal(state, err)
	}

	if _, err = build(Config{Mode: "split", Extra: "8.8.8.0/24", Exclude: "8.8.0.0/16"}); err == nil {
		t.Fatal("empty result accepted")
	}
}

func TestDrift(t *testing.T) {
	r := (&router{}).scope("default")
	rules := []row{
		{"chain": "prerouting", "src-address-list": "vpn-clients", "action": "accept", "in-interface-list": "LAN", "dst-address-list": "vpn-exclusions"},
		{".id": "*1", "comment": "vpn-manager", "action": "mark-routing", "passthrough": "false", "chain": "prerouting", "src-address-list": "vpn-clients", "dst-address-type": "!local", "in-interface-list": "LAN", "dst-address-list": "vpm-a", "new-routing-mark": "vpn-table"},
	}
	entries := map[string][]row{"vpn-exclusions": {{"address": "10.0.0.0/8"}}, "vpm-a": {{"comment": "vpn-manager", "address": "8.8.8.8"}}}
	last := State{Config: Config{Mode: "split"}, ID: 1, Networks: []string{"8.8.8.8/32"}}
	var v View
	v.inspect(r, rules, entries, last)

	if v.Drift {
		t.Fatal("false drift")
	}

	entries["vpm-a"][0]["address"] = "1.1.1.1"
	v.inspect(r, rules, entries, last)

	if !v.Drift {
		t.Fatal("missed manual edit")
	}
}

func TestDemoDataIsOptIn(t *testing.T) {
	t.Setenv("VPM_SAMPLE", "1")
	a := testApp(t)

	for range 2 {
		if err := a.initDB(); err != nil {
			t.Fatal(err)
		}
	}

	inv, err := a.inventory()

	if err != nil || len(inv.Policies) != 3 || len(inv.find("default").History) != 2 || len(inv.Devices) != 6 {
		t.Fatal("demo initialization", err)
	}

	d := inv.Devices[0]

	if err := a.assign(inv, d.IP, d.Policy, d.Policy, d.MAC, true); err != nil {
		t.Fatal(err)
	}

	inv, err = a.inventory()

	if err != nil || inv.Devices[0].Dynamic {
		t.Fatal("failed to reserve demo lease", err)
	}

	real := testApp(t)
	real.router.base = "https://router.invalid"

	if err = real.initDB(); err != nil {
		t.Fatal(err)
	}

	policies, err := real.policies()

	if err != nil || len(policies) != 1 {
		t.Fatal("leaked demo policies", err)
	}
}
