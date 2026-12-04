package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := LoadConfig()

	r := gin.Default()

	// 健康检查
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"service": "ipa-signer",
		})
	})

	// API 路由
	api := r.Group("/api")
	{
		api.POST("/sign", handleSign(cfg))
		api.GET("/udid", handleUDID(cfg))
	}

	fmt.Printf("IPA Signer starting on :%s\n", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatal(err)
	}
}
