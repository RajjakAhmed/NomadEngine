package engine

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/RajjakAhmed/NomadEngine/internal/planner"
	"github.com/RajjakAhmed/NomadEngine/internal/tools"
	"github.com/RajjakAhmed/NomadEngine/internal/workflow"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http"
	"strings"
	"time"
)

type GoalRequest struct {
	Goal  string                `json:"goal"`
	Steps []planner.PlannedStep `json:"steps"`
}

func failure(c *gin.Context, status int, msg string) { c.JSON(status, gin.H{"error": msg}) }
func (e *Engine) RegisterRoutes(router *gin.Engine, token string) {
	api := router.Group("/api")
	api.Use(func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") || subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(header, "Bearer ")), []byte(token)) != 1 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "valid bearer token required"})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256*1024)
		c.Header("Cache-Control", "no-store")
		c.Next()
	})
	api.GET("/tools", func(c *gin.Context) {
		list := []gin.H{}
		for _, t := range tools.ListTools() {
			list = append(list, gin.H{"name": t.Name, "description": t.Description, "required": t.Required})
		}
		c.JSON(200, list)
	})
	plans := make(chan struct{}, 2)
	create := func(c *gin.Context) {
		select {
		case plans <- struct{}{}:
			defer func() { <-plans }()
			e.create(c)
		default:
			failure(c, 429, "planning capacity is busy")
		}
	}
	api.POST("/workflows", create)
	api.POST("/autonomous", create)
	api.GET("/workflows", e.list)
	api.GET("/workflows/:id", e.get)
	api.POST("/workflows/:id/execute", e.start)
	api.POST("/workflows/:id/cancel", e.cancel)
}
func (e *Engine) create(c *gin.Context) {
	var req GoalRequest
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		failure(c, 400, "invalid JSON request")
		return
	}
	req.Goal = strings.TrimSpace(req.Goal)
	if req.Goal == "" || len(req.Goal) > 12000 {
		failure(c, 400, "goal must contain 1–12000 bytes")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 55*time.Second)
	defer cancel()
	steps, mode := req.Steps, "manual"
	var err error
	if steps == nil {
		steps, mode, err = planner.Plan(ctx, req.Goal)
	} else {
		err = planner.Validate(steps)
	}
	if err != nil {
		failure(c, 422, err.Error())
		return
	}
	w, err := e.Repo.Create(ctx, req.Goal, steps)
	if err != nil {
		failure(c, 500, "could not save workflow")
		return
	}
	c.JSON(201, gin.H{"workflow": w, "plan": steps, "planner": mode})
}
func (e *Engine) list(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	data, err := e.Repo.List(ctx)
	if err != nil {
		failure(c, 500, "could not list workflows")
		return
	}
	c.JSON(200, data)
}
func idFrom(c *gin.Context) (string, bool) {
	id := c.Param("id")
	if _, err := uuid.Parse(id); err != nil {
		failure(c, 400, "invalid workflow ID")
		return "", false
	}
	return id, true
}
func (e *Engine) get(c *gin.Context) {
	id, ok := idFrom(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	w, err := e.Repo.Get(ctx, id)
	if workflow.IsNotFound(err) {
		failure(c, 404, "workflow not found")
		return
	}
	if err != nil {
		failure(c, 500, "could not load workflow")
		return
	}
	steps, err := e.Repo.Steps(ctx, id)
	if err != nil {
		failure(c, 500, "could not load steps")
		return
	}
	attempts, err := e.Repo.Attempts(ctx, id)
	if err != nil {
		failure(c, 500, "could not load attempts")
		return
	}
	c.JSON(200, gin.H{"workflow": w, "steps": steps, "attempts": attempts})
}
func (e *Engine) start(c *gin.Context) {
	id, ok := idFrom(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	_, err := e.Repo.Get(ctx, id)
	if workflow.IsNotFound(err) {
		failure(c, 404, "workflow not found")
		return
	}
	if err != nil {
		failure(c, 500, "could not load workflow")
		return
	}
	if err = e.Start(ctx, id); errors.Is(err, ErrBusy) {
		failure(c, 429, err.Error())
		return
	} else if errors.Is(err, workflow.ErrConflict) {
		failure(c, 409, err.Error())
		return
	} else if err != nil {
		failure(c, 500, "could not start workflow")
		return
	}
	c.JSON(202, gin.H{"status": "running", "workflow_id": id})
}
func (e *Engine) cancel(c *gin.Context) {
	id, ok := idFrom(c)
	if !ok {
		return
	}
	if !e.Cancel(id) {
		failure(c, 409, "workflow is not executing")
		return
	}
	c.JSON(202, gin.H{"status": "cancellation_requested"})
}
