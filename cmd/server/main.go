// Command server 是农场管理平台的 Gin 后端（模块化单体）。
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"mancha/internal/demand"
	"mancha/internal/dining"
	"mancha/internal/inspection"
	"mancha/internal/inventory"
	"mancha/internal/people"
	"mancha/internal/performance"
	"mancha/internal/plan"
	"mancha/internal/platform"
	"mancha/internal/processing"
	"mancha/internal/report"
	"mancha/internal/sales"
	"mancha/internal/task"
	"mancha/internal/training"
	"mancha/internal/trial"
	"mancha/internal/upload"
	"mancha/pkg/sse"
)

func main() {
	cfg := platform.LoadConfig()
	if err := os.MkdirAll(cfg.UploadDir, 0o755); err != nil {
		log.Fatalf("create upload dir: %v", err)
	}

	db, err := platform.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	if err := platform.Migrate(db); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	if err := platform.Seed(db); err != nil {
		log.Fatalf("seed: %v", err)
	}
	if err := report.Seed(db); err != nil {
		log.Fatalf("seed report: %v", err)
	}

	hub := sse.NewHub(16)
	tm := platform.NewTokenManager(cfg.JWTSecret, cfg.TokenTTL)

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.MaxMultipartMemory = 8 << 20
	r.Use(gin.Logger(), gin.Recovery())
	r.GET("/healthz", func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil || sqlDB.Ping() != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "degraded", "db": "down"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "mancha", "sse_clients": hub.Count()})
	})

	api := r.Group("/api/v1")
	api.Use(platform.IdempotencyMiddleware(db))
	ph := &platform.Handlers{DB: db, TM: tm, Hub: hub}
	protected := api.Group("")
	protected.Use(platform.AuthMiddleware(tm), platform.UserGuardMiddleware(db))
	ph.RegisterRoutes(api, protected)
	demand.RegisterRoutes(protected, db, hub)
	plan.RegisterRoutes(protected, db, hub)
	plan.RegisterReviewRoutes(protected, db, hub)
	task.RegisterRoutes(protected, db, hub)
	upload.RegisterRoutes(r, protected, db, cfg.UploadDir)
	inspection.RegisterRoutes(protected, db, hub)
	performance.RegisterRoutes(protected, db)
	inventory.RegisterRoutes(protected, db)
	processing.RegisterRoutes(protected, db)
	trial.RegisterRoutes(protected, db)
	sales.RegisterRoutes(protected, db, hub)
	training.RegisterRoutes(protected, db)
	people.RegisterRoutes(protected, db)
	report.RegisterRoutes(protected, db)
	dining.RegisterRoutes(protected, db)

	srv := &http.Server{Addr: cfg.Addr, Handler: r, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Printf("mancha server listening on %s (db=%s)", cfg.Addr, maskDSN(cfg.DatabaseURL))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func maskDSN(dsn string) string {
	if i := len(dsn); i > 40 {
		return dsn[:40] + "…"
	}
	return dsn
}
