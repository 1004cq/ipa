package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := LoadConfig()
	if err := ensureDataDirs(cfg); err != nil {
		log.Fatalf("初始化数据目录失败: %v", err)
	}
	initQueue(cfg)

	r := gin.Default()
	r.Static("/static", "./static")
	r.Static("/signed", cfg.DataDir+"/signed")
	r.Static("/plists", cfg.DataDir+"/plists")
	r.Static("/icons", cfg.DataDir+"/icons")
	r.StaticFile("/", "./static/index.html")
	r.StaticFile("/udid-success", "./static/index.html")
	r.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "ipa-signer"}) })

	api := r.Group("/api")
	api.POST("/sign", handleSign(cfg))
	api.GET("/job/:id", handleJobStatus(cfg))
	api.GET("/job/:id/log", handleJobLog(cfg))
	api.GET("/jobs", handleJobList(cfg))
	api.POST("/jobs/cleanup", handleJobCleanup(cfg))
	api.GET("/udids", handleListUDIDs(cfg))
	api.GET("/certificate", handleCertificateInfo(cfg))
	api.POST("/certificate", handleCertificateUpload(cfg))
	api.GET("/udid/session", handleCreateUDIDSession(cfg))
	api.GET("/udid/session/:id", handleUDIDSessionStatus())
	api.GET("/udid/config", handleGetUDIDConfig(cfg))
	api.POST("/udid/callback", handleUDIDCallback(cfg))

	server := &http.Server{Addr: ":" + cfg.Port, Handler: r, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Minute, WriteTimeout: 30 * time.Minute, IdleTimeout: 90 * time.Second}
	go func() {
		fmt.Printf("IPA Signer starting on :%s (workers=%d, timeout=%s)\n", cfg.Port, cfg.Workers, cfg.JobTimeout)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP 服务异常: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("优雅停机失败: %v", err)
	}
}
