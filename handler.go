package main

import (
	"github.com/gin-gonic/gin"
)

func handleSign(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		// TODO: 实现 IPA 上传 + zsign 签名 + 生成 manifest
		c.JSON(200, gin.H{
			"message": "Sign endpoint ready",
			"note":    "Implement zsign call here",
		})
	}
}

func handleUDID(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		// TODO: 实现 .mobileconfig 生成与 UDID 回调
		c.JSON(200, gin.H{
			"message": "UDID collection endpoint ready",
		})
	}
}
