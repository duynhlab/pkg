package httpmw_test

import (
	"net/http"
	"runtime/pprof"
	"testing"

	"github.com/gin-gonic/gin"
	otelpyroscope "github.com/grafana/otel-profiling-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/duynhlab/pkg/httpmw"
)

// The profiling tracer obsx installs sets span_name as a pprof label when the
// root span starts inside otelgin. The k6 label must merge with it.
func TestTracing_K6RunLabelMergesWithSpanName(t *testing.T) {
	t.Setenv("PROFILING_K6_RUN_LABEL", "true")
	prevTP, prevProp := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(otelpyroscope.NewTracerProvider(sdktrace.NewTracerProvider()))
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpmw.Tracing("test-service"))
	var run, span string
	r.GET("/orders/:id", func(c *gin.Context) {
		run, _ = pprof.Label(c.Request.Context(), "k6_test_run_id")
		span, _ = pprof.Label(c.Request.Context(), "span_name")
		c.Status(http.StatusOK)
	})

	do(t, r, "/orders/1", map[string]string{"baggage": "k6.test_run_id=run1"})

	if run != "run1" {
		t.Errorf("k6_test_run_id = %q, want run1", run)
	}
	if span == "" {
		t.Error("span_name label lost: the k6 label replaced the profiling tracer's labels")
	}
}
