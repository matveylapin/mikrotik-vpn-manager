package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"reflect"
	"slices"
	"time"
)

type Preview struct {
	State   State
	Policy  string
	Version int64
	Members []string
	Rule    row
	Reason  string
	Expires time.Time
}

type input struct {
	Config
	Policy, Name, Token, IP, From, MAC string
	ID, Version                        int64
	Members                            []string
}

func key() string {
	var data [16]byte
	rand.Read(data[:])
	return hex.EncodeToString(data[:])
}

func (inv Inventory) members(id string) []string {
	members := []string{}

	for _, d := range inv.Devices {
		if d.Policy == id {
			members = append(members, d.IP)
		}
	}

	return members
}

func (v View) current() State {
	if len(v.History) > 0 {
		return v.History[0]
	}

	return State{}
}

func (a *App) refresh() {
	a.mu.Lock()
	defer a.mu.Unlock()
	inv, err := a.inventory()

	if err != nil {
		log.Print(err)
		return
	}

	for _, v := range inv.Policies {
		old := v.current()

		if v.Drift || old.Hours == 0 || old.Mode != "split" || time.Since(old.At) < time.Duration(old.Hours)*time.Hour {
			continue
		}

		s, e := build(old.Config)

		if e == nil && (len(s.Networks)*2 < len(old.Networks) || len(s.Networks) > 2*len(old.Networks)) {
			e = errors.New("size_changed")
		}

		if e == nil {
			_, e = a.applyPolicy(v, s, "scheduled", v.raw)
		}

		if e != nil {
			a.lastErr[v.ID] = e.Error()
			log.Print(e)
		}
	}
}

// View.inspect compares the active RouterOS list with the saved revision
// before every apply, including scheduled refreshes.
func (a *App) applyPolicy(v View, s State, reason string, expected row) (bool, error) {
	if v.Drift || !sameRule(v.raw, expected) {
		return false, errors.New("rule_changed")
	}

	a.progress.start(v.ID)
	defer a.progress.clear()

	old := v.current()
	unchanged := old.ID != 0 && v.Mode == s.Mode && slices.Equal(old.Networks, s.Networks)

	if unchanged && reflect.DeepEqual(old.Config, s.Config) && slices.Equal(old.Skipped, s.Skipped) {
		// Advance the refresh clock without pushing real changes out of history.
		if reason == "scheduled" {
			if err := a.markRefreshed(v.ID, old.ID); err != nil {
				return false, err
			}
		}

		delete(a.lastErr, v.ID)
		a.preview = nil
		return true, nil
	}

	return unchanged, a.persist(v.Policy, s, reason, expected, unchanged)
}

func (a *App) change(path string, in input, inv Inventory) (any, error) {
	v := inv.find(in.Policy)

	switch path {
	case "/api/create":
		if len(inv.Policies) >= 32 || inv.Policies[0].Drift {
			return nil, errors.New("cannot_create")
		}

		p := Policy{ID: key()[:12], Table: inv.Policies[0].Table}
		return nil, a.editPolicy(p, in.Name, true)
	case "/api/assign", "/api/reserve":
		return nil, a.assign(inv, in.IP, in.From, in.Policy, in.MAC, path == "/api/reserve")
	}

	if v == nil || v.current().ID != in.Version || !slices.Equal(in.Members, inv.members(in.Policy)) {
		return nil, errors.New("stale")
	}

	if path == "/api/rename" {
		return nil, a.editPolicy(v.Policy, in.Name, false)
	}

	if v.Drift {
		return nil, errors.New("rule_changed")
	}

	switch path {
	case "/api/preview":
		var state State
		reason := "manual"

		if in.ID > 0 {
			idx := slices.IndexFunc(v.History, func(x State) bool { return x.ID == in.ID })

			if idx < 1 {
				return nil, errors.New("missing")
			}

			state = v.History[idx]
			reason = "rollback"
		} else {
			var err error
			state, err = build(in.Config)

			if err != nil {
				return nil, err
			}
		}

		a.preview = &Preview{state, v.ID, in.Version, in.Members, v.raw, reason, time.Now().Add(10 * time.Minute)}
		a.token = key()
		return map[string]any{"state": state, "token": a.token}, nil
	case "/api/apply":
		p := a.preview

		if p == nil || p.Policy != v.ID || p.Version != in.Version || !slices.Equal(p.Members, in.Members) || time.Now().After(p.Expires) || a.token != in.Token || !sameRule(p.Rule, v.raw) {
			return nil, errors.New("expired")
		}

		unchanged, err := a.applyPolicy(*v, p.State, p.Reason, p.Rule)

		if err != nil {
			return nil, err
		}

		updated, err := a.inventory()
		updated.RouterUnchanged = unchanged
		return updated, err
	}

	return nil, errors.New("missing")
}

func (a *App) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	if r.Method == http.MethodGet && r.URL.Path == "/api/progress" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a.progress.snapshot())
		return
	}

	write := r.Method == "POST" && r.Header.Get("X-VPM") == "1"

	if !write && (r.Method != "GET" || r.URL.Path != "/api/state") {
		http.Error(w, "Method not allowed", 405)
		return
	}

	if !a.mu.TryLock() {
		http.Error(w, "busy", 409)
		return
	}

	defer a.mu.Unlock()
	inv, err := a.inventory()

	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}

	var reply any = inv

	if write {
		var in input

		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 131072)).Decode(&in) != nil {
			http.Error(w, "invalid_list", 400)
			return
		}

		reply, err = a.change(r.URL.Path, in, inv)

		if err == nil && reply == nil {
			reply, err = a.inventory()
		}

		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
	}

	// History summaries keep large CIDR lists out of the dashboard response.
	if view, ok := reply.(Inventory); ok {
		for _, p := range view.Policies {
			for i := range p.History {
				s := &p.History[i]
				s.NetworkCount = len(s.Networks)
				s.Networks = nil
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(reply)
}
