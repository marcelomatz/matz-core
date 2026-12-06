package httpengine

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/marcelomatz/matz-core/flow"
)

func TestHttpEngineRetryAndCircuitBreaker(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("transient"))
			return
		}
		if n == 2 {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("recovered"))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("fatal"))
	}))
	defer srv.Close()

	nowMs := int64(1000)
	var slept int64
	eng := NewEngine().WithResilience(ResiliencePolicy{
		MaxRetries: 1,
		BreakerConfig: flow.CircuitBreakerConfig{
			FailureThreshold: 2,
			SuccessThreshold: 1,
			OpenCooldownMs:   5000,
		},
		BackoffConfig: flow.BackoffConfig{BaseDelayMs: 50, MaxDelayMs: 200, Factor: 2},
		ClockFn:       func() int64 { return nowMs },
		SleepFn:       func(ms int64) { slept += ms },
		RngFloatFn:    func() float64 { return 1.0 },
	})

	// Chamada 1: 503 na tentativa 0 -> backoff -> 200 na tentativa 1
	res, err := eng.Execute("r1", "GET", "{{host}}/ping", "", "", "", map[string]string{"host": srv.URL})
	if err != nil || res.StatusCode != 200 || res.Body != "recovered" || slept != 50 {
		t.Fatalf("expected retry recovery: res=%+v slept=%d err=%v", res, slept, err)
	}

	// Forca 2 falhas 500 para abrir o CircuitBreaker do host
	u, _ := url.Parse(srv.URL)
	_, _ = eng.Execute("r2", "GET", srv.URL, "", "", "", nil)
	_, _ = eng.Execute("r3", "GET", srv.URL, "", "", "", nil)
	if eng.HostCircuitState(u.Host) != flow.CircuitOpen {
		t.Fatalf("expected circuit open for %s", u.Host)
	}

	blocked, _ := eng.Execute("r4", "GET", srv.URL, "", "", "", nil)
	if !strings.Contains(blocked.Error, "circuit_open") {
		t.Fatalf("expected circuit_open error, got %+v", blocked)
	}

	// Cobertura de auth (bearer, basic, apikey header/query), headers JSON e CancelRequest
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Echo", r.Header.Get("X-Custom"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(r.URL.RawQuery + "|" + r.Header.Get("Authorization") + "|" + r.Header.Get("X-Api")))
	}))
	defer authSrv.Close()

	plain := NewEngine()
	if plain.HostCircuitState("localhost") != flow.CircuitClosed {
		t.Fatalf("expected closed when no resilience policy")
	}
	plain.CancelRequest("missing")
	rBearer, _ := plain.Execute(
		"req-b",
		"POST",
		authSrv.URL,
		`[{"key":"X-Custom","value":"{{v}}","enabled":true}]`,
		`{"hello":"{{v}}"}`,
		`{"type":"bearer","token":"{{tok}}"}`,
		map[string]string{"v": "world", "tok": "sec123"},
	)
	if !strings.Contains(rBearer.Body, "Bearer sec123") || rBearer.Headers["X-Echo"] != "world" {
		t.Fatalf("unexpected bearer response: %+v", rBearer)
	}
	_, _ = plain.Execute("", "GET", authSrv.URL, "", "", `{"type":"basic","username":"u","password":"p"}`, nil)
	rKeyQ, _ := plain.Execute("", "GET", authSrv.URL, "", "", `{"type":"apikey","apiKey":"k","apiValue":"v","apiIn":"query"}`, nil)
	rKeyH, _ := plain.Execute("", "GET", authSrv.URL, "", "", `{"type":"apikey","apiKey":"X-Api","apiValue":"hv","apiIn":"header"}`, nil)
	if !strings.Contains(rKeyQ.Body, "k=v") || !strings.Contains(rKeyH.Body, "hv") {
		t.Fatalf("unexpected apikey responses: %+v / %+v", rKeyQ, rKeyH)
	}
}
