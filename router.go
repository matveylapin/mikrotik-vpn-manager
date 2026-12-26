package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type row map[string]string

type router struct {
	base, user, password string
	client               *http.Client
}

func newRouter() *router {
	return &router{strings.TrimRight(os.Getenv("ROUTER_URL"), "/"), os.Getenv("ROUTER_USER"), os.Getenv("ROUTER_PASSWORD"), &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

const mangle = "/ip/firewall/mangle"
const lists = "/ip/firewall/address-list"

func (r *router) call(method, path string, data row, out any) error {
	var body bytes.Buffer

	if data != nil {
		json.NewEncoder(&body).Encode(data)
	}

	req, e := http.NewRequest(method, r.base+"/rest"+path, &body)

	if e != nil {
		return e
	}

	req.SetBasicAuth(r.user, r.password)
	req.Header.Set("Content-Type", "application/json")
	res, e := r.client.Do(req)

	if e != nil {
		return e
	}

	defer res.Body.Close()

	if res.StatusCode/100 != 2 {
		failure := fmt.Errorf("RouterOS %s %s: %s", method, path, res.Status)

		var reply struct {
			Detail string `json:"detail"`
		}

		if err := json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&reply); err != nil {
			return failure
		}

		detail := strings.Join(strings.Fields(reply.Detail), " ")

		if detail == "" {
			return failure
		}

		return fmt.Errorf("%w: %.240s", failure, detail)
	}

	if out != nil {
		return json.NewDecoder(res.Body).Decode(out)
	}

	// Drain successful mutation responses so the transport can reuse TLS connections.
	_, err := io.Copy(io.Discard, res.Body)
	return err
}

type policyRouter struct {
	*router
	comment, clients, prefix string
}

func (r *router) scope(id string) policyRouter {
	if id == "default" {
		return policyRouter{r, "vpn-manager", "vpn-clients", "vpm-"}
	}

	name := "vpm-" + id
	return policyRouter{r, name, name + "-clients", name + "-"}
}

func (r policyRouter) rule() (row, error) {
	var rows []row

	if e := r.call("GET", mangle+"?comment="+r.comment, nil, &rows); e != nil {
		return nil, e
	}

	if len(rows) != 1 {
		return nil, errors.New("rule_missing")
	}

	return rows[0], r.validate(rows[0])
}

func (r policyRouter) validate(x row) error {
	if x["passthrough"] != "false" || x["comment"] != r.comment || x["action"] != "mark-routing" || x["chain"] != "prerouting" || x["new-routing-mark"] == "" || x[".id"] == "" || x["src-address-list"] != r.clients || x["dst-address-type"] != "!local" || x["in-interface-list"] != "LAN" {
		return errors.New("rule_invalid")
	}

	switch x["dst-address-list"] {
	case r.prefix + "a", r.prefix + "b", r.prefix + "full", r.prefix + "full-alt":
	default:
		return errors.New("foreign_list")
	}

	return nil
}

func (r policyRouter) entries(name string) ([]row, error) {
	var rows []row
	e := r.call("GET", lists+"?list="+url.QueryEscape(name), nil, &rows)

	for _, x := range rows {
		if x["list"] != name || x["comment"] != r.comment || x[".id"] == "" {
			return nil, errors.New("foreign_entries")
		}
	}

	return rows, e
}

func (r policyRouter) apply(s State, expected row, progress *applyProgress) error {
	if r.base == "" {
		return nil
	}

	old, e := r.rule()

	if e != nil {
		return e
	}

	if expected != nil && !sameRule(old, expected) {
		return errors.New("rule_changed")
	}

	patch := row{"disabled": "true"}

	if s.Mode != "direct" {
		name := r.prefix + "a"

		if old["dst-address-list"] == name {
			name = r.prefix + "b"
		}

		targets := s.Networks

		if s.Mode == "full" {
			name = r.prefix + "full"

			if len(targets) == 0 && s.Exclude == "" {
				targets = []string{"0.0.0.0/0"}
			}

			if old["dst-address-list"] == name {
				name = r.prefix + "full-alt"
			}
		}

		if len(targets) == 0 {
			return errors.New("empty_list")
		}

		rows, e := r.entries(name)

		if e != nil {
			return e
		}

		// RouterOS displays individual IPv4 addresses without the /32 suffix.
		wanted := make(map[string]bool, len(targets))

		for _, ip := range targets {
			wanted[strings.TrimSuffix(ip, "/32")] = true
		}

		var remove, add []string

		for _, x := range rows {
			key := strings.TrimSuffix(x["address"], "/32")

			if wanted[key] && x["disabled"] != "true" {
				delete(wanted, key)
				continue
			}

			remove = append(remove, x[".id"])
		}

		for ip := range wanted {
			add = append(add, ip)
		}

		total := len(remove) + len(add)
		progress.stage("removing", total)

		e = writeBatch(remove, progress, func(id string) error {
			return r.call("DELETE", lists+"/"+id, nil, nil)
		})

		if e != nil {
			return e
		}

		progress.stage("adding", total)

		e = writeBatch(add, progress, func(ip string) error {
			return r.call("PUT", lists, row{"list": name, "address": ip, "comment": r.comment}, nil)
		})

		if e != nil {
			return e
		}

		progress.stage("verifying", total)
		rows, e = r.entries(name)

		if e != nil {
			return e
		}

		if len(rows) != len(targets) {
			return errors.New("incomplete")
		}

		for _, ip := range targets {
			wanted[strings.TrimSuffix(ip, "/32")] = true
		}

		for _, x := range rows {
			key := strings.TrimSuffix(x["address"], "/32")

			if !wanted[key] || x["disabled"] == "true" {
				return errors.New("mismatch")
			}

			delete(wanted, key)
		}

		patch = row{"dst-address-list": name, "disabled": "false"}
	}

	current, e := r.rule()

	if e != nil {
		return e
	}

	if !sameRule(current, old) {
		return errors.New("rule_changed")
	}

	progress.stage("switching", progress.snapshot().Total)
	return r.call("PATCH", mangle+"/"+old[".id"], patch, nil)
}

func sameRule(a, b row) bool {
	for _, key := range []string{".id", "disabled", "dst-address-list", "new-routing-mark"} {
		if a[key] != b[key] {
			return false
		}
	}

	return true
}
