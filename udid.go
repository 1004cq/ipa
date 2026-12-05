package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type UDIDRecord struct {
	UDID       string    `json:"udid"`
	Product    string    `json:"product,omitempty"`
	Version    string    `json:"version,omitempty"`
	DeviceName string    `json:"deviceName,omitempty"`
	Serial     string    `json:"serial,omitempty"`
	ReceivedAt time.Time `json:"receivedAt"`
}

var udidMu sync.Mutex

const udidSessionTTL = 10 * time.Minute

type udidSession struct {
	CreatedAt time.Time
	UpdatedAt time.Time
	Record    *UDIDRecord
}

var udidSessions = struct {
	sync.Mutex
	items map[string]*udidSession
}{items: make(map[string]*udidSession)}

func generateMobileConfig(callbackURL string) string {
	callbackURL = xmlEscape(callbackURL)
	profileID := uuid.New().String()
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>PayloadContent</key><dict>
  <key>URL</key><string>%s</string>
  <key>DeviceAttributes</key><array>
    <string>UDID</string><string>PRODUCT</string><string>VERSION</string>
    <string>DEVICE_NAME</string><string>SERIAL</string>
  </array>
</dict>
<key>PayloadOrganization</key><string>IPA Signer</string>
<key>PayloadDisplayName</key><string>获取设备 UDID</string>
<key>PayloadVersion</key><integer>1</integer>
<key>PayloadUUID</key><string>%s</string>
<key>PayloadIdentifier</key><string>com.ipa.udid.%s</string>
<key>PayloadDescription</key><string>用于收集设备 UDID，不会安装应用</string>
<key>PayloadType</key><string>Profile Service</string>
</dict></plist>
`, callbackURL, profileID, profileID)
}

func handleGetUDIDConfig(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionID := strings.TrimSpace(c.Query("session"))
		if sessionID == "" {
			sessionID = createUDIDSession()
		} else if _, err := uuid.Parse(sessionID); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的 UDID 登记会话"})
			return
		} else if !hasOpenUDIDSession(sessionID) {
			c.JSON(http.StatusNotFound, gin.H{"error": "登记会话不存在或已过期"})
			return
		}
		callback := strings.TrimRight(cfg.BaseURL, "/") + "/api/udid/callback?session=" + url.QueryEscape(sessionID)
		c.Header("Content-Type", "application/x-apple-aspen-config")
		c.Header("Content-Disposition", `attachment; filename="udid.mobileconfig"`)
		c.String(http.StatusOK, generateMobileConfig(callback))
	}
}

func handleCreateUDIDSession(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionID := createUDIDSession()
		c.JSON(http.StatusOK, gin.H{
			"sessionId": sessionID,
			"configUrl": strings.TrimRight(cfg.BaseURL, "/") + "/api/udid/config?session=" + url.QueryEscape(sessionID),
			"expiresIn": int(udidSessionTTL / time.Second),
		})
	}
}

func handleUDIDSessionStatus() gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionID := strings.TrimSpace(c.Param("id"))
		if _, err := uuid.Parse(sessionID); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的 UDID 登记会话"})
			return
		}
		udidSessions.Lock()
		session, ok := udidSessions.items[sessionID]
		if ok && time.Since(session.UpdatedAt) > udidSessionTTL {
			delete(udidSessions.items, sessionID)
			ok = false
		}
		var record *UDIDRecord
		if ok && session.Record != nil {
			copy := *session.Record
			record = &copy
		}
		udidSessions.Unlock()
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "登记会话不存在或已过期"})
			return
		}
		if record == nil {
			c.JSON(http.StatusOK, gin.H{"status": "waiting"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "completed", "record": record})
	}
}

func createUDIDSession() string {
	id := uuid.NewString()
	now := time.Now().UTC()
	udidSessions.Lock()
	for key, session := range udidSessions.items {
		if now.Sub(session.UpdatedAt) > udidSessionTTL {
			delete(udidSessions.items, key)
		}
	}
	udidSessions.items[id] = &udidSession{CreatedAt: now, UpdatedAt: now}
	udidSessions.Unlock()
	return id
}

func hasOpenUDIDSession(sessionID string) bool {
	now := time.Now().UTC()
	udidSessions.Lock()
	defer udidSessions.Unlock()
	session, ok := udidSessions.items[sessionID]
	if !ok || now.Sub(session.UpdatedAt) > udidSessionTTL || session.Record != nil {
		if ok && now.Sub(session.UpdatedAt) > udidSessionTTL {
			delete(udidSessions.items, sessionID)
		}
		return false
	}
	return true
}

func handleUDIDCallback(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionID := strings.TrimSpace(c.Query("session"))
		if sessionID != "" {
			if _, err := uuid.Parse(sessionID); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "无效的 UDID 登记会话"})
				return
			}
			if !hasOpenUDIDSession(sessionID) {
				c.JSON(http.StatusNotFound, gin.H{"error": "登记会话不存在或已过期"})
				return
			}
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		body, err := ioReadAll(c.Request.Body)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的设备回调"})
			return
		}
		dict, err := plistDict(body)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无法解析设备 plist"})
			return
		}
		record, err := recordFromPlist(dict)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if err := saveUDID(cfg, record); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "保存 UDID 失败"})
			return
		}
		if sessionID != "" {
			udidSessions.Lock()
			if session, ok := udidSessions.items[sessionID]; ok {
				session.Record = &record
				session.UpdatedAt = time.Now().UTC()
			}
			udidSessions.Unlock()
		}
		redirect := "/udid-success"
		if sessionID != "" {
			redirect += "?session=" + url.QueryEscape(sessionID)
		}
		c.Redirect(http.StatusFound, redirect)
	}
}

func ioReadAll(r io.Reader) ([]byte, error) { return io.ReadAll(r) }

func recordFromPlist(dict map[string]any) (UDIDRecord, error) {
	udid := strings.ToUpper(strings.TrimSpace(plistString(dict["UDID"])))
	decoded, err := hex.DecodeString(udid)
	if err != nil || len(decoded) < 16 || len(udid) > 64 {
		return UDIDRecord{}, errors.New("回调中缺少有效 UDID")
	}
	return UDIDRecord{UDID: udid, Product: plistString(dict["PRODUCT"]), Version: plistString(dict["VERSION"]), DeviceName: plistString(dict["DEVICE_NAME"]), Serial: plistString(dict["SERIAL"]), ReceivedAt: time.Now().UTC()}, nil
}

func saveUDID(cfg *Config, record UDIDRecord) error {
	udidMu.Lock()
	defer udidMu.Unlock()
	if err := os.MkdirAll(filepath.Join(cfg.DataDir, "udids"), 0750); err != nil {
		return err
	}
	records, err := loadUDIDsLocked(cfg)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	found := false
	for i := range records {
		if records[i].UDID == record.UDID {
			records[i] = record
			found = true
			break
		}
	}
	if !found {
		records = append(records, record)
	}
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(cfg.DataDir, "udids", "udids.json.tmp")
	if err := os.WriteFile(tmp, append(data, '\n'), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(cfg.DataDir, "udids", "udids.json"))
}

func loadUDIDsLocked(cfg *Config) ([]UDIDRecord, error) {
	data, err := os.ReadFile(filepath.Join(cfg.DataDir, "udids", "udids.json"))
	if err != nil {
		return nil, err
	}
	var records []UDIDRecord
	if len(data) == 0 {
		return records, nil
	}
	return records, json.Unmarshal(data, &records)
}

func handleListUDIDs(cfg *Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		udidMu.Lock()
		records, err := loadUDIDsLocked(cfg)
		udidMu.Unlock()
		if os.IsNotExist(err) {
			records = []UDIDRecord{}
			err = nil
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "读取 UDID 列表失败"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": records, "count": len(records)})
	}
}
