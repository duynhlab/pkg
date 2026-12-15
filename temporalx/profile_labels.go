package temporalx

import (
	"context"
	"runtime/pprof"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/interceptor"
)

// activityLabelName is the profile label ADR-074 admits for worker CPU: the
// Temporal identities never get span_name (their tracer provider stays
// unwrapped for replay safety), so an activity is labelled by its type the
// way an HTTP request is labelled by its route. The value set is the
// activity types registered on the worker, never an argument or an ID.
const activityLabelName = "temporal_activity"

// activityProfileLabels runs every activity under the temporal_activity pprof
// label. It needs no profiler: with profiling off the label costs nothing.
//
// Goroutines an activity starts inherit the label for their lifetime: a DB or
// HTTP connection first dialled inside an activity keeps attributing its
// background I/O to that activity type. Read the label as "work begun under
// this activity", not an exact per-activity split.
type activityProfileLabels struct {
	interceptor.WorkerInterceptorBase
}

func (*activityProfileLabels) InterceptActivity(
	ctx context.Context, next interceptor.ActivityInboundInterceptor,
) interceptor.ActivityInboundInterceptor {
	i := &activityLabelInbound{}
	i.Next = next
	return i
}

type activityLabelInbound struct {
	interceptor.ActivityInboundInterceptorBase
}

func (a *activityLabelInbound) ExecuteActivity(
	ctx context.Context, in *interceptor.ExecuteActivityInput,
) (res any, err error) {
	name := activity.GetInfo(ctx).ActivityType.Name
	pprof.Do(ctx, pprof.Labels(activityLabelName, name), func(ctx context.Context) {
		res, err = a.Next.ExecuteActivity(ctx, in)
	})
	return res, err
}
