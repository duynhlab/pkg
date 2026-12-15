package httpmw_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"runtime/pprof"
	"testing"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/baggage"
	"go.opentelemetry.io/otel/propagation"

	"github.com/duynhlab/pkg/httpmw"
)

// labelRouter builds a router with the production propagator and returns the
// k6_test_run_id label its handler saw on the request context.
func labelRouter(t *testing.T, flag string) (*gin.Engine, *string, *bool) {
	t.Helper()
	t.Setenv("PROFILING_K6_RUN_LABEL", flag)
	prev := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))
	t.Cleanup(func() { otel.SetTextMapPropagator(prev) })
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpmw.Tracing("test-service"))
	var got string
	var ok bool
	r.GET("/orders/:id", func(c *gin.Context) {
		got, ok = pprof.Label(c.Request.Context(), "k6_test_run_id")
		c.Status(http.StatusOK)
	})
	return r, &got, &ok
}

func TestTracing_K6RunLabelFromBaggage(t *testing.T) {
	r, got, ok := labelRouter(t, "true")
	do(t, r, "/orders/1", map[string]string{"baggage": "k6.test_run_id=e2e-20261215T0900"})
	if !*ok || *got != "e2e-20261215T0900" {
		t.Fatalf("label = %q, %v; want the baggage value", *got, *ok)
	}
}

func TestTracing_K6RunLabelOffByDefault(t *testing.T) {
	r, _, ok := labelRouter(t, "")
	do(t, r, "/orders/1", map[string]string{"baggage": "k6.test_run_id=run1"})
	if *ok {
		t.Fatal("label set with the flag unset")
	}
}

func TestTracing_K6RunLabelIgnoresOtherAndInvalidMembers(t *testing.T) {
	r, _, ok := labelRouter(t, "true")
	do(t, r, "/orders/1", map[string]string{"baggage": "k6.scenario=smoke"})
	if *ok {
		t.Error("label set from a member other than k6.test_run_id")
	}
	do(t, r, "/orders/2", map[string]string{"baggage": "k6.test_run_id=a%2Fb"})
	if *ok {
		t.Error("label set for a value outside the allowed pattern")
	}
}

// ADR-075: baggage never leaves the platform. Transport is the one sanctioned
// client for third-party providers, so it drops every member while still
// forwarding traceparent.
func TestTransport_StripsBaggage(t *testing.T) {
	prev := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))
	t.Cleanup(func() { otel.SetTextMapPropagator(prev) })

	var seen http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
	}))
	t.Cleanup(srv.Close)

	m, _ := baggage.NewMemberRaw("k6.test_run_id", "run1")
	b, _ := baggage.New(m)
	ctx := baggage.ContextWithBaggage(t.Context(), b)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	req.Header.Set("Baggage", "tenant=t1")

	resp, err := (&http.Client{Transport: httpmw.Transport(nil)}).Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	if v := seen.Get("Baggage"); v != "" {
		t.Errorf("provider received baggage %q, want none", v)
	}
	if req.Header.Get("Baggage") != "tenant=t1" {
		t.Error("Transport mutated the caller's request headers")
	}
}

func TestTransport_StripsLowercaseBaggageHeader(t *testing.T) {
	var seen http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
	}))
	t.Cleanup(srv.Close)
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
	req.Header["baggage"] = []string{"tenant=t1"}
	resp, err := (&http.Client{Transport: httpmw.Transport(nil)}).Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	_ = resp.Body.Close()
	if v := seen.Get("Baggage"); v != "" {
		t.Errorf("provider received baggage %q, want none", v)
	}
}
