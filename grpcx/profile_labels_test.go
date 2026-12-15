package grpcx

import (
	"context"
	"runtime/pprof"
	"testing"

	"go.opentelemetry.io/otel/baggage"
	"google.golang.org/grpc"
)

func withRunBaggage(t *testing.T, value string) context.Context {
	t.Helper()
	m, err := baggage.NewMemberRaw(k6RunBaggageKey, value)
	if err != nil {
		t.Fatalf("baggage member: %v", err)
	}
	b, err := baggage.New(m)
	if err != nil {
		t.Fatalf("baggage: %v", err)
	}
	return baggage.ContextWithBaggage(context.Background(), b)
}

func runUnary(t *testing.T, enabled bool, ctx context.Context) (string, bool) {
	t.Helper()
	unary, _ := k6RunLabel(enabled)
	var got string
	var ok bool
	_, err := unary(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/x/y"},
		func(ctx context.Context, _ any) (any, error) {
			got, ok = pprof.Label(ctx, k6RunLabelName)
			return nil, nil
		})
	if err != nil {
		t.Fatalf("unary: %v", err)
	}
	return got, ok
}

func TestK6RunLabel_SetsLabelFromBaggage(t *testing.T) {
	got, ok := runUnary(t, true, withRunBaggage(t, "e2e-20261215T0900"))
	if !ok || got != "e2e-20261215T0900" {
		t.Fatalf("label = %q, %v; want the baggage value", got, ok)
	}
}

func TestK6RunLabel_OffByDefault(t *testing.T) {
	if _, ok := runUnary(t, false, withRunBaggage(t, "run1")); ok {
		t.Fatal("label set with the flag off")
	}
}

func TestK6RunLabel_IgnoresInvalidAndAbsentValues(t *testing.T) {
	if _, ok := runUnary(t, true, context.Background()); ok {
		t.Error("label set without baggage")
	}
	if _, ok := runUnary(t, true, withRunBaggage(t, "has%20space")); ok {
		t.Error("label set for a value outside the allowed pattern")
	}
}

func TestK6RunLabel_Stream(t *testing.T) {
	_, stream := k6RunLabel(true)
	var got string
	err := stream(nil, fakeServerStream{ctx: withRunBaggage(t, "run2")},
		&grpc.StreamServerInfo{FullMethod: "/x/s"},
		func(_ any, ss grpc.ServerStream) error {
			got, _ = pprof.Label(ss.Context(), k6RunLabelName)
			return nil
		})
	if err != nil || got != "run2" {
		t.Fatalf("stream label = %q, err %v", got, err)
	}
}

func TestK6RunLabelEnabled_ReadsTheFlag(t *testing.T) {
	t.Setenv(k6RunLabelEnv, "")
	if k6RunLabelEnabled() {
		t.Error("enabled with the flag unset")
	}
	t.Setenv(k6RunLabelEnv, "true")
	if !k6RunLabelEnabled() {
		t.Error("disabled with the flag set to true")
	}
}
