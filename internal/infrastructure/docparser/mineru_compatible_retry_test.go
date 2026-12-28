package docparser

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestMinerUPageRetry(t *testing.T) {
	t.Parallel()
	r := mcRecovery{pages: map[int]bool{}}
	var budgets []int
	err := r.run(t.Context(), 46, func(n int) error {
		budgets = append(budgets, n)
		switch len(budgets) {
		case 1:
			return errMCTruncated
		case 2:
			return errInvalidMinerULayout
		}
		return nil
	})
	if err != nil || !reflect.DeepEqual(budgets, []int{4096, 8192, 8192}) || r.count != 2 || !reflect.DeepEqual(r.recovered, []int{46}) {
		t.Fatal(err, budgets, r)
	}
}

func TestMinerURetryLimit(t *testing.T) {
	t.Parallel()
	r := mcRecovery{pages: map[int]bool{}}
	err := r.run(t.Context(), 3, func(int) error { return errMCTransient })
	if !errors.Is(err, errMCTransient) || r.count != 2 || len(r.recovered) > 0 {
		t.Fatal(err, r)
	}
}

func TestMinerURetryCancel(t *testing.T) {
	r := mcRecovery{}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	time.AfterFunc(10*time.Millisecond, cancel)
	err := r.run(ctx, 1, func(int) error { return errMCIncomplete })
	if !errors.Is(err, context.Canceled) || r.count != 0 {
		t.Fatal(err, r)
	}
	for _, cause := range []error{errMCLayoutLimit, errors.New("401")} {
		if r.run(t.Context(), 1, func(int) error { return cause }) != cause || r.count != 0 {
			t.Fatal(cause)
		}
	}
}
