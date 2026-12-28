package docparser

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type mcHTTPFailure struct {
	status int
	after  time.Duration
}

func (e *mcHTTPFailure) Error() string { return fmt.Sprintf("%s (HTTP %d)", errMCTransient, e.status) }
func (e *mcHTTPFailure) Unwrap() error { return errMCTransient }

type mcRecovery struct {
	count     int
	pages     map[int]bool
	recovered []int
}

// Retry only inference and validation. Page output, image budgets and cross-page tables
// must be updated once, after a successful attempt. Never sleep holding a model slot.
func (r *mcRecovery) run(ctx context.Context, page int, call func(int) error) error {
	budget := 4096
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := call(budget)
		if err == nil {
			if attempt > 0 && !r.pages[page] {
				r.pages[page] = true
				r.recovered = append(r.recovered, page)
			}
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !errors.Is(err, errMCIncomplete) && !errors.Is(err, errMCTransient) && !errors.Is(err, errInvalidMinerULayout) {
			return err
		}
		if attempt == 2 {
			return fmt.Errorf("尝试 3 次后仍失败：%w", err)
		}
		if errors.Is(err, errMCTruncated) {
			budget = 8192
		}
		delay := []time.Duration{time.Second, 3 * time.Second}[attempt]
		var httpErr *mcHTTPFailure
		if errors.As(err, &httpErr) && httpErr.after > delay {
			delay = httpErr.after
		}
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= delay {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		r.count++
	}
}
