package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := LoadConfig()
	initQueue(cfg)

	r := gin.Default()

	// 静态文件
	r.Static("/static", "./static")
	r.StaticFile("/", "./static/index.html")
	r.StaticFile("/udid-success", "./static/index.html")

	// 健康检查
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "ipa-signer"})
	})

	// API
	api := r.Group("/api")
	{
		api.POST("/sign", handleSign(cfg))
		api.GET("/job/:id", handleJobStatus(cfg))
		api.GET("/udid/config", handleGetUDIDConfig(cfg))
		api.POST("/udid/callback", handleUDIDCallback(cfg))
	}

	fmt.Printf("IPA Signer starting on :%s (with task queue)\n", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatal(err)
	}
}
