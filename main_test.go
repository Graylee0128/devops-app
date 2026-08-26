package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func doRequest(t *testing.T, mux http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestHandleRoot(t *testing.T) {
	a := newApp()
	rec := doRequest(t, a.routes(), http.MethodGet, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestHandleLivez_BeforeAndAfterInit(t *testing.T) {
	a := newApp()

	rec := doRequest(t, a.routes(), http.MethodGet, "/livez")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /livez before init = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}

	a.initDone.Store(true)

	rec = doRequest(t, a.routes(), http.MethodGet, "/livez")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /livez after init = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestHandleReadyz_RequiresInitAndOverride(t *testing.T) {
	a := newApp()

	// Not initialized yet: not ready regardless of override.
	rec := doRequest(t, a.routes(), http.MethodGet, "/readyz")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /readyz before init = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}

	a.initDone.Store(true)

	// Initialized and override true (default): ready.
	rec = doRequest(t, a.routes(), http.MethodGet, "/readyz")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /readyz ready = %d, want %d", rec.Code, http.StatusOK)
	}

	// Fault-drill negative case: override flipped false -> not ready,
	// even though the process is fully initialized and alive.
	a.readyOverride.Store(false)
	rec = doRequest(t, a.routes(), http.MethodGet, "/readyz")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /readyz with override=false = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}

	// livez must be unaffected by the readiness override — this is the
	// whole point of separating the two probes.
	rec = doRequest(t, a.routes(), http.MethodGet, "/livez")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /livez with readyOverride=false = %d, want %d (liveness must not depend on readiness)", rec.Code, http.StatusOK)
	}
}

func TestHandleDebugReady_TogglesOverride(t *testing.T) {
	a := newApp()
	a.initDone.Store(true)

	rec := doRequest(t, a.routes(), http.MethodPost, "/debug/ready?enabled=false")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /debug/ready?enabled=false = %d, want %d", rec.Code, http.StatusOK)
	}
	if a.readyOverride.Load() {
		t.Fatal("readyOverride should be false after enabled=false")
	}

	rec = doRequest(t, a.routes(), http.MethodPost, "/debug/ready?enabled=true")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /debug/ready?enabled=true = %d, want %d", rec.Code, http.StatusOK)
	}
	if !a.readyOverride.Load() {
		t.Fatal("readyOverride should be true after enabled=true")
	}
}

func TestHandleDebugReady_RejectsMissingParam(t *testing.T) {
	a := newApp()
	rec := doRequest(t, a.routes(), http.MethodPost, "/debug/ready")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /debug/ready without enabled= = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestRunStartupDelay_SetsInitDoneAfterDelay(t *testing.T) {
	a := newApp()
	go a.runStartupDelay(20 * time.Millisecond)

	if a.initDone.Load() {
		t.Fatal("initDone should still be false immediately after starting the delay")
	}

	time.Sleep(60 * time.Millisecond)

	if !a.initDone.Load() {
		t.Fatal("initDone should be true once the startup delay has elapsed")
	}
}
