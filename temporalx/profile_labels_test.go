package temporalx

import (
	"context"
	"runtime/pprof"
	"testing"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/interceptor"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/worker"
)

func TestActivityProfileLabel_NamesTheActivityType(t *testing.T) {
	var s testsuite.WorkflowTestSuite
	env := s.NewTestActivityEnvironment()
	env.SetWorkerOptions(worker.Options{
		Interceptors: []interceptor.WorkerInterceptor{&activityProfileLabels{}},
	})
	reserve := func(ctx context.Context) (string, error) {
		v, _ := pprof.Label(ctx, activityLabelName)
		return v, nil
	}
	env.RegisterActivityWithOptions(reserve, activity.RegisterOptions{Name: "ReserveInventory"})

	val, err := env.ExecuteActivity("ReserveInventory")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	var got string
	if err := val.Get(&got); err != nil {
		t.Fatalf("result: %v", err)
	}
	if got != "ReserveInventory" {
		t.Fatalf("temporal_activity = %q, want ReserveInventory", got)
	}
}

func TestBuildWorkerOptions_InstallsTheProfileLabelInterceptor(t *testing.T) {
	o := buildWorkerOptions()
	n := 0
	for _, i := range o.Interceptors {
		if _, ok := i.(*activityProfileLabels); ok {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("activityProfileLabels installed %d times, want 1", n)
	}
}
