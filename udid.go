package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

// 生成简单的 mobileconfig（示例骨架）
func generateMobileConfig(callbackURL string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>PayloadContent</key>
  <dict>
    <key>URL</key>
    <string>%s</string>
    <key>DeviceAttributes</key>
    <array>
      <string>UDID</string>
      <string>IMEI</string>
      <string>ICCID</string>
      <string>VERSION</string>
      <string>PRODUCT</string>
    </array>
  </dict>
  <key>PayloadOrganization</key>
  <string>IPA Signer</string>
  <key>PayloadDisplayName</key>
  <string>获取 UDID</string>
  <key>PayloadVersion</key>
  <integer>1</integer>
  <key>PayloadUUID</key>
  <string>UDID-COLLECTOR</string>
  <key>PayloadIdentifier</key>
  <string>com.ipa.udid</string>
  <key>PayloadDescription</key>
  <string>用于收集设备 UDID</string>
  <key>PayloadType</key>
  <string>Profile Service</string>
</dict>
</plist>`, callbackURL)
}

func handleGetUDIDConfig(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		callback := cfg.BaseURL + "/api/udid/callback"
		config := generateMobileConfig(callback)
		c.Header("Content-Type", "application/x-apple-aspen-config")
		c.Header("Content-Disposition", "attachment; filename=udid.mobileconfig")
		c.String(http.StatusOK, config)
	}
}

func handleUDIDCallback(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		// iOS 会 POST 一个 plist，这里做简单处理
		body, _ := c.GetRawData()
		udidFile := filepath.Join(cfg.DataDir, "udids", "latest.txt")
		_ = os.WriteFile(udidFile, body, 0644)

		c.Redirect(http.StatusFound, "/udid-success")
	}
}
