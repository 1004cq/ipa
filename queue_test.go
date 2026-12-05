package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testQueueConfig(dir string) *Config {
	return &Config{DataDir: dir, BaseURL: "https://example.com", Retention: 24 * time.Hour, QueueSize: 2, Workers: 1, MaxJobs: 10, JobTimeout: time.Second}
}

func TestJobQueueRestoresJobsAfterRestart(t *testing.T) {
	dir := t.TempDir()
	created := time.Now().UTC().Add(-time.Minute)
	saved := []*Job{{ID: "success-job", Status: StatusSuccess, Filename: "demo.ipa", App: AppInfo{BundleID: "com.example.demo", Version: "1.0", Name: "Demo", IconURL: "/icons/success-job.png"}, CreatedAt: created, FinishedAt: created, InstallURL: "itms-services://example"}, {ID: "running-job", Status: StatusRunning, CreatedAt: created}}
	data, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "jobs.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	queue := NewJobQueue(testQueueConfig(dir), 0)
	defer func() { close(queue.queue) }()
	job, ok := queue.Get("success-job")
	if !ok || job.Status != StatusSuccess || job.App.IconURL == "" {
		t.Fatalf("success job was not restored: %+v", job)
	}
	job, ok = queue.Get("running-job")
	if !ok || job.Status != StatusFailed || job.Error == "" {
		t.Fatalf("incomplete job was not marked failed: %+v", job)
	}
}

func TestJobQueueCleanupExpiredRemovesFiles(t *testing.T) {
	dir := t.TempDir()
	cfg := testQueueConfig(dir)
	cfg.Retention = time.Hour
	queue := &JobQueue{jobs: map[string]*Job{}, queue: make(chan *Job), cfg: cfg, statePath: filepath.Join(dir, "jobs.json")}
	job := &Job{ID: "old-job", Status: StatusSuccess, CreatedAt: time.Now().Add(-2 * time.Hour), FinishedAt: time.Now().Add(-2 * time.Hour), SignedPath: filepath.Join(dir, "signed.ipa"), PlistPath: filepath.Join(dir, "job.plist"), LogPath: filepath.Join(dir, "job.log")}
	queue.jobs[job.ID] = job
	iconPath := filepath.Join(dir, "icons", job.ID+".png")
	if err := os.MkdirAll(filepath.Dir(iconPath), 0750); err != nil {
		t.Fatal(err)
	}
	files := []string{job.SignedPath, job.PlistPath, job.LogPath, iconPath}
	for _, file := range files {
		if err := os.WriteFile(file, []byte("data"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if removed := queue.CleanupExpired(); removed != 1 {
		t.Fatalf("expected one removed job, got %d", removed)
	}
	if _, ok := queue.Get(job.ID); ok {
		t.Fatal("expired job still exists")
	}
	for _, file := range files {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatalf("expired file still exists: %s", file)
		}
	}
}

func TestJobQueueSubmitRollsBackWhenQueueIsFull(t *testing.T) {
	dir := t.TempDir()
	cfg := testQueueConfig(dir)
	cfg.QueueSize = 0
	queue := &JobQueue{jobs: map[string]*Job{}, queue: make(chan *Job), cfg: cfg, statePath: filepath.Join(dir, "jobs.json")}

	if _, err := queue.Submit(filepath.Join(dir, "input.ipa"), "input.ipa", AppInfo{BundleID: "com.example.demo", Version: "1.0", Name: "Demo"}); err == nil {
		t.Fatal("expected queue-full submission to fail")
	}
	if jobs := queue.List(); len(jobs) != 0 {
		t.Fatalf("expected in-memory rollback, got %d jobs", len(jobs))
	}
	data, err := os.ReadFile(queue.statePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "[]" {
		t.Fatalf("expected persisted rollback, got %s", data)
	}
}
