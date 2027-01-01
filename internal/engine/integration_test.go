package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/RajjakAhmed/NomadEngine/internal/store"
	"github.com/RajjakAhmed/NomadEngine/internal/workflow"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestOfflineWorkflowIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires isolated TEST_DATABASE_URL")
	}
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("BRAVE_SEARCH_API_KEY", "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := workflow.Repository{DB: pool}
	e := New(ctx, repo, 1)
	defer e.Wait()
	router := gin.New()
	token := "integration-test-token-at-least-24"
	e.RegisterRoutes(router, token)
	request := func(method, path string, data any, auth bool) *httptest.ResponseRecorder {
		body, _ := json.Marshal(data)
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if auth {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		return recorder
	}
	if r := request("GET", "/api/workflows", nil, false); r.Code != 401 {
		t.Fatalf("unauthenticated request returned %d", r.Code)
	}
	r := request(http.MethodPost, "/api/workflows", map[string]any{"goal": "integration test", "steps": []workflow.PlanStep{{Action: "summarize_text", Input: map[string]any{"text": "Example document"}}, {Action: "generate_email", Input: map[string]any{"context": "$step.1.summary"}}}}, true)
	if r.Code != 201 {
		t.Fatalf("plan: %d %s", r.Code, r.Body.String())
	}
	var created struct {
		Workflow workflow.Workflow `json:"workflow"`
	}
	if err = json.Unmarshal(r.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	id := created.Workflow.ID
	defer pool.Exec(context.Background(), "DELETE FROM workflows WHERE id=$1", id)
	if r = request(http.MethodPost, "/api/workflows/"+id+"/execute", nil, true); r.Code != 202 {
		t.Fatalf("start: %d %s", r.Code, r.Body.String())
	}
	e.Wait()
	r = request(http.MethodGet, "/api/workflows/"+id, nil, true)
	if r.Code != 200 {
		t.Fatalf("get: %d %s", r.Code, r.Body.String())
	}
	var detail struct {
		Workflow workflow.Workflow  `json:"workflow"`
		Steps    []workflow.Step    `json:"steps"`
		Attempts []workflow.Attempt `json:"attempts"`
	}
	if err = json.Unmarshal(r.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Workflow.Status != "completed" || len(detail.Attempts) != 2 || len(detail.Steps) != 2 || len(detail.Steps[1].Output) == 0 {
		t.Fatalf("unexpected detail: %s", r.Body.String())
	}
	if r = request(http.MethodPost, "/api/workflows/"+id+"/execute", nil, true); r.Code != 409 {
		t.Fatalf("duplicate execution: %d", r.Code)
	}
}
