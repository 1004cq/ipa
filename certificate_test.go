package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestHandleCertificateUpload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	cfg := &Config{DataDir: dir, AuthToken: "secret"}
	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	p12Part, err := writer.CreateFormFile("p12", "developer.p12")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = p12Part.Write([]byte("p12-content"))
	provPart, err := writer.CreateFormFile("mobileprovision", "profile.mobileprovision")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = provPart.Write([]byte("provision-content"))
	_ = writer.WriteField("password", "p12-secret")
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	r.POST("/api/certificate", handleCertificateUpload(cfg))
	request := httptest.NewRequest("POST", "/api/certificate", body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	r.ServeHTTP(response, request)
	if response.Code != 200 {
		t.Fatalf("unexpected status: %d body=%s", response.Code, response.Body.String())
	}
	var result map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result["success"] != true {
		t.Fatalf("unexpected response: %v", result)
	}
	if cfg.P12Password != "p12-secret" || cfg.P12Path != filepath.Join(dir, "certs", "current.p12") {
		t.Fatalf("certificate config was not updated: path=%q password=%q", cfg.P12Path, cfg.P12Password)
	}
	p12, err := os.ReadFile(cfg.P12Path)
	if err != nil || string(p12) != "p12-content" {
		t.Fatalf("p12 was not saved: err=%v content=%q", err, p12)
	}
	prov, err := os.ReadFile(cfg.ProvPath)
	if err != nil || string(prov) != "provision-content" {
		t.Fatalf("provision was not saved: err=%v content=%q", err, prov)
	}
	info := httptest.NewRecorder()
	r.GET("/api/certificate", handleCertificateInfo(cfg))
	r.ServeHTTP(info, httptest.NewRequest("GET", "/api/certificate", nil))
	if info.Code != 200 || bytes.Contains(info.Body.Bytes(), []byte("p12-secret")) {
		t.Fatalf("certificate info leaked password or failed: %d %s", info.Code, info.Body.String())
	}
}

func TestHandleCertificateUploadRequiresToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &Config{DataDir: t.TempDir()}
	r := gin.New()
	r.POST("/api/certificate", handleCertificateUpload(cfg))
	response := httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest("POST", "/api/certificate", nil))
	if response.Code != 503 {
		t.Fatalf("expected 503 without AUTH_TOKEN, got %d", response.Code)
	}
}
