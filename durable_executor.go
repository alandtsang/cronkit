package cronkit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/alandtsang/cronkit/locker"
	"github.com/alandtsang/cronkit/observe"
	"github.com/alandtsang/cronkit/store"
)

type durableClaimLease struct {
	m *DurableManager
	c store.Claim
}

func (l durableClaimLease) Key() string   { return l.c.Trigger.ID }
func (l durableClaimLease) Token() string { return l.c.Token }
func (l durableClaimLease) Renew(ctx context.Context, ttl time.Duration) error {
	start := time.Now()
	_, err := l.m.opts.Store.RenewClaim(ctx, l.c.Trigger.Job.Namespace, l.Key(), l.Token(), ttl)
	if err == nil && (time.Since(start) >= ttl/3 || ctx.Err() != nil) {
		return store.ErrClaimLost
	}
	return err
}
func (l durableClaimLease) Release(context.Context) error { return nil }

func durableLockKey(k store.JobKey) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%d:%s%s", len(k.Namespace), k.Namespace, k.Name)))
	return "durable:" + hex.EncodeToString(h[:])
}

func (m *DurableManager) executeClaim(parent context.Context, c store.Claim) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	ttl := m.opts.LeaseTTL
	finalCtx, cancelFinal := context.WithCancel(context.Background())
	defer cancelFinal()
	// Disable completion before waking the handler: it may return immediately
	// on cancellation and enter the finalizer on another goroutine.
	loseLease := func() { cancelFinal(); cancel() }
	stopClaim, claimResult := maintainLease(durableClaimLease{m, c}, ttl, loseLease)
	var jobLease locker.Lease
	var stopJob func()
	var jobResult <-chan error
	result := store.Completion{Namespace: c.Trigger.Job.Namespace, TriggerID: c.Trigger.ID, ClaimToken: c.Token, State: store.Failed}
	normal := false
	defer func() {
		if !normal {
			p := recover()
			result.State = store.Failed
			result.Error = fmt.Sprintf("execution panic or abnormal exit: %v", p)
			result.RetryAfter = nil
		}
		// Keep both renewers alive until Complete returns. A successful
		// Complete consumes the claim, so a concurrent renewal may see Lost.
		var completeErr error
		completed := false
		if finalCtx.Err() == nil {
			op, finish := context.WithTimeout(finalCtx, ttl/3)
			result.Error = durableErrorText(result.Error)
			completeErr = safeDurableCall(func() error { return m.opts.Store.Complete(op, result) })
			finish()
			completed = completeErr == nil
			m.report(completeErr)
		}
		stopClaim()
		if err := <-claimResult; err != nil && !(completed && errors.Is(err, store.ErrClaimLost)) {
			m.report(err)
		}
		if stopJob != nil {
			stopJob()
			m.report(<-jobResult)
		}
		if jobLease != nil {
			op, finish := context.WithTimeout(context.Background(), ttl/3)
			m.report(safeDurableCall(func() error { return jobLease.Release(op) }))
			finish()
		}
	}()
	run := func() {
		op, finish := context.WithTimeout(ctx, ttl/3)
		j, err := m.opts.Store.GetJob(op, c.Trigger.Job)
		finish()
		if err != nil {
			result.Error = err.Error()
			return
		}
		handler := m.handlers[j.Key.Name]
		if !j.Enabled || j.Version != c.Trigger.ConfigVersion || handler == nil {
			result.State = store.Skipped
			result.Error = "job disabled, changed or unavailable"
			return
		}
		if j.Concurrency != store.Allow {
			if j.Concurrency != store.Forbid {
				result.Error = "unsupported durable concurrency policy"
				return
			}
			op, finish := context.WithTimeout(ctx, ttl/3)
			acquiredAt := time.Now()
			jobLease, err = m.opts.Locker.Acquire(op, durableLockKey(j.Key), locker.AcquireOptions{Owner: m.opts.InstanceID, TTL: ttl})
			if err == nil && (time.Since(acquiredAt) >= ttl/3 || op.Err() != nil || jobLease == nil) {
				err = locker.ErrLost
			}
			finish()
			if m.observer != nil {
				m.observer.Record("acquire_lease", acquiredAt, observe.Classify(err))
			}
			if err != nil {
				result.Error = err.Error()
				if errors.Is(err, locker.ErrHeld) {
					result.State = store.Skipped
				}
				return
			}
			stopJob, jobResult = maintainLease(jobLease, ttl, loseLease)
		}
		op, finish = context.WithTimeout(ctx, ttl/3)
		current, err := m.opts.Store.GetJob(op, c.Trigger.Job)
		finish()
		if err != nil {
			result.Error = err.Error()
			return
		}
		if !current.Enabled || current.Version != j.Version {
			result.State = store.Skipped
			result.Error = "job configuration changed before handler entry"
			return
		}
		if j.Timeout > 0 {
			var finish context.CancelFunc
			ctx, finish = context.WithTimeout(ctx, j.Timeout)
			defer finish()
		}
		if ctx.Err() == nil {
			if m.observer == nil {
				err = handler(ctx)
			} else {
				err = m.observeHandler(ctx, handler)
			}
		}
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			result.State = store.TimedOut
			result.Error = ctx.Err().Error()
		case ctx.Err() != nil:
			result.State = store.ExecutionAborted
			result.Error = ctx.Err().Error()
		case err != nil:
			result.Error = err.Error()
			if c.Trigger.Attempt < j.Retry.MaxAttempts {
				p := RetryPolicy{MaxAttempts: j.Retry.MaxAttempts, InitialBackoff: j.Retry.InitialBackoff, MaxBackoff: j.Retry.MaxBackoff, Exponential: j.Retry.Exponential, Jitter: j.Retry.Jitter}
				delay := p.delay(c.Trigger.Attempt).Truncate(time.Microsecond)
				result.RetryAfter = &delay
			}
		default:
			result.State = store.Succeeded
		}
	}
	run()
	normal = true
}

func durableErrorText(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	if len(s) <= 65535 {
		return s
	}
	s = s[:65535]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

func safeDurableCall(fn func() error) (err error) {
	normal := false
	defer func() {
		if !normal {
			p := recover()
			err = fmt.Errorf("provider panic: %v", p)
		}
	}()
	err = fn()
	normal = true
	return err
}

func (m *DurableManager) observeHandler(ctx context.Context, handler JobHandler) (err error) {
	start := time.Now()
	result := observe.Result("abnormal_exit")
	defer func() { m.observer.Record("handler", start, result) }()
	err = handler(ctx)
	result = observe.Classify(err)
	if ctx.Err() != nil {
		result = observe.Classify(ctx.Err())
	}
	return err
}
