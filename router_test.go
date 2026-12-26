package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestLists(t *testing.T) {
	for _, x := range []string{"", "0.0.0.0/0", "192.168.0.0/16", "1.1.1.1, <html>", "::1", "8.8.8.1/24"} {
		if _, e := parse(x); e == nil {
			t.Fatal(x)
		}
	}

	got, e := parse("8.8.8.8, 8.8.8.8/32\n1.1.1.0/24")

	if e != nil || !reflect.DeepEqual(got, []string{"1.1.1.0/24", "8.8.8.8/32"}) {
		t.Fatal(got, e)
	}
}

func TestSwitch(t *testing.T) {
	rule := row{"passthrough": "false", ".id": "*1", "comment": "vpn-manager", "disabled": "false", "chain": "prerouting", "action": "mark-routing", "new-routing-mark": "vpn", "in-interface-list": "LAN", "dst-address-type": "!local", "src-address-list": "vpn-clients", "dst-address-list": "vpm-a"}
	var staged []row
	fail := true
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data row
		json.NewDecoder(r.Body).Decode(&data)

		switch r.Method + " " + r.URL.Path {
		case "GET /rest" + mangle:
			json.NewEncoder(w).Encode([]row{rule})

		case "GET /rest" + lists:
			if r.URL.Query().Get("list") != "vpm-b" {
				t.Error("touched active list")
			}

			json.NewEncoder(w).Encode(staged)

		case "PUT /rest" + lists:
			if fail {
				w.WriteHeader(500)
				return
			}

			data[".id"] = "*2"
			staged = append(staged, data)

		case "PATCH /rest" + mangle + "/*1":
			if len(staged) != 1 {
				t.Error("premature activation")
			}

			rule["dst-address-list"] = data["dst-address-list"]

		default:
			t.Error(r.Method, r.URL)
			w.WriteHeader(400)
		}
	}))

	defer srv.Close()
	r := router{srv.URL, "test", "test", srv.Client()}
	s := State{Config: Config{Mode: "split"}, Networks: []string{"1.1.1.1/32"}}

	if r.scope("default").apply(s, nil, &applyProgress{}) == nil || rule["dst-address-list"] != "vpm-a" {
		t.Fatal("failed upload changed rule")
	}

	fail = false

	if e := r.scope("default").apply(s, nil, &applyProgress{}); e != nil || rule["dst-address-list"] != "vpm-b" {
		t.Fatal(e)
	}
}

func TestRouterErrorDetail(t *testing.T) {
	const prefix = "RouterOS PUT /ip/firewall/address-list: 500 Internal Server Error"

	for _, tc := range []struct {
		body string
		want string
	}{
		{`{"error":500,"message":"Internal Server Error","detail":"not enough permissions (9)"}`, prefix + ": not enough permissions (9)"},
		{`{"message":"Internal Server Error"}`, prefix},
		{"<html>Bad gateway</html>", prefix},
	} {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(tc.body))
		}))

		r := router{srv.URL, "test", "test", srv.Client()}
		err := r.call("PUT", lists, row{"address": "192.0.2.1"}, nil)
		srv.Close()

		if err == nil || err.Error() != tc.want {
			t.Fatalf("got %v, want %q", err, tc.want)
		}
	}
}
