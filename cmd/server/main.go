package main

import (
	"context"
	"embed"
	"errors"
	"github.com/RajjakAhmed/NomadEngine/configs"
	"github.com/RajjakAhmed/NomadEngine/internal/engine"
	"github.com/RajjakAhmed/NomadEngine/internal/logger"
	"github.com/RajjakAhmed/NomadEngine/internal/store"
	"github.com/RajjakAhmed/NomadEngine/internal/workflow"
	"github.com/gin-gonic/gin"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

//go:embed web/*
var assets embed.FS

func main() {
	logger.Init()
	cfg, err := configs.Load()
	if err != nil {
		log.Fatal(err)
	}
	startup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	pool, err := store.Open(startup, cfg.DatabaseURL)
	if err != nil {
		cancel()
		log.Fatal(err)
	}
	defer pool.Close()
	// Single active engine instance; prevents recovery from interrupting another server's jobs.
	lock, err := pool.Acquire(startup)
	if err != nil {
		cancel()
		log.Fatal(err)
	}
	defer lock.Release()
	var acquired bool
	if err = lock.QueryRow(startup, "SELECT pg_try_advisory_lock(7425930)").Scan(&acquired); err != nil || !acquired {
		cancel()
		log.Fatal("another Nomad Engine instance may be running")
	}
	repo := workflow.Repository{DB: pool}
	if err = repo.Recover(startup); err != nil {
		cancel()
		log.Fatal(err)
	}
	cancel()
	root, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	e := engine.New(root, repo, 4)
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	_ = router.SetTrustedProxies(nil)
	router.Use(func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; connect-src 'self'")
		c.Next()
	})
	e.RegisterRoutes(router, cfg.Token)
	router.GET("/health", func(c *gin.Context) {
		ctx, done := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer done()
		if pool.Ping(ctx) != nil {
			c.JSON(503, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(200, gin.H{"status": "ok"})
	})
	registerWeb(router)
	server := &http.Server{Addr: cfg.Address, Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 70 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-root.Done()
		ctx, done := context.WithTimeout(context.Background(), 75*time.Second)
		defer done()
		_ = server.Shutdown(ctx)
	}()
	log.Printf("Nomad Engine listening on %s", cfg.Address)
	if err = server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("server error: %v", err)
	}
	stop()
	<-shutdownDone
	e.Wait()
}

func registerWeb(router *gin.Engine) {
	for _, asset := range []struct{ route, name, mime string }{
		{"/", "web/index.html", "text/html; charset=utf-8"},
		{"/app.js", "web/app.js", "text/javascript; charset=utf-8"},
		{"/style.css", "web/style.css", "text/css; charset=utf-8"},
	} {
		data, err := assets.ReadFile(asset.name)
		if err != nil {
			panic("missing embedded asset: " + asset.name)
		}
		router.GET(asset.route, func(c *gin.Context) { c.Header("Cache-Control", "no-cache"); c.Data(http.StatusOK, asset.mime, data) })
	}
}
