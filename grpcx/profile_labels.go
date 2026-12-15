package grpcx

import (
	"context"
	"os"
	"regexp"
	"runtime/pprof"

	"go.opentelemetry.io/otel/baggage"
	"google.golang.org/grpc"
)

// ADR-074 admits one test-only profile label: the k6 run that sent the
// request, so two load runs can be diffed in Pyroscope. k6 sends it as the
// baggage member k6.test_run_id (approved under ADR-075). httpmw carries the
// same logic for HTTP; the two modules sit on one layer and cannot share it.
const (
	k6RunBaggageKey = "k6.test_run_id"
	k6RunLabelName  = "k6_test_run_id"
	// k6RunLabelEnv turns the label on. Only local-stack and Kind set it:
	// a per-run value must never reach a long-lived environment.
	k6RunLabelEnv = "PROFILING_K6_RUN_LABEL"
)

var k6RunValue = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// k6RunFromContext returns the run ID from the extracted baggage, or false
// when it is absent or outside the allowed pattern.
func k6RunFromContext(ctx context.Context) (string, bool) {
	v := baggage.FromContext(ctx).Member(k6RunBaggageKey).Value()
	return v, k6RunValue.MatchString(v)
}

// k6RunLabel returns interceptors that run the handler under the
// k6_test_run_id pprof label. Disabled, they pass straight through. They must
// run after the otelgrpc stats handler, which extracts the baggage.
//
// Goroutines the handler starts inherit the label for their lifetime, as they
// inherit span_name; a pooled connection dialled during a run keeps that run's
// ID. Accepted: the label exists only in test environments.
func k6RunLabel(enabled bool) (grpc.UnaryServerInterceptor, grpc.StreamServerInterceptor) {
	if !enabled {
		return passUnary, passStream
	}
	unary := func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, h grpc.UnaryHandler) (resp any, err error) {
		run, ok := k6RunFromContext(ctx)
		if !ok {
			return h(ctx, req)
		}
		pprof.Do(ctx, pprof.Labels(k6RunLabelName, run), func(ctx context.Context) {
			resp, err = h(ctx, req)
		})
		return resp, err
	}
	stream := func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, h grpc.StreamHandler) (err error) {
		run, ok := k6RunFromContext(ss.Context())
		if !ok {
			return h(srv, ss)
		}
		pprof.Do(ss.Context(), pprof.Labels(k6RunLabelName, run), func(ctx context.Context) {
			err = h(srv, labelledStream{ServerStream: ss, ctx: ctx})
		})
		return err
	}
	return unary, stream
}

func passUnary(ctx context.Context, req any, _ *grpc.UnaryServerInfo, h grpc.UnaryHandler) (any, error) {
	return h(ctx, req)
}

func passStream(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, h grpc.StreamHandler) error {
	return h(srv, ss)
}

type labelledStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s labelledStream) Context() context.Context { return s.ctx }

func k6RunLabelEnabled() bool { return os.Getenv(k6RunLabelEnv) == "true" }
