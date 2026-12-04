package main

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

func main() {
	r := gin.Default()

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
			"service": "ipa-signer",
		})
	})

	fmt.Println("IPA Signer starting on :8080")
	r.Run(":8080")
}
