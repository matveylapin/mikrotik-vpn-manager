package main

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
)

const leases = "/ip/dhcp-server/lease"

type Device struct {
	IP, Name, MAC, Policy     string
	Bound, Dynamic, Protected bool
	entry, lease              string
}

type View struct {
	Policy
	Mode, Clients, Rule, Error string
	History                    []State
	Count                      int
	Drift                      bool
	raw                        row
}

type Inventory struct {
	RouterUnchanged bool `json:"RouterUnchanged,omitempty"`
	Policies        []View
	Devices         []Device
	Exclusions      []string
	Demo            bool
}

func (r *router) rows(path string) ([]row, error) {
	var rows []row
	err := r.call("GET", path, nil, &rows)
	return rows, err
}

func (r policyRouter) provision(table string) error {
	rules, err := r.rows(mangle)

	if err != nil {
		return err
	}

	for _, x := range rules {
		if x["comment"] == r.comment || x["src-address-list"] == r.clients || x["comment"] == r.comment+"-bypass" {
			return errors.New("foreign_entries")
		}
	}

	entries, err := r.rows(lists + "?.proplist=list")

	if err != nil {
		return err
	}

	for _, x := range entries {
		if strings.HasPrefix(x["list"], r.prefix) {
			return errors.New("foreign_entries")
		}
	}

	var bypass row
	err = r.call("PUT", mangle, row{"chain": "prerouting", "action": "accept", "in-interface-list": "LAN", "src-address-list": r.clients, "dst-address-list": "vpn-exclusions", "comment": r.comment + "-bypass"}, &bypass)

	if err != nil {
		return err
	}

	err = r.call("PUT", mangle, row{"chain": "prerouting", "action": "mark-routing", "in-interface-list": "LAN", "src-address-list": r.clients, "dst-address-type": "!local", "dst-address-list": r.prefix + "a", "new-routing-mark": table, "passthrough": "false", "disabled": "true", "comment": r.comment}, nil)

	if err != nil && bypass[".id"] != "" {
		return errors.Join(err, r.call("DELETE", mangle+"/"+bypass[".id"], nil, nil))
	}

	return err
}

func (a *App) inventory() (Inventory, error) {
	inv := Inventory{Demo: a.router.base == "", Devices: []Device{}, Exclusions: []string{}}
	policies, err := a.policies()

	if err != nil {
		return inv, err
	}

	devices := map[string]Device{}
	groups := map[string]string{}
	entries := map[string][]row{}
	var rules []row

	if inv.Demo {
		inv.Exclusions = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}
		rows, e := a.db.Query("SELECT ip,name,policy,ip NOT IN (SELECT ip FROM demo_reservations) FROM demo_devices")

		if e != nil {
			return inv, e
		}

		defer rows.Close()

		for rows.Next() {
			var d Device

			if e = rows.Scan(&d.IP, &d.Name, &d.Policy, &d.Dynamic); e != nil {
				return inv, e
			}

			d.Bound = d.Name != ""
			d.Dynamic = d.Dynamic && d.Bound

			if d.Bound {
				addr := netip.MustParseAddr(d.IP).As4()
				d.MAC = fmt.Sprintf("02:00:%02X:%02X:%02X:%02X", addr[0], addr[1], addr[2], addr[3])
				d.lease = d.IP
			}

			devices[d.IP] = d
		}

		if e = rows.Err(); e != nil {
			return inv, e
		}
	} else {
		rules, err = a.router.rows(mangle)

		if err != nil {
			return inv, err
		}

		all, e := a.router.rows(lists + "?.proplist=.id,list,address,comment,disabled,dynamic")

		if e != nil {
			return inv, e
		}

		for _, x := range all {
			entries[x["list"]] = append(entries[x["list"]], x)

			if x["list"] == "vpn-exclusions" && x["disabled"] != "true" {
				inv.Exclusions = append(inv.Exclusions, x["address"])
			}
		}

		dhcp, e := a.router.rows(leases + "?.proplist=.id,address,active-address,mac-address,host-name,status,dynamic,disabled")

		if e != nil {
			return inv, e
		}

		for _, x := range dhcp {
			ip := x["address"]

			if x["active-address"] != "" {
				ip = x["active-address"]
			}

			if !validClient(ip) || x["disabled"] == "true" {
				continue
			}

			devices[ip] = Device{IP: ip, Name: x["host-name"], MAC: x["mac-address"], Bound: x["status"] == "bound", Dynamic: x["dynamic"] == "true", lease: x[".id"]}
		}
	}

	for _, p := range policies {
		r := a.router.scope(p.ID)
		groups[r.clients] = p.ID
		v := View{Policy: p, Clients: r.clients, Rule: r.comment, Mode: "direct", Error: a.lastErr[p.ID]}
		v.History, err = a.history(p.ID)

		if err != nil {
			return inv, err
		}

		var last State

		if len(v.History) > 0 {
			last = v.History[0]
			v.Mode = last.Mode
			v.Count = len(last.Networks)
		}

		if inv.Demo {
			v.Table = "vpn-table"
		} else {
			v.inspect(r, rules, entries, last)
		}

		inv.Policies = append(inv.Policies, v)
	}

	for name, id := range groups {
		for _, x := range entries[name] {
			ip := strings.TrimSuffix(x["address"], "/32")

			if !validClient(ip) || x[".id"] == "" || x["dynamic"] == "true" || x["disabled"] == "true" {
				return inv, errors.New("invalid_clients")
			}

			d := devices[ip]

			if d.Policy != "" {
				return inv, errors.New("duplicate_client")
			}

			d.IP, d.Policy, d.entry = ip, id, x[".id"]

			if d.Name == "" {
				d.Name = x["comment"]
			}

			devices[ip] = d
		}
	}

	for _, d := range devices {
		d.Protected = protected(d.IP)

		if d.Protected && d.Policy != "" {
			inv.find(d.Policy).Drift = true
		}

		inv.Devices = append(inv.Devices, d)
	}

	slices.SortFunc(inv.Devices, func(a, b Device) int { return netip.MustParseAddr(a.IP).Compare(netip.MustParseAddr(b.IP)) })
	return inv, nil
}

func (v *View) inspect(r policyRouter, rules []row, entries map[string][]row, last State) {
	bypass := false
	found := 0

	for _, x := range rules {
		if x["src-address-list"] == r.clients && x["action"] == "accept" && x["chain"] == "prerouting" && x["in-interface-list"] == "LAN" && x["dst-address-list"] == "vpn-exclusions" && x["disabled"] != "true" {
			bypass = true
		}

		if x["comment"] != r.comment {
			continue
		}

		found++
		v.raw = x

		if !bypass || !hasExclusions(entries["vpn-exclusions"]) || r.validate(x) != nil || (v.Table != "" && v.Table != x["new-routing-mark"]) {
			v.Drift = true
		}

		v.Table = x["new-routing-mark"]
	}

	if found != 1 {
		v.Drift = true
		v.Mode = "unknown"
		return
	}

	v.Mode = "split"
	active := v.raw["dst-address-list"]

	if v.raw["disabled"] == "true" {
		v.Mode = "direct"
	} else if active == r.prefix+"full" || active == r.prefix+"full-alt" {
		v.Mode = "full"
	}

	if last.ID != 0 && last.Mode != v.Mode {
		v.Drift = true
	}

	v.Count = 0

	if v.Mode == "direct" {
		return
	}

	actual := []string{}

	for _, x := range entries[active] {
		if x["comment"] != r.comment || x["disabled"] == "true" {
			v.Drift = true
		}

		actual = append(actual, strings.TrimSuffix(x["address"], "/32"))
	}

	v.Count = len(actual)
	expected := []string{}

	for _, ip := range last.Networks {
		expected = append(expected, strings.TrimSuffix(ip, "/32"))
	}

	if v.Mode == "full" && len(expected) == 0 && last.Exclude == "" {
		expected = []string{"0.0.0.0/0"}
	}

	slices.Sort(expected)
	slices.Sort(actual)

	if len(actual) == 0 || !slices.Equal(expected, actual) {
		v.Drift = true
	}
}

func hasExclusions(rows []row) bool {
	return slices.ContainsFunc(rows, func(x row) bool { return x["disabled"] != "true" })
}

func validClient(ip string) bool {
	addr, err := netip.ParseAddr(ip)
	return err == nil && addr.Is4() && addr.IsPrivate()
}

func protected(ip string) bool {
	u, _ := url.Parse(os.Getenv("ROUTER_URL"))
	return (u != nil && ip == u.Hostname()) || slices.Contains(strings.FieldsFunc(os.Getenv("PROTECTED_IPS"), func(c rune) bool { return c == ',' || c == ' ' }), ip)
}

func (a *App) assign(inv Inventory, ip, from, to, mac string, reserve bool) error {
	if !validClient(ip) || (protected(ip) && (to != "" || reserve)) {
		return errors.New("invalid_client")
	}

	var d Device

	for _, x := range inv.Devices {
		if x.IP == ip {
			d = x
		}
	}

	if d.Policy != from || d.MAC != mac {
		return errors.New("stale")
	}

	if reserve {
		if !d.Dynamic || !d.Bound || d.lease == "" || mac == "" {
			return errors.New("stale")
		}

		if inv.Demo {
			_, err := a.db.Exec("INSERT INTO demo_reservations VALUES(?)", ip)
			return err
		}

		return a.router.call("POST", leases+"/make-static", row{"numbers": d.lease}, nil)
	}

	if to == from {
		return errors.New("stale")
	}

	for _, id := range []string{to, from} {
		if id == "" {
			continue
		}

		v := inv.find(id)

		if v == nil || (v.Drift && !(to == "" && d.Protected)) {
			return errors.New("rule_changed")
		}
	}

	if a.router.base == "" {
		_, err := a.db.Exec("INSERT INTO demo_devices VALUES(?,?,?) ON CONFLICT(ip) DO UPDATE SET policy=excluded.policy", ip, "", to)
		return err
	}

	if to == "" {
		return a.router.call("DELETE", lists+"/"+d.entry, nil, nil)
	}

	list := a.router.scope(to).clients

	if d.entry != "" {
		return a.router.call("PATCH", lists+"/"+d.entry, row{"list": list}, nil)
	}

	return a.router.call("PUT", lists, row{"address": ip, "list": list, "comment": "vpn-manager"}, nil)
}

func (i Inventory) find(id string) *View {
	for j := range i.Policies {
		if i.Policies[j].ID == id {
			return &i.Policies[j]
		}
	}

	return nil
}
