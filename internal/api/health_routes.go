package api

import (
	"context"
	"reflect"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/group-project/crm_party_service/internal/metrics"
)

// DBPinger defines the interface required to check database connectivity.
// *pgxpool.Pool satisfies this interface.
type DBPinger interface {
	Ping(ctx context.Context) error
}

// isNilPinger checks whether a DBPinger interface is nil or points to a nil pointer.
func isNilPinger(p DBPinger) bool {
	if p == nil {
		return true
	}
	val := reflect.ValueOf(p)
	if val.Kind() == reflect.Ptr && val.IsNil() {
		return true
	}
	return false
}

// RegisterHealthRoutes registers health, readiness, and telemetry metrics endpoints.
func RegisterHealthRoutes(app *fiber.App, pool DBPinger) {
	registerHealthRoutes(app, pool)
}

// registerHealthRoutes registers health and telemetry metrics endpoints.
func registerHealthRoutes(app *fiber.App, pool DBPinger) {
	// Liveness probe: lightweight, returns 200 immediately without querying the database
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status": "UP",
			"time":   time.Now().UTC().Format(time.RFC3339),
		})
	})

	// Readiness probe: verifies PostgreSQL connectivity with a 2-second timeout
	app.Get("/ready", func(c *fiber.Ctx) error {
		if isNilPinger(pool) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"status": "DOWN",
				"error":  "database unavailable",
			})
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		if err := pool.Ping(ctx); err != nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"status": "DOWN",
				"error":  "database unavailable",
			})
		}

		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"status": "READY",
		})
	})

	app.Get("/metrics", metrics.Handler())
}
