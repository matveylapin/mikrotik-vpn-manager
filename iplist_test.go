package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestIPListBroadNetworks(t *testing.T) {
	lists := map[string]string{
		"instagram.com": "210.0.0.0/7, 57.0.0.0/8, 8.8.8.8",
		"youtube.com":   "126.0.0.0/7, 8.8.8.8, 1.1.1.0/24",
		"empty.example": "0.0.0.0/0, 38.0.0.0/7",
		"bad.example":   "8.8.8.8, invalid",
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, lists[r.URL.Query().Get("site")])
	}))
	defer server.Close()

	original := source
	source = server.URL
	defer func() { source = original }()

	state, err := build(Config{
		Mode:    "split",
		Sites:   []string{"instagram.com", "youtube.com"},
		Extra:   "9.9.9.9",
		Exclude: "8.8.8.8",
	})

	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(state.Networks, []string{"1.1.1.0/24", "57.0.0.0/8", "9.9.9.9/32"}) {
		t.Fatal(state.Networks)
	}

	expected := []SkippedNetwork{{"instagram.com", "210.0.0.0/7"}, {"youtube.com", "126.0.0.0/7"}}

	if !slices.Equal(state.Skipped, expected) {
		t.Fatal(state.Skipped)
	}

	for _, site := range []string{"empty.example", "bad.example"} {
		_, err := build(Config{Mode: "split", Sites: []string{"youtube.com", site}, Extra: "1.1.1.1"})

		if err == nil {
			t.Fatalf("accepted unusable feed for %s", site)
		}
	}
}

func TestManualBroadNetworksAreRejected(t *testing.T) {
	for _, cfg := range []Config{
		{Mode: "split", Extra: "1.1.1.1, 210.0.0.0/7"},
		{Mode: "full", Exclude: "126.0.0.0/7"},
	} {
		if _, err := build(cfg); err == nil {
			t.Fatalf("accepted invalid config: %+v", cfg)
		}
	}
}
