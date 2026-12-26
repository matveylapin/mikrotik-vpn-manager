package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestBoundedWritesAndProgress(t *testing.T) {
	a := testApp(t)
	a.mu.Lock()
	defer a.mu.Unlock()

	a.progress.start("default")
	a.progress.stage("adding", 12)
	started := make(chan struct{}, 12)
	release := make(chan struct{})
	result := make(chan error, 1)

	go func() {
		result <- writeBatch(make([]string, 12), &a.progress, func(string) error {
			started <- struct{}{}
			<-release
			return nil
		})
	}()

	for range writeWorkers {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			close(release)
			t.Fatal("writes were serialized")
		}
	}

	select {
	case <-started:
		t.Error("exceeded concurrency limit")
	case <-time.After(30 * time.Millisecond):
	}

	release <- struct{}{}
	<-started

	response := httptest.NewRecorder()
	a.api(response, httptest.NewRequest(http.MethodGet, "/api/progress", nil))
	close(release)

	if err := <-result; err != nil {
		t.Fatal(err)
	}

	var s applyStatus

	if err := json.Unmarshal(response.Body.Bytes(), &s); err != nil || s.Done != 1 || s.Total != 12 || s.Policy != "default" || s.Phase != "adding" {
		t.Fatal(response.Code, response.Body.String(), err)
	}

	if a.progress.snapshot().Done != 12 {
		t.Fatal("incomplete progress")
	}
}

func TestFailedBatchStopsAndJoins(t *testing.T) {
	var calls, active atomic.Int32
	failure := errors.New("write failed")
	progress := &applyProgress{}

	err := writeBatch(make([]string, 100), progress, func(string) error {
		active.Add(1)
		defer active.Add(-1)
		calls.Add(1)
		return failure
	})

	if err != failure || active.Load() != 0 || calls.Load() > writeWorkers || progress.snapshot().Done != 0 {
		t.Fatal(err, active.Load(), calls.Load())
	}
}

func TestUnchangedPolicy(t *testing.T) {
	a := testApp(t)

	if err := a.initDB(); err != nil {
		t.Fatal(err)
	}

	p := Policy{ID: "default"}
	s := State{Config: Config{Mode: "split", Extra: "8.8.8.8"}, Networks: []string{"8.8.8.8/32"}}

	if err := a.persist(p, s, "manual", nil, false); err != nil {
		t.Fatal(err)
	}

	history, err := a.history(p.ID)

	if err != nil {
		t.Fatal(err)
	}

	// Any RouterOS request would fail. The current list has already passed inspect.
	a.router.base = "invalid://router"
	v := View{Policy: p, Mode: "split", History: history}

	for _, reason := range []string{"manual", "scheduled"} {
		if skipped, err := a.applyPolicy(v, s, reason, nil); err != nil || !skipped {
			t.Fatal(reason, skipped, err)
		}
	}

	updated, err := a.history(p.ID)

	if err != nil || len(updated) != 1 || !updated[0].At.After(history[0].At) {
		t.Fatal(updated, err)
	}

	s.Hours = 6

	if skipped, err := a.applyPolicy(v, s, "manual", nil); err != nil || !skipped {
		t.Fatal(skipped, err)
	}

	updated, err = a.history(p.ID)

	if err != nil || len(updated) != 2 || updated[0].Hours != 6 {
		t.Fatal(updated, err)
	}

	v.Drift = true

	if _, err := a.applyPolicy(v, s, "manual", nil); err == nil {
		t.Fatal("ignored active list drift")
	}
}
