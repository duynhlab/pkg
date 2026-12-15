package httpmw

import (
	"context"
	"os"
	"regexp"
	"runtime/pprof"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/baggage"
	"go.opentelemetry.io/otel/propagation"
)

// ADR-074 admits one test-only profile label: the k6 run that sent the
// request, so two load runs can be diffed in Pyroscope. k6 sends it as the
// baggage member k6.test_run_id (approved under ADR-075). grpcx carries the
// same logic for gRPC; the two modules sit on one layer and cannot share it.
const (
	k6RunBaggageKey = "k6.test_run_id"
	k6RunLabelName  = "k6_test_run_id"
	// k6RunLabelEnv turns the label on. Only local-stack and Kind set it:
	// a per-run value must never reach a long-lived environment.
	k6RunLabelEnv = "PROFILING_K6_RUN_LABEL"
)

var k6RunValue = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// withK6RunLabel runs next under the k6_test_run_id pprof label when the
// request's baggage carries a valid run ID. The label goes on the request
// context before otelgin starts the span, so the span_name label the
// profiling tracer adds is merged with it rather than replacing it.
//
// Goroutines the handler starts inherit the label for their lifetime, as they
// inherit span_name; a pooled connection dialled during a run keeps that run's
// ID. Accepted: the label exists only in test environments.
func withK6RunLabel(next gin.HandlerFunc) gin.HandlerFunc {
	prop := otel.GetTextMapPropagator()
	return func(c *gin.Context) {
		bag := prop.Extract(context.Background(), propagation.HeaderCarrier(c.Request.Header))
		run := baggage.FromContext(bag).Member(k6RunBaggageKey).Value()
		if !k6RunValue.MatchString(run) {
			next(c)
			return
		}
		pprof.Do(c.Request.Context(), pprof.Labels(k6RunLabelName, run), func(ctx context.Context) {
			c.Request = c.Request.WithContext(ctx)
			next(c)
		})
	}
}

func k6RunLabelEnabled() bool { return os.Getenv(k6RunLabelEnv) == "true" }
