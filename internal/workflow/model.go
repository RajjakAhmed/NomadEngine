package workflow

import (
	"encoding/json"
	"time"
)

type PlanStep struct {
	Action string                 `json:"action"`
	Input  map[string]interface{} `json:"input"`
}

type Workflow struct {
	ID          string     `json:"id"`
	Goal        string     `json:"goal"`
	Status      string     `json:"status"`
	Error       string     `json:"error,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

type Step struct {
	ID         string          `json:"id"`
	WorkflowID string          `json:"workflow_id"`
	Order      int             `json:"step_order"`
	Action     string          `json:"action"`
	Input      json.RawMessage `json:"input"`
	Status     string          `json:"status"`
	RetryCount int             `json:"retry_count"`
	MaxRetries int             `json:"max_retries"`
	Output     json.RawMessage `json:"output,omitempty"`
	Error      string          `json:"error,omitempty"`
}

type Attempt struct {
	ID          string     `json:"id"`
	StepID      string     `json:"step_id"`
	Status      string     `json:"status"`
	StartedAt   time.Time  `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Error       string     `json:"error,omitempty"`
	DurationMS  *int64     `json:"duration_ms,omitempty"`
}
