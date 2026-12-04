package main

import (
	"encoding/json"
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
