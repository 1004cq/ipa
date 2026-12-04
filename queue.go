package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type JobStatus string

const (
	StatusPending JobStatus = "pending"
	StatusRunning JobStatus = "running"
	StatusSuccess JobStatus = "success"
	StatusFailed  JobStatus = "failed"
)

type Job struct {
	ID          string    `json:"id"`
	Status      JobStatus `json:"status"`
	Filename    string    `json:"filename,omitempty"`
	App         AppInfo   `json:"app,omitempty"`
	InstallURL  string    `json:"installUrl,omitempty"`
	Error       string    `json:"error,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	StartedAt   time.Time `json:"startedAt,omitempty"`
	FinishedAt  time.Time `json:"finishedAt,omitempty"`
	InputPath   string    `json:"-"`
	SignedPath  string    `json:"-"`
	PlistPath   string    `json:"-"`
	LogPath     string    `json:"-"`
	P12Path     string    `json:"-"`
	ProvPath    string    `json:"-"`
	P12Password string    `json:"-"`
}

type JobQueue struct {
	jobs  map[string]*Job
	queue chan *Job
	mu    sync.RWMutex
	cfg   *Config
}

func NewJobQueue(cfg *Config, workers int) *JobQueue {
	if workers < 1 {
		workers = 1
	}
	jq := &JobQueue{jobs: make(map[string]*Job), queue: make(chan *Job, cfg.QueueSize), cfg: cfg}
	for i := 0; i < workers; i++ {
		go jq.worker()
	}
	go jq.cleanupLoop()
	return jq
}

func (jq *JobQueue) cleanupLoop() {
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		jq.cleanup()
	}
}

func (jq *JobQueue) cleanup() {
	cutoff := time.Now().Add(-jq.cfg.Retention)
	jq.mu.Lock()
	defer jq.mu.Unlock()
	for id, job := range jq.jobs {
		if (job.Status == StatusSuccess || job.Status == StatusFailed) && !job.FinishedAt.IsZero() && job.FinishedAt.Before(cutoff) {
			os.Remove(job.SignedPath)
			os.Remove(job.PlistPath)
			os.Remove(job.LogPath)
			delete(jq.jobs, id)
		}
	}
	// Also clean orphan files older than retention
	cleanDir(filepath.Join(jq.cfg.DataDir, "uploads"), cutoff)
	cleanDir(filepath.Join(jq.cfg.DataDir, "signed"), cutoff)
	cleanDir(filepath.Join(jq.cfg.DataDir, "plists"), cutoff)
	cleanDir(filepath.Join(jq.cfg.DataDir, "logs"), cutoff)
}

func cleanDir(dir string, cutoff time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		os.Remove(filepath.Join(dir, e.Name()))
	}
}

func (jq *JobQueue) Submit(inputPath, filename string, app AppInfo) (*Job, error) {
	id := uuid.New().String()
	jq.cfg.CertMu.RLock()
	p12Path, provPath, p12Password := jq.cfg.P12Path, jq.cfg.ProvPath, jq.cfg.P12Password
	jq.cfg.CertMu.RUnlock()
	job := &Job{ID: id, Status: StatusPending, Filename: filename, App: app, CreatedAt: time.Now().UTC(), InputPath: inputPath, SignedPath: filepath.Join(jq.cfg.DataDir, "signed", id+".ipa"), PlistPath: filepath.Join(jq.cfg.DataDir, "plists", id+".plist"), LogPath: filepath.Join(jq.cfg.DataDir, "logs", id+".log"), P12Path: p12Path, ProvPath: provPath, P12Password: p12Password}
	jq.mu.Lock()
	jq.pruneLocked()
	if len(jq.jobs) >= jq.cfg.MaxJobs {
		jq.mu.Unlock()
		return nil, errors.New("任务记录已达到上限，请稍后重试")
	}
	jq.jobs[id] = job
	select {
	case jq.queue <- job:
		result := snapshotJob(job)
		jq.mu.Unlock()
		return result, nil
	default:
		delete(jq.jobs, id)
		jq.mu.Unlock()
		return nil, errors.New("任务队列已满，请稍后重试")
	}
}

func (jq *JobQueue) pruneLocked() {
	if len(jq.jobs) == 0 {
		return
	}
	cutoff := time.Now().Add(-jq.cfg.Retention * 2)
	for id, job := range jq.jobs {
		if (job.Status == StatusSuccess || job.Status == StatusFailed) && !job.FinishedAt.IsZero() && job.FinishedAt.Before(cutoff) {
			delete(jq.jobs, id)
		}
	}
}

func (jq *JobQueue) Get(id string) (*Job, bool) {
	jq.mu.RLock()
	job, ok := jq.jobs[id]
	if ok {
		job = snapshotJob(job)
	}
	jq.mu.RUnlock()
	return job, ok
}
func (jq *JobQueue) List() []*Job {
	jq.mu.RLock()
	result := make([]*Job, 0, len(jq.jobs))
	for _, job := range jq.jobs {
		result = append(result, snapshotJob(job))
	}
	jq.mu.RUnlock()
	sortJobs(result)
	return result
}
func snapshotJob(job *Job) *Job { copy := *job; return &copy }
func sortJobs(jobs []*Job) {
	for i := 1; i < len(jobs); i++ {
		for j := i; j > 0 && jobs[j].CreatedAt.After(jobs[j-1].CreatedAt); j-- {
			jobs[j], jobs[j-1] = jobs[j-1], jobs[j]
		}
	}
}
func (jq *JobQueue) worker() {
	for job := range jq.queue {
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					jq.fail(job, fmt.Errorf("任务处理异常：%v", recovered))
				}
			}()
			jq.process(job)
		}()
	}
}

func (jq *JobQueue) process(job *Job) {
	jq.update(job, func(j *Job) { j.Status = StatusRunning; j.StartedAt = time.Now().UTC() })
	defer os.Remove(job.InputPath)
	if err := os.MkdirAll(filepath.Dir(job.LogPath), 0750); err != nil {
		jq.fail(job, err)
		return
	}
	logFile, err := os.OpenFile(job.LogPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		jq.fail(job, err)
		return
	}
	defer logFile.Close()
	ctx, cancel := context.WithTimeout(context.Background(), jq.cfg.JobTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "zsign", "-k", job.P12Path, "-p", job.P12Password, "-m", job.ProvPath, "-o", job.SignedPath, "-f", job.InputPath)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	err = cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		jq.fail(job, fmt.Errorf("签名超时（超过 %s），请检查证书或网络后重试。详情见日志", jq.cfg.JobTimeout))
		os.Remove(job.SignedPath)
		return
	}
	if err != nil {
		jq.fail(job, fmt.Errorf("签名失败：%v。请检查证书密码、描述文件是否匹配。详情见日志", err))
		_ = os.Remove(job.SignedPath)
		return
	}
	if info, statErr := os.Stat(job.SignedPath); statErr != nil || info.Size() == 0 {
		jq.fail(job, errors.New("签名工具未生成有效 IPA，请检查证书配置。详情见日志"))
		_ = os.Remove(job.SignedPath)
		return
	}
	if err := os.WriteFile(job.PlistPath, []byte(generateManifest(job.App, fmt.Sprintf("%s/signed/%s.ipa", strings.TrimRight(jq.cfg.BaseURL, "/"), job.ID))), 0644); err != nil {
		jq.fail(job, fmt.Errorf("生成安装清单失败：%w", err))
		_ = os.Remove(job.SignedPath)
		_ = os.Remove(job.PlistPath)
		return
	}
	jq.update(job, func(j *Job) {
		j.InstallURL = fmt.Sprintf("itms-services://?action=download-manifest&url=%s/plists/%s.plist", strings.TrimRight(jq.cfg.BaseURL, "/"), job.ID)
		j.Status = StatusSuccess
		j.FinishedAt = time.Now().UTC()
	})
}

func (jq *JobQueue) fail(job *Job, err error) {
	jq.update(job, func(j *Job) { j.Status = StatusFailed; j.Error = err.Error(); j.FinishedAt = time.Now().UTC() })
}
func (jq *JobQueue) update(job *Job, fn func(*Job)) { jq.mu.Lock(); fn(job); jq.mu.Unlock() }
