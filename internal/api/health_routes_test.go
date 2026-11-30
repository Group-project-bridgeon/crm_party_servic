package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/group-project/crm_party_service/internal/api"
)

// mockDBPinger implements api.DBPinger for testing database connectivity scenarios.
type mockDBPinger struct {
	pingCalls int64
	pingFn    func(ctx context.Context) error
}

func (m *mockDBPinger) Ping(ctx context.Context) error {
	atomic.AddInt64(&m.pingCalls, 1)
	if m.pingFn != nil {
		return m.pingFn(ctx)
	}
	return nil
}

func (m *mockDBPinger) Calls() int64 {
	return atomic.LoadInt64(&m.pingCalls)
}

func setupHealthTestApp(pinger api.DBPinger) *fiber.App {
	app := fiber.New()
	api.RegisterHealthRoutes(app, pinger)
	return app
}

// Test 1: Health endpoint returns 200 independently of PostgreSQL ping.
func TestHealth_Returns200_LivenessProbe(t *testing.T) {
	pinger := &mockDBPinger{}
	app := setupHealthTestApp(pinger)

	req := httptest.NewRequest("GET", "/health", nil)
	resp, err := app.Test(req, 5000)
	if err != nil {
		t.Fatalf("unexpected error making request to /health: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected HTTP 200, got %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed reading /health response body: %v", err)
	}

	var res map[string]any
	if err := json.Unmarshal(body, &res); err != nil {
		t.Fatalf("failed parsing /health JSON response: %v, raw: %s", err, string(body))
	}

	if res["status"] != "UP" {
		t.Errorf("expected status 'UP', got %v", res["status"])
	}

	rawTime, ok := res["time"].(string)
	if !ok || rawTime == "" {
		t.Fatalf("expected RFC3339 timestamp in 'time' field, got %v", res["time"])
	}

	parsedTime, err := time.Parse(time.RFC3339, rawTime)
	if err != nil {
		t.Errorf("expected valid RFC3339 time format, got parse error: %v", err)
	}

	if parsedTime.Location() != time.UTC {
		t.Errorf("expected timestamp to be in UTC location, got %v", parsedTime.Location())
	}

	// Verify PostgreSQL Ping was NOT called during liveness probe
	if pinger.Calls() != 0 {
		t.Errorf("expected 0 database ping calls for /health, got %d", pinger.Calls())
	}
}

// Test 2: Ready endpoint returns 200 when PostgreSQL is available.
func TestReady_PostgresAvailable_Returns200(t *testing.T) {
	pinger := &mockDBPinger{
		pingFn: func(ctx context.Context) error {
			return nil
		},
	}
	app := setupHealthTestApp(pinger)

	req := httptest.NewRequest("GET", "/ready", nil)
	resp, err := app.Test(req, 5000)
	if err != nil {
		t.Fatalf("unexpected error making request to /ready: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("expected HTTP 200, got %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed reading /ready response body: %v", err)
	}

	var res map[string]any
	if err := json.Unmarshal(body, &res); err != nil {
		t.Fatalf("failed parsing /ready JSON response: %v", err)
	}

	if res["status"] != "READY" {
		t.Errorf("expected status 'READY', got %v", res["status"])
	}

	if pinger.Calls() != 1 {
		t.Errorf("expected exactly 1 database ping call, got %d", pinger.Calls())
	}
}

// Test 3: Ready endpoint returns 503 when PostgreSQL is unavailable and does not leak errors.
func TestReady_PostgresUnavailable_Returns503WithoutLeak(t *testing.T) {
	sensitiveErrorMessage := "connection to host=postgres.internal port=5432 user=admin_db_user password=SuperSecretPassword123 failed: connection refused"
	pinger := &mockDBPinger{
		pingFn: func(ctx context.Context) error {
			return errors.New(sensitiveErrorMessage)
		},
	}
	app := setupHealthTestApp(pinger)

	req := httptest.NewRequest("GET", "/ready", nil)
	resp, err := app.Test(req, 5000)
	if err != nil {
		t.Fatalf("unexpected error making request to /ready: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusServiceUnavailable {
		t.Fatalf("expected HTTP 503 Service Unavailable, got %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed reading response body: %v", err)
	}

	var res map[string]any
	if err := json.Unmarshal(body, &res); err != nil {
		t.Fatalf("failed parsing JSON response: %v", err)
	}

	if res["status"] != "DOWN" {
		t.Errorf("expected status 'DOWN', got %v", res["status"])
	}

	if res["error"] != "database unavailable" {
		t.Errorf("expected error 'database unavailable', got %v", res["error"])
	}

	rawBody := string(body)
	if strings.Contains(rawBody, "SuperSecretPassword123") ||
		strings.Contains(rawBody, "admin_db_user") ||
		strings.Contains(rawBody, "postgres.internal") {
		t.Errorf("security violation: internal database details or credentials leaked in response: %s", rawBody)
	}
}

// Test 4: Health remains healthy when PostgreSQL is unavailable (Liveness vs Readiness independence).
func TestHealthAndReady_Independence(t *testing.T) {
	pinger := &mockDBPinger{
		pingFn: func(ctx context.Context) error {
			return errors.New("database connection down")
		},
	}
	app := setupHealthTestApp(pinger)

	// Liveness check must still pass
	healthReq := httptest.NewRequest("GET", "/health", nil)
	healthResp, err := app.Test(healthReq, 5000)
	if err != nil {
		t.Fatalf("error calling /health: %v", err)
	}
	defer healthResp.Body.Close()

	if healthResp.StatusCode != fiber.StatusOK {
		t.Errorf("expected /health to return 200 even when database is down, got %d", healthResp.StatusCode)
	}

	healthBody, _ := io.ReadAll(healthResp.Body)
	var healthData map[string]any
	if err := json.Unmarshal(healthBody, &healthData); err != nil {
		t.Fatalf("failed to parse /health JSON: %v", err)
	}
	if healthData["status"] != "UP" {
		t.Errorf("expected /health status 'UP', got %v", healthData["status"])
	}

	// Readiness check must fail
	readyReq := httptest.NewRequest("GET", "/ready", nil)
	readyResp, err := app.Test(readyReq, 5000)
	if err != nil {
		t.Fatalf("error calling /ready: %v", err)
	}
	defer readyResp.Body.Close()

	if readyResp.StatusCode != fiber.StatusServiceUnavailable {
		t.Errorf("expected /ready to return 503 when database is down, got %d", readyResp.StatusCode)
	}

	readyBody, _ := io.ReadAll(readyResp.Body)
	var readyData map[string]any
	if err := json.Unmarshal(readyBody, &readyData); err != nil {
		t.Fatalf("failed to parse /ready JSON: %v", err)
	}
	if readyData["status"] != "DOWN" {
		t.Errorf("expected /ready status 'DOWN', got %v", readyData["status"])
	}
}

// Test 5: Readiness timeout is enforced with a 2-second context timeout.
func TestReady_TimeoutEnforced(t *testing.T) {
	var deadlineObserved bool
	var timeoutDuration time.Duration

	pinger := &mockDBPinger{
		pingFn: func(ctx context.Context) error {
			deadline, ok := ctx.Deadline()
			if ok {
				deadlineObserved = true
				timeoutDuration = time.Until(deadline)
			}
			<-ctx.Done()
			return ctx.Err()
		},
	}
	app := setupHealthTestApp(pinger)

	req := httptest.NewRequest("GET", "/ready", nil)
	start := time.Now()
	resp, err := app.Test(req, 5000)
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("unexpected error making request to /ready: %v", err)
	}
	defer resp.Body.Close()

	if !deadlineObserved {
		t.Fatal("expected context deadline to be configured on the Ping context")
	}

	// Check that the configured timeout was close to 2 seconds (between 1.5s and 2.2s)
	if timeoutDuration < 1500*time.Millisecond || timeoutDuration > 2200*time.Millisecond {
		t.Errorf("expected timeout close to 2s, observed remaining: %v", timeoutDuration)
	}

	if elapsed < 1900*time.Millisecond {
		t.Errorf("expected handler to wait for timeout (~2s), but finished in %v", elapsed)
	}

	if resp.StatusCode != fiber.StatusServiceUnavailable {
		t.Errorf("expected HTTP 503 on timeout, got %d", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	var res map[string]any
	if err := json.Unmarshal(body, &res); err != nil {
		t.Fatalf("failed to unmarshal JSON: %v", err)
	}

	if res["status"] != "DOWN" || res["error"] != "database unavailable" {
		t.Errorf("expected status 'DOWN' and error 'database unavailable', got %v", res)
	}
}

// Test 6: Nil database pool handling returns 503 safely without panic.
func TestReady_NilDatabasePoolHandling(t *testing.T) {
	t.Run("untyped nil DBPinger", func(t *testing.T) {
		app := setupHealthTestApp(nil)

		// /ready must return 503 without panic
		req := httptest.NewRequest("GET", "/ready", nil)
		resp, err := app.Test(req, 5000)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != fiber.StatusServiceUnavailable {
			t.Errorf("expected HTTP 503 for untyped nil pool, got %d", resp.StatusCode)
		}

		body, _ := io.ReadAll(resp.Body)
		var res map[string]any
		_ = json.Unmarshal(body, &res)
		if res["status"] != "DOWN" || res["error"] != "database unavailable" {
			t.Errorf("expected DOWN / database unavailable, got %v", res)
		}

		// /health must still succeed
		healthReq := httptest.NewRequest("GET", "/health", nil)
		healthResp, err := app.Test(healthReq, 5000)
		if err != nil {
			t.Fatalf("unexpected error on /health: %v", err)
		}
		defer healthResp.Body.Close()
		if healthResp.StatusCode != fiber.StatusOK {
			t.Errorf("expected HTTP 200 for /health with nil pool, got %d", healthResp.StatusCode)
		}
	})

	t.Run("typed nil *pgxpool.Pool", func(t *testing.T) {
		var typedNilPool *pgxpool.Pool = nil
		app := setupHealthTestApp(typedNilPool)

		// /ready must return 503 without panic
		req := httptest.NewRequest("GET", "/ready", nil)
		resp, err := app.Test(req, 5000)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != fiber.StatusServiceUnavailable {
			t.Errorf("expected HTTP 503 for typed nil pool, got %d", resp.StatusCode)
		}

		body, _ := io.ReadAll(resp.Body)
		var res map[string]any
		_ = json.Unmarshal(body, &res)
		if res["status"] != "DOWN" || res["error"] != "database unavailable" {
			t.Errorf("expected DOWN / database unavailable, got %v", res)
		}

		// /health must still succeed
		healthReq := httptest.NewRequest("GET", "/health", nil)
		healthResp, err := app.Test(healthReq, 5000)
		if err != nil {
			t.Fatalf("unexpected error on /health: %v", err)
		}
		defer healthResp.Body.Close()
		if healthResp.StatusCode != fiber.StatusOK {
			t.Errorf("expected HTTP 200 for /health with typed nil pool, got %d", healthResp.StatusCode)
		}
	})
}
