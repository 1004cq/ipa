package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func handleSign(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		file, err := c.FormFile("ipa")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请上传 IPA 文件"})
			return
		}

		id := uuid.New().String()
		uploadPath := filepath.Join(cfg.DataDir, "uploads", id+".ipa")
		signedPath := filepath.Join(cfg.DataDir, "signed", id+".ipa")
		plistPath := filepath.Join(cfg.DataDir, "plists", id+".plist")

		if err := c.SaveUploadedFile(file, uploadPath); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "保存文件失败"})
			return
		}
		defer os.Remove(uploadPath)

		// 调用 zsign
		cmd := exec.Command("zsign",
			"-k", cfg.P12Path,
			"-p", cfg.P12Password,
			"-m", cfg.ProvPath,
			"-o", signedPath,
			"-f", uploadPath,
		)
		if output, err := cmd.CombinedOutput(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error":  "签名失败",
				"detail": string(output),
			})
			return
		}

		// 生成简单 manifest.plist
		ipaURL := fmt.Sprintf("%s/signed/%s.ipa", cfg.BaseURL, id)
		manifest := generateManifest(id, "com.example.app", "1.0", "Signed App", ipaURL)
		if err := os.WriteFile(plistPath, []byte(manifest), 0644); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "生成 plist 失败"})
			return
		}

		installURL := fmt.Sprintf("itms-services://?action=download-manifest&url=%s/plists/%s.plist", cfg.BaseURL, id)

		c.JSON(http.StatusOK, gin.H{
			"success":    true,
			"id":         id,
			"installUrl": installURL,
			"message":    "签名成功，请使用 iPhone Safari 打开安装链接",
		})
	}
}

func handleUDID(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 简单返回提示，完整 mobileconfig 可后续实现
		c.JSON(http.StatusOK, gin.H{
			"message": "UDID 收集接口已就绪",
			"tip":     "完整实现需生成 .mobileconfig 并处理回调",
		})
	}
}

func generateManifest(id, bundleID, version, title, ipaURL string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>items</key>
  <array>
    <dict>
      <key>assets</key>
      <array>
        <dict>
          <key>kind</key>
          <string>software-package</string>
          <key>url</key>
          <string>%s</string>
        </dict>
      </array>
      <key>metadata</key>
      <dict>
        <key>bundle-identifier</key>
        <string>%s</string>
        <key>bundle-version</key>
        <string>%s</string>
        <key>kind</key>
        <string>software</string>
        <key>title</key>
        <string>%s</string>
      </dict>
    </dict>
  </array>
</dict>
</plist>`, ipaURL, bundleID, version, title)
}
