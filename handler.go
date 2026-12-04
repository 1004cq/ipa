package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

var jobQueue *JobQueue

func initQueue(cfg *Config) { jobQueue = NewJobQueue(cfg, cfg.Workers) }

func ensureDataDirs(cfg *Config) error {
	for _, name := range []string{"uploads", "signed", "plists", "udids", "logs", "certs", "icons"} {
		if err := os.MkdirAll(filepath.Join(cfg.DataDir, name), 0750); err != nil {
			return err
		}
	}
	return nil
}

func authMiddleware(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		if cfg.AuthToken == "" {
			c.Next()
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer "))
		if token == "" {
			token = c.GetHeader("X-API-Token")
		}
		if token != cfg.AuthToken {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "需要有效的 API Token"})
			return
		}
		c.Next()
	}
}

func handleSign(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, cfg.MaxUploadSize+1<<20)
		file, err := c.FormFile("ipa")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请上传 IPA 文件"})
			return
		}
		if file.Size <= 0 || file.Size > cfg.MaxUploadSize {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": fmt.Sprintf("IPA 文件不能超过 %d MB", cfg.MaxUploadSize>>20)})
			return
		}
		if !strings.EqualFold(filepath.Ext(file.Filename), ".ipa") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "只支持 .ipa 文件"})
			return
		}
		id := uuid.New().String()
		uploadPath := filepath.Join(cfg.DataDir, "uploads", id+".ipa")
		if err := c.SaveUploadedFile(file, uploadPath); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "保存文件失败"})
			return
		}
		app, err := inspectIPA(uploadPath)
		if err != nil {
			os.Remove(uploadPath)
			c.JSON(http.StatusBadRequest, gin.H{"error": "无法读取 IPA 信息：" + err.Error()})
			return
		}
		iconPath := ""
		if len(app.IconData) > 0 {
			iconPath = filepath.Join(cfg.DataDir, "icons", id+app.IconExt)
			if err := os.WriteFile(iconPath, app.IconData, 0644); err == nil {
				app.IconURL = "/icons/" + id + app.IconExt
			}
			app.IconData = nil
			app.IconExt = ""
		}
		job, err := jobQueue.Submit(uploadPath, filepath.Base(file.Filename), app)
		if err != nil {
			os.Remove(uploadPath)
			if iconPath != "" {
				os.Remove(iconPath)
			}
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusAccepted, gin.H{"success": true, "jobId": job.ID, "status": job.Status, "app": job.App, "message": "任务已提交，请轮询状态"})
	}
}

func handleJobStatus(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		job, ok := jobQueue.Get(c.Param("id"))
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
			return
		}
		c.JSON(http.StatusOK, job)
	}
}

const maxLogResponse = 1 << 20

func handleJobLog(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		job, ok := jobQueue.Get(c.Param("id"))
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
			return
		}
		file, err := os.Open(job.LogPath)
		if err != nil {
			if os.IsNotExist(err) {
				c.JSON(http.StatusNotFound, gin.H{"error": "任务日志尚未生成"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "读取任务日志失败"})
			return
		}
		defer file.Close()
		content, err := io.ReadAll(io.LimitReader(file, maxLogResponse+1))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "读取任务日志失败"})
			return
		}
		truncated := len(content) > maxLogResponse
		if truncated {
			content = content[:maxLogResponse]
		}
		c.JSON(http.StatusOK, gin.H{"jobId": job.ID, "status": job.Status, "content": string(content), "truncated": truncated})
	}
}

func handleJobList(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"items": jobQueue.List()}) }
}

func handleJobCleanup(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		removed := jobQueue.CleanupExpired()
		c.JSON(http.StatusOK, gin.H{"success": true, "removed": removed, "retention": cfg.Retention.String()})
	}
}
