package main

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestCancellationDoesNotHideJoinedFailures(t *testing.T) {
	failure := errors.New("cleanup failed")
	for name, tc := range map[string]struct {
		err   error
		clean bool
	}{
		"cancel":             {context.Canceled, true},
		"joined cancel":      {errors.Join(context.Canceled), true},
		"failure":            {failure, false},
		"cancel and failure": {errors.Join(context.Canceled, failure), false},
		"wrapped join":       {fmt.Errorf("run: %w", errors.Join(context.Canceled, failure)), false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := cancellationOnly(tc.err); got != tc.clean {
				t.Fatalf("cancellationOnly(%v) = %v, want %v", tc.err, got, tc.clean)
			}
		})
	}
}
