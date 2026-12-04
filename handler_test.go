package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
