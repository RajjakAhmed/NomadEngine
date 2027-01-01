package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/RajjakAhmed/NomadEngine/internal/planner"
	"github.com/RajjakAhmed/NomadEngine/internal/tools"
	"github.com/RajjakAhmed/NomadEngine/internal/workflow"
	"log/slog"
	"sync"
	"time"
)

var ErrBusy = errors.New("all execution workers are busy")

type Engine struct {
	Repo    workflow.Repository
	root    context.Context
	sem     chan struct{}
	mu      sync.Mutex
	running map[string]context.CancelFunc
	wg      sync.WaitGroup
}

func New(ctx context.Context, repo workflow.Repository, workers int) *Engine {
	return &Engine{Repo: repo, root: ctx, sem: make(chan struct{}, workers), running: map[string]context.CancelFunc{}}
}
func (e *Engine) Start(ctx context.Context, id string) error {
	if err := e.root.Err(); err != nil {
		return err
	}
	select {
	case e.sem <- struct{}{}:
	default:
		return ErrBusy
	}
	if err := e.Repo.Claim(ctx, id); err != nil {
		<-e.sem
		return err
	}
	job, cancel := context.WithTimeout(e.root, 10*time.Minute)
	e.mu.Lock()
	e.running[id] = cancel
	e.mu.Unlock()
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		defer func() { cancel(); e.mu.Lock(); delete(e.running, id); e.mu.Unlock(); <-e.sem }()
		status, msg := "completed", ""
		defer func() {
			if recover() != nil {
				status = "failed"
				msg = "unexpected execution failure"
			}
			final, c := context.WithTimeout(context.Background(), 10*time.Second)
			defer c()
			if err := e.Repo.Finish(final, id, status, msg); err != nil {
				slog.Error("workflow finalization failed", "workflow_id", id)
			}
		}()
		if err := e.execute(job, id); err != nil {
			status = "failed"
			msg = err.Error()
			if errors.Is(job.Err(), context.Canceled) {
				status = "cancelled"
				msg = "execution cancelled"
			}
			if errors.Is(job.Err(), context.DeadlineExceeded) {
				msg = "execution deadline exceeded"
			}
		}
	}()
	return nil
}
func (e *Engine) Cancel(id string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	cancel, ok := e.running[id]
	if ok {
		cancel()
	}
	return ok
}
func (e *Engine) Wait() { e.wg.Wait() }
func (e *Engine) execute(ctx context.Context, id string) error {
	steps, err := e.Repo.Steps(ctx, id)
	if err != nil {
		return fmt.Errorf("unable to load steps")
	}
	if len(steps) == 0 {
		return fmt.Errorf("empty workflow")
	}
	outputs := map[int]map[string]any{}
	for _, step := range steps {
		if err = ctx.Err(); err != nil {
			return err
		}
		var input map[string]any
		if err = json.Unmarshal(step.Input, &input); err != nil {
			return fmt.Errorf("invalid persisted input")
		}
		input, err = planner.Resolve(input, outputs)
		if err != nil {
			return err
		}
		attempts := step.MaxRetries
		if attempts < 1 {
			attempts = 1
		}
		if attempts > 3 {
			attempts = 3
		}
		var runErr error
		for i := 0; i < attempts; i++ {
			if err = ctx.Err(); err != nil {
				return err
			}
			attemptID, err := e.Repo.BeginAttempt(ctx, step.ID)
			if err != nil {
				return fmt.Errorf("unable to create attempt")
			}
			stepCtx, stop := context.WithTimeout(ctx, 60*time.Second)
			var result map[string]any
			result, runErr = tools.Execute(stepCtx, step.Action, input)
			stop()
			final := i == attempts-1 || ctx.Err() != nil
			persist, done := context.WithTimeout(context.Background(), 10*time.Second)
			err = e.Repo.EndAttempt(persist, step.ID, attemptID, result, runErr, final)
			done()
			if err != nil {
				return fmt.Errorf("unable to persist step result")
			}
			if runErr == nil {
				outputs[step.Order] = result
				break
			}
			if final {
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(i+1) * time.Second):
			}
		}
		if runErr != nil {
			return fmt.Errorf("step %d (%s): %w", step.Order, step.Action, runErr)
		}
	}
	return ctx.Err()
}
