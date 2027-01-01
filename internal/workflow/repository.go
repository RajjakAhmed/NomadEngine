package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrConflict = errors.New("workflow is not pending")

type Repository struct{ DB *pgxpool.Pool }

const wfFields = "id::text,goal,status,error,created_at,updated_at,started_at,completed_at"

type scanner interface{ Scan(...any) error }

func scanWorkflow(row scanner) (Workflow, error) {
	var w Workflow
	err := row.Scan(&w.ID, &w.Goal, &w.Status, &w.Error, &w.CreatedAt, &w.UpdatedAt, &w.StartedAt, &w.CompletedAt)
	return w, err
}
func (r Repository) Create(ctx context.Context, goal string, plan []PlanStep) (Workflow, error) {
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return Workflow{}, err
	}
	defer tx.Rollback(ctx)
	w, err := scanWorkflow(tx.QueryRow(ctx, "INSERT INTO workflows(id,goal,status) VALUES($1,$2,'pending') RETURNING "+wfFields, uuid.NewString(), goal))
	if err != nil {
		return w, err
	}
	for i, s := range plan {
		input, err := json.Marshal(s.Input)
		if err != nil {
			return w, err
		}
		_, err = tx.Exec(ctx, "INSERT INTO steps(id,workflow_id,step_order,action,input) VALUES($1,$2,$3,$4,$5)", uuid.NewString(), w.ID, i+1, s.Action, input)
		if err != nil {
			return w, err
		}
	}
	return w, tx.Commit(ctx)
}
func (r Repository) Get(ctx context.Context, id string) (Workflow, error) {
	return scanWorkflow(r.DB.QueryRow(ctx, "SELECT "+wfFields+" FROM workflows WHERE id=$1", id))
}
func (r Repository) List(ctx context.Context) ([]Workflow, error) {
	rows, err := r.DB.Query(ctx, "SELECT "+wfFields+" FROM workflows ORDER BY created_at DESC LIMIT 100")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Workflow{}
	for rows.Next() {
		w, err := scanWorkflow(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, w)
	}
	return result, rows.Err()
}
func (r Repository) Steps(ctx context.Context, id string) ([]Step, error) {
	rows, err := r.DB.Query(ctx, "SELECT id::text,workflow_id::text,step_order,action,input,status,retry_count,max_retries,output,error FROM steps WHERE workflow_id=$1 ORDER BY step_order", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Step{}
	for rows.Next() {
		var s Step
		if err = rows.Scan(&s.ID, &s.WorkflowID, &s.Order, &s.Action, &s.Input, &s.Status, &s.RetryCount, &s.MaxRetries, &s.Output, &s.Error); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
func (r Repository) Attempts(ctx context.Context, id string) ([]Attempt, error) {
	rows, err := r.DB.Query(ctx, "SELECT e.id::text,e.step_id::text,e.status,e.started_at,e.completed_at,coalesce(e.error,''),e.duration_ms FROM step_executions e JOIN steps s ON s.id=e.step_id WHERE s.workflow_id=$1 ORDER BY e.started_at", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Attempt{}
	for rows.Next() {
		var a Attempt
		if err = rows.Scan(&a.ID, &a.StepID, &a.Status, &a.StartedAt, &a.CompletedAt, &a.Error, &a.DurationMS); err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}
func (r Repository) Claim(ctx context.Context, id string) error {
	tag, err := r.DB.Exec(ctx, "UPDATE workflows SET status='running',started_at=now(),updated_at=now() WHERE id=$1 AND status='pending'", id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrConflict
	}
	return nil
}
func (r Repository) BeginAttempt(ctx context.Context, stepID string) (string, error) {
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, "UPDATE steps SET status='running',updated_at=now() WHERE id=$1 AND status IN ('pending','running')", stepID)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", fmt.Errorf("step cannot run")
	}
	id := uuid.NewString()
	_, err = tx.Exec(ctx, "INSERT INTO step_executions(id,step_id,status) VALUES($1,$2,'running')", id, stepID)
	if err != nil {
		return "", err
	}
	return id, tx.Commit(ctx)
}
func (r Repository) EndAttempt(ctx context.Context, stepID, attemptID string, output map[string]any, runErr error, final bool) error {
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	status, msg, stepStatus := "completed", "", "completed"
	var raw []byte
	if runErr != nil {
		status = "failed"
		msg = runErr.Error()
		stepStatus = "running"
		if final {
			stepStatus = "failed"
		}
	} else {
		raw, err = json.Marshal(output)
		if err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, "UPDATE step_executions SET status=$1,error=$2,output=$3,completed_at=now(),duration_ms=(extract(epoch from (now()-started_at))*1000)::bigint WHERE id=$4", status, msg, raw, attemptID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE steps SET status=$1,error=$2,output=$3, retry_count=retry_count+CASE WHEN $4 THEN 1 ELSE 0 END,updated_at=now() WHERE id=$5", stepStatus, msg, raw, runErr != nil, stepID)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (r Repository) Finish(ctx context.Context, id, status, msg string) error {
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if status != "completed" {
		if _, err = tx.Exec(ctx, "UPDATE step_executions SET status='failed',error=$2,completed_at=now() WHERE status='running' AND step_id IN (SELECT id FROM steps WHERE workflow_id=$1)", id, msg); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE steps SET status=$2,error=$3,updated_at=now() WHERE workflow_id=$1 AND status='running'", id, status, msg); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, "UPDATE workflows SET status=$2,error=$3,completed_at=now(),updated_at=now() WHERE id=$1 AND status='running'", id, status, msg)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrConflict
	}
	return tx.Commit(ctx)
}

// Recover marks interrupted jobs failed; rerunning external actions automatically is deliberately avoided.
func (r Repository) Recover(ctx context.Context) error {
	rows, err := r.DB.Query(ctx, "SELECT id::text FROM workflows WHERE status='running'")
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err = r.Finish(ctx, id, "failed", "interrupted by server restart"); err != nil && !errors.Is(err, ErrConflict) {
			return err
		}
	}
	return nil
}
func IsNotFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
