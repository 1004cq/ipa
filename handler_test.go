package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestHandleJobLog(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	logPath := filepath.Join(dir, "job.log")
	content := "zsign: signing failed\ninvalid provisioning profile\n"
	if err := os.WriteFile(logPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	jobQueue = &JobQueue{jobs: map[string]*Job{id: {ID: id, Status: StatusFailed, LogPath: logPath}}, cfg: &Config{}}
	r := gin.New()
	r.GET("/api/job/:id/log", handleJobLog(&Config{}))
	request := httptest.NewRequest("GET", "/api/job/"+id+"/log", nil)
	response := httptest.NewRecorder()
	r.ServeHTTP(response, request)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "invalid provisioning profile") {
		t.Fatalf("unexpected response: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestHandleJobCleanup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	jobQueue = &JobQueue{
		jobs:      map[string]*Job{},
		queue:     make(chan *Job),
		cfg:       &Config{DataDir: dir, Retention: time.Hour},
		statePath: filepath.Join(dir, "jobs.json"),
	}
	jobQueue.jobs["expired"] = &Job{ID: "expired", Status: StatusFailed, FinishedAt: time.Now().Add(-2 * time.Hour)}
	r := gin.New()
	r.POST("/api/jobs/cleanup", handleJobCleanup(jobQueue.cfg))
	response := httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest("POST", "/api/jobs/cleanup", nil))
	if response.Code != 200 {
		t.Fatalf("unexpected response status: %d", response.Code)
	}
	var body struct {
		Removed int `json:"removed"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Removed != 1 {
		t.Fatalf("expected one removed job, got %d", body.Removed)
	}
}

func TestUDIDEnrollmentSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &Config{BaseURL: "https://example.com", DataDir: t.TempDir()}
	r := gin.New()
	r.GET("/api/udid/session", handleCreateUDIDSession(cfg))
	r.GET("/api/udid/session/:id", handleUDIDSessionStatus())
	r.GET("/api/udid/config", handleGetUDIDConfig(cfg))
	r.POST("/api/udid/callback", handleUDIDCallback(cfg))

	response := httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest("GET", "/api/udid/session", nil))
	if response.Code != 200 {
		t.Fatalf("create session status: %d", response.Code)
	}
	var session struct {
		SessionID string `json:"sessionId"`
		ConfigURL string `json:"configUrl"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if session.SessionID == "" || !strings.Contains(session.ConfigURL, session.SessionID) {
		t.Fatalf("unexpected session: %+v", session)
	}

	response = httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest("GET", "/api/udid/session/"+session.SessionID, nil))
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"waiting"`) {
		t.Fatalf("unexpected waiting status: %d %s", response.Code, response.Body.String())
	}

	plist := `<?xml version="1.0"?><plist version="1.0"><dict><key>UDID</key><string>0000000000000000000000000000000000000001</string><key>PRODUCT</key><string>iPhone</string></dict></plist>`
	request := httptest.NewRequest("POST", "/api/udid/callback?session="+session.SessionID, strings.NewReader(plist))
	response = httptest.NewRecorder()
	r.ServeHTTP(response, request)
	if response.Code != 302 {
		t.Fatalf("callback status: %d", response.Code)
	}
	if location := response.Header().Get("Location"); !strings.Contains(location, "/udid-success?session="+session.SessionID) {
		t.Fatalf("callback redirect lost session: %q", location)
	}

	response = httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest("GET", "/api/udid/session/"+session.SessionID, nil))
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"completed"`) {
		t.Fatalf("unexpected completed status: %d %s", response.Code, response.Body.String())
	}
}

func TestUDIDRejectsUnknownSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &Config{BaseURL: "https://example.com", DataDir: t.TempDir()}
	r := gin.New()
	r.GET("/api/udid/config", handleGetUDIDConfig(cfg))
	r.POST("/api/udid/callback", handleUDIDCallback(cfg))
	unknown := uuid.NewString()

	response := httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest("GET", "/api/udid/config?session="+unknown, nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("expected unknown config session to be rejected, got %d", response.Code)
	}

	plist := `<?xml version="1.0"?><plist version="1.0"><dict><key>UDID</key><string>0000000000000000000000000000000000000001</string></dict></plist>`
	request := httptest.NewRequest("POST", "/api/udid/callback?session="+unknown, strings.NewReader(plist))
	response = httptest.NewRecorder()
	r.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("expected unknown callback session to be rejected, got %d", response.Code)
	}
}
