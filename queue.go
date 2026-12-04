package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
)

type JobStatus string

const (
	StatusPending  JobStatus = "pending"
	StatusRunning  JobStatus = "running"
	StatusSuccess  JobStatus = "success"
	StatusFailed   JobStatus = "failed"
)

type Job struct {
	ID         string    `json:"id"`
	Status     JobStatus `json:"status"`
	InstallURL string    `json:"installUrl,omitempty"`
	Error      string    `json:"error,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	InputPath  string    `json:"-"`
	SignedPath string    `json:"-"`
	PlistPath  string    `json:"-"`
}

type JobQueue struct {
	jobs    map[string]*Job
	queue   chan *Job
	mu      sync.RWMutex
	workers int
	cfg     *Config
}

func NewJobQueue(cfg *Config, workers int) *JobQueue {
	jq := &JobQueue{
		jobs:    make(map[string]*Job),
		queue:   make(chan *Job, 100),
		workers: workers,
		cfg:     cfg,
	}
	for i := 0; i < workers; i++ {
		go jq.worker()
	}
	return jq
}

func (jq *JobQueue) Submit(inputPath string) *Job {
	id := uuid.New().String()
	job := &Job{
		ID:        id,
		Status:    StatusPending,
		CreatedAt: time.Now(),
		InputPath: inputPath,
		SignedPath: filepath.Join(jq.cfg.DataDir, "signed", id+".ipa"),
		PlistPath:  filepath.Join(jq.cfg.DataDir, "plists", id+".plist"),
	}

	jq.mu.Lock()
	jq.jobs[id] = job
	jq.mu.Unlock()

	jq.queue <- job
	return job
}

func (jq *JobQueue) Get(id string) (*Job, bool) {
	jq.mu.RLock()
	defer jq.mu.RUnlock()
	job, ok := jq.jobs[id]
	return job, ok
}

func (jq *JobQueue) worker() {
	for job := range jq.queue {
		jq.process(job)
	}
}

func (jq *JobQueue) process(job *Job) {
	jq.updateStatus(job, StatusRunning, "")

	cmd := exec.Command("zsign",
		"-k", jq.cfg.P12Path,
		"-p", jq.cfg.P12Password,
		"-m", jq.cfg.ProvPath,
		"-o", job.SignedPath,
		"-f", job.InputPath,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		jq.updateStatus(job, StatusFailed, fmt.Sprintf("zsign failed: %s", string(output)))
		os.Remove(job.InputPath)
		return
	}

	// 生成 manifest
	ipaURL := fmt.Sprintf("%s/signed/%s.ipa", jq.cfg.BaseURL, job.ID)
	manifest := generateManifest(job.ID, "com.example.app", "1.0", "Signed App", ipaURL)
	if err := os.WriteFile(job.PlistPath, []byte(manifest), 0644); err != nil {
		jq.updateStatus(job, StatusFailed, "failed to write plist")
		return
	}

	installURL := fmt.Sprintf("itms-services://?action=download-manifest&url=%s/plists/%s.plist", jq.cfg.BaseURL, job.ID)
	job.InstallURL = installURL
	jq.updateStatus(job, StatusSuccess, "")

	os.Remove(job.InputPath) // 清理上传文件
}

func (jq *JobQueue) updateStatus(job *Job, status JobStatus, errMsg string) {
	jq.mu.Lock()
	defer jq.mu.Unlock()
	job.Status = status
	if errMsg != "" {
		job.Error = errMsg
	}
}
