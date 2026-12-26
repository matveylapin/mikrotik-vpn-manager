package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestParallelStaging(t *testing.T) {
	rule := row{"passthrough": "false", ".id": "*1", "comment": "vpn-manager", "disabled": "false", "chain": "prerouting", "action": "mark-routing", "new-routing-mark": "vpn", "in-interface-list": "LAN", "dst-address-type": "!local", "src-address-list": "vpn-clients", "dst-address-list": "vpm-a"}
	staged := map[string]row{}
	targets := []string{"1.1.1.1/32"}

	for i := 1; i <= 12; i++ {
		id := fmt.Sprintf("*%d", i)
		staged[id] = row{".id": id, "address": fmt.Sprintf("8.8.8.%d", i), "list": "vpm-b", "comment": "vpn-manager"}
		targets = append(targets, fmt.Sprintf("9.9.9.%d/32", i))
	}

	staged["*1"]["address"] = "1.1.1.1"
	var mu sync.Mutex
	var deletes, puts, switches, peak, active int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		if req.Method == "PUT" || req.Method == "DELETE" {
			active++
			peak = max(peak, active)
			mu.Unlock()
			time.Sleep(10 * time.Millisecond)
			mu.Lock()
			active--
		}

		switch req.Method {
		case "GET":
			if req.URL.Path == "/rest"+mangle {
				json.NewEncoder(w).Encode([]row{rule})
				return
			}

			if req.URL.Query().Get("list") != "vpm-b" {
				t.Error("unexpected list")
			}

			var rows []row

			for _, x := range staged {
				rows = append(rows, x)
			}

			json.NewEncoder(w).Encode(rows)
		case "DELETE":
			deletes++
			delete(staged, req.URL.Path[len("/rest"+lists+"/"):])
		case "PUT":
			if deletes != 11 {
				t.Error("added before removals finished")
			}

			puts++
			var x row
			json.NewDecoder(req.Body).Decode(&x)

			if x["list"] != "vpm-b" {
				t.Error("modified active list")
			}

			x[".id"] = fmt.Sprintf("*%d", 100+puts)
			staged[x[".id"]] = x
			json.NewEncoder(w).Encode(x)
		case "PATCH":
			switches++

			if active != 0 || len(staged) != len(targets) {
				t.Error("premature switch")
			}
		}
	}))
	defer srv.Close()

	r := router{srv.URL, "test", "test", srv.Client()}
	progress := &applyProgress{}
	progress.start("default")
	state := State{Config: Config{Mode: "split"}, Networks: targets}

	if err := r.scope("default").apply(state, rule, progress); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	defer mu.Unlock()
	result := progress.snapshot()

	if peak < 2 || peak > writeWorkers || puts != 12 || deletes != 11 || switches != 1 || result.Done != 23 || result.Total != 23 {
		t.Fatal(peak, puts, deletes, switches, result)
	}
}
