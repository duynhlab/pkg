package httpmw

import (
	"net/http"
	"strings"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/baggage"
)

// Transport wraps base so every outbound request carries the W3C
// traceparent (the global propagator obsx installed) and opens a client span
// that joins the caller's trace. It is the one sanctioned way for a service to
// instrument a plain net/http client: the fleet lint policy (ADR-072) rejects
// a direct otelhttp import outside the shared package, so a service that
// talks to a provider over HTTP takes its transport from here. Only headers
// are touched — a body-level signature stays intact. A nil base means
// http.DefaultTransport.
//
// Since v0.5.0 it drops every W3C baggage member, from the context and from
// any Baggage header, before the request leaves: application baggage never
// reaches a third party (ADR-075).
func Transport(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return stripBaggage{next: otelhttp.NewTransport(base)}
}

// stripBaggage drops every baggage member before the request leaves the
// platform (ADR-075): Transport is the client for third-party providers, and
// the propagator would otherwise forward any approved key, such as the k6 run
// ID, to them. traceparent is unaffected. The caller's request is not mutated.
type stripBaggage struct{ next http.RoundTripper }

func (s stripBaggage) RoundTrip(r *http.Request) (*http.Response, error) {
	out := r.Clone(baggage.ContextWithoutBaggage(r.Context()))
	for k := range out.Header {
		if strings.EqualFold(k, "Baggage") {
			delete(out.Header, k)
		}
	}
	return s.next.RoundTrip(out)
}

// Handler wraps a plain net/http handler (one that does not run under Gin, so
// Tracing cannot see it) in a server span named operation, joining the
// incoming traceparent. The mockpay stub in payment-service is the case it
// exists for: an in-process provider whose webhook must land in the same
// trace as the charge that caused it.
func Handler(h http.Handler, operation string) http.Handler {
	return otelhttp.NewHandler(h, operation)
}
