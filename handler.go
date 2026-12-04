package main

import (
	"net/http"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

var jobQueue *JobQueue

func initQueue(cfg *Config) {
	jobQueue = NewJobQueue(cfg, 2) // 2 个并发 worker
}

func handleSign(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		file, err := c.FormFile("ipa")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请上传 IPA 文件"})
			return
		}

		id := uuid.New().String()
		uploadPath := filepath.Join(cfg.DataDir, "uploads", id+".ipa")

		if err := c.SaveUploadedFile(file, uploadPath); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "保存文件失败"})
			return
		}

		job := jobQueue.Submit(uploadPath)

		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"jobId":   job.ID,
			"status":  job.Status,
			"message": "任务已提交，请轮询状态",
		})
	}
}

func handleJobStatus(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		job, ok := jobQueue.Get(id)
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
			return
		}

		c.JSON(http.StatusOK, job)
	}
}
