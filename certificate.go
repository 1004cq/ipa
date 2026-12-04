package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

const certificateUploadLimit int64 = 32 << 20

func handleCertificateInfo(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg.CertMu.RLock()
		p12Path, provPath := cfg.P12Path, cfg.ProvPath
		cfg.CertMu.RUnlock()
		c.JSON(http.StatusOK, gin.H{
			"configured": strings.TrimSpace(p12Path) != "" && strings.TrimSpace(provPath) != "",
			"p12":        filepath.Base(p12Path),
			"provision":  filepath.Base(provPath),
			"source":     certificateSource(cfg, p12Path, provPath),
		})
	}
}

func handleCertificateUpload(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		if cfg.AuthToken == "" {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "证书管理要求先启用 AUTH_TOKEN"})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, certificateUploadLimit)
		p12, p12Header, err := c.Request.FormFile("p12")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请上传 .p12 证书文件"})
			return
		}
		defer p12.Close()
		provision, provisionHeader, err := c.Request.FormFile("mobileprovision")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请上传 .mobileprovision 描述文件"})
			return
		}
		defer provision.Close()
		if p12Header.Size <= 0 || p12Header.Size > 16<<20 {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "p12 文件不能超过 16 MiB"})
			return
		}
		if provisionHeader.Size <= 0 || provisionHeader.Size > 16<<20 {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "mobileprovision 文件不能超过 16 MiB"})
			return
		}
		if ext := strings.ToLower(filepath.Ext(p12Header.Filename)); ext != ".p12" && ext != ".pfx" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "证书文件必须是 .p12 或 .pfx"})
			return
		}
		if ext := strings.ToLower(filepath.Ext(provisionHeader.Filename)); ext != ".mobileprovision" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "描述文件必须是 .mobileprovision"})
			return
		}

		certDir := filepath.Join(cfg.DataDir, "certs")
		if err := os.MkdirAll(certDir, 0750); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "创建证书目录失败"})
			return
		}
		p12Path := filepath.Join(certDir, "current.p12")
		provPath := filepath.Join(certDir, "current.mobileprovision")
		p12Temp, err := saveCertificateTemp(certDir, p12)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "保存 p12 证书失败"})
			return
		}
		defer os.Remove(p12Temp)
		provTemp, err := saveCertificateTemp(certDir, provision)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "保存描述文件失败"})
			return
		}
		defer os.Remove(provTemp)
		if err := os.Rename(p12Temp, p12Path); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "启用 p12 证书失败"})
			return
		}
		if err := os.Rename(provTemp, provPath); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "启用描述文件失败"})
			return
		}

		cfg.CertMu.Lock()
		cfg.P12Path = p12Path
		cfg.ProvPath = provPath
		cfg.P12Password = c.PostForm("password")
		cfg.CertMu.Unlock()
		c.JSON(http.StatusOK, gin.H{"success": true, "p12": "current.p12", "provision": "current.mobileprovision", "message": "证书已切换，后续新任务将使用该证书"})
	}
}

func saveCertificateTemp(dir string, src multipartFile) (string, error) {
	tmp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", err
	}
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	return tmpName, nil
}

type multipartFile interface {
	io.Reader
	io.Closer
}

func certificateSource(cfg *Config, p12Path, provPath string) string {
	certDir := filepath.Join(cfg.DataDir, "certs")
	if p12Path == filepath.Join(certDir, "current.p12") && provPath == filepath.Join(certDir, "current.mobileprovision") {
		return "uploaded"
	}
	return "environment"
}
