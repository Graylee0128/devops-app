// Command gitops-demo-app is the sample workload for the securities-firm
// DevOps take-home test: a minimal HTTP service whose only job is to expose
// three deliberately distinct health endpoints so the Deployment's three
// Kubernetes probes each have real, separate semantics to check.
//
//   - GET /          human/JSON status, useful for eyeballing rolling updates
//   - GET /livez     "is this process alive" — never touches dependencies
//   - GET /readyz    "can this pod take traffic right now"
//   - POST /debug/ready?enabled=false|true
//     demo-only manual override for the Phase 5 fault drill.
//     NOT something a real production service would expose unauthenticated.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

// app holds the process-lifetime state shared by the handlers. Everything
// here is safe for concurrent use because it's either immutable after
// construction or an atomic.Bool.
type app struct {
	version   string
	gitSHA    string
	hostname  string
	startTime time.Time

	// initDone flips true once (simulated) startup work has finished.
	// livez depends only on this — once true it stays true for the rest
	// of the process's life, matching liveness semantics: "am I capable
	// of running at all", never "are my dependencies happy right now".
	initDone atomic.Bool

	// readyOverride is a manual switch for the Phase 5 fault drill: flip
	// it to false to prove the pod gets pulled from Service endpoints
	// without being restarted.
	readyOverride atomic.Bool
}

func newApp() *app {
	hostname, err := os.Hostname()
	if err != nil {
		hostname = "unknown"
	}
	a := &app{
		version:   getenvDefault("APP_VERSION", "dev"),
		gitSHA:    getenvDefault("GIT_SHA", "unknown"),
		hostname:  hostname,
		startTime: time.Now(),
	}
	a.readyOverride.Store(true)
	return a
}

func getenvDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// runStartupDelay simulates slow initialization (config load, cache warm-up)
// so startupProbe has genuine work to do instead of being a no-op — a real
// Go binary this small would otherwise be ready in well under 50ms.
func (a *app) runStartupDelay(delay time.Duration) {
	if delay > 0 {
		log.Printf("simulating startup delay: %s", delay)
		time.Sleep(delay)
	}
	a.initDone.Store(true)
	log.Println("startup complete: livez now reports alive")
}

func (a *app) handleRoot(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service":  "gitops-demo-app",
		"version":  a.version,
		"git_sha":  a.gitSHA,
		"hostname": a.hostname,
		"uptime_s": int(time.Since(a.startTime).Seconds()),
	})
}

func (a *app) handleLivez(w http.ResponseWriter, _ *http.Request) {
	if !a.initDone.Load() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "starting"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "alive"})
}

func (a *app) handleReadyz(w http.ResponseWriter, _ *http.Request) {
	if !a.initDone.Load() || !a.readyOverride.Load() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ready"})
}

func (a *app) handleDebugReady(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("enabled") {
	case "false":
		a.readyOverride.Store(false)
	case "true":
		a.readyOverride.Store(true)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "use ?enabled=true|false"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ready_override": a.readyOverride.Load()})
}

func (a *app) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/", a.handleRoot)
	mux.HandleFunc("/livez", a.handleLivez)
	mux.HandleFunc("/readyz", a.handleReadyz)
	mux.HandleFunc("/debug/ready", a.handleDebugReady)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	a := newApp()

	delaySec := 0
	if v := os.Getenv("STARTUP_DELAY_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			delaySec = n
		}
	}
	go a.runStartupDelay(time.Duration(delaySec) * time.Second)

	const addr = ":8080"
	log.Printf("listening on %s (version=%s git_sha=%s startup_delay=%ds)",
		addr, a.version, a.gitSHA, delaySec)
	log.Fatal(http.ListenAndServe(addr, a.routes()))
}
