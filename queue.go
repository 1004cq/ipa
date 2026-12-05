package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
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
	jobs      map[string]*Job
	queue     chan *Job
	mu        sync.RWMutex
	cfg       *Config
	statePath string
}

func NewJobQueue(cfg *Config, workers int) *JobQueue {
	if workers < 1 {
		workers = 1
	}
	jq := &JobQueue{jobs: make(map[string]*Job), queue: make(chan *Job, cfg.QueueSize), cfg: cfg, statePath: filepath.Join(cfg.DataDir, "jobs.json")}
	jq.load()
	for i := 0; i < workers; i++ {
		go jq.worker()
	}
	return jq
}

func (jq *JobQueue) load() {
	data, err := os.ReadFile(jq.statePath)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("读取任务持久化文件失败: %v", err)
		}
		return
	}
	var saved []*Job
	if err := json.Unmarshal(data, &saved); err != nil {
		log.Printf("解析任务持久化文件失败: %v", err)
		return
	}
	now := time.Now().UTC()
	for _, job := range saved {
		if job == nil || job.ID == "" {
			continue
		}
		jq.hydrate(job)
		if job.Status == StatusPending || job.Status == StatusRunning {
			job.Status = StatusFailed
			job.Error = "服务重启，未完成的任务已标记为失败"
			job.FinishedAt = now
		}
		jq.jobs[job.ID] = job
	}
	jq.mu.Lock()
	_ = jq.persistLocked()
	jq.mu.Unlock()
}

func (jq *JobQueue) hydrate(job *Job) {
	job.InputPath = filepath.Join(jq.cfg.DataDir, "uploads", job.ID+".ipa")
	job.SignedPath = filepath.Join(jq.cfg.DataDir, "signed", job.ID+".ipa")
	job.PlistPath = filepath.Join(jq.cfg.DataDir, "plists", job.ID+".plist")
	job.LogPath = filepath.Join(jq.cfg.DataDir, "logs", job.ID+".log")
}

func (jq *JobQueue) Submit(inputPath, filename string, app AppInfo) (*Job, error) {
	id := uuid.New().String()
	jq.cfg.CertMu.RLock()
	p12Path, provPath, p12Password := jq.cfg.P12Path, jq.cfg.ProvPath, jq.cfg.P12Password
	jq.cfg.CertMu.RUnlock()
	job := &Job{ID: id, Status: StatusPending, Filename: filename, App: app, CreatedAt: time.Now().UTC(), InputPath: inputPath, SignedPath: filepath.Join(jq.cfg.DataDir, "signed", id+".ipa"), PlistPath: filepath.Join(jq.cfg.DataDir, "plists", id+".plist"), LogPath: filepath.Join(jq.cfg.DataDir, "logs", id+".log"), P12Path: p12Path, ProvPath: provPath, P12Password: p12Password}
	jq.mu.Lock()
	defer jq.mu.Unlock()
	jq.pruneLocked()
	if len(jq.jobs) >= jq.cfg.MaxJobs {
		return nil, errors.New("任务记录已达到上限，请稍后重试")
	}
	jq.jobs[id] = job
	if err := jq.persistLocked(); err != nil {
		delete(jq.jobs, id)
		return nil, fmt.Errorf("保存任务记录失败：%w", err)
	}
	select {
	case jq.queue <- job:
		return snapshotJob(job), nil
	default:
		delete(jq.jobs, id)
		if err := jq.persistLocked(); err != nil {
			log.Printf("回滚队列提交记录失败: %v", err)
		}
		return nil, errors.New("任务队列已满")
	}
}

func (jq *JobQueue) pruneLocked() {
	if len(jq.jobs) == 0 {
		return
	}
	cutoff := time.Now().Add(-jq.cfg.Retention * 2)
	changed := false
	for id, job := range jq.jobs {
		if isTerminal(job) && !job.FinishedAt.IsZero() && job.FinishedAt.Before(cutoff) {
			delete(jq.jobs, id)
			changed = true
		}
	}
	if changed {
		_ = jq.persistLocked()
	}
}

func isTerminal(job *Job) bool { return job.Status == StatusSuccess || job.Status == StatusFailed }

func (jq *JobQueue) CleanupExpired() int {
	cutoff := time.Now().UTC().Add(-jq.cfg.Retention)
	var removed []*Job
	jq.mu.Lock()
	for id, job := range jq.jobs {
		if isTerminal(job) && !job.FinishedAt.IsZero() && job.FinishedAt.Before(cutoff) {
			removed = append(removed, job)
			delete(jq.jobs, id)
		}
	}
	_ = jq.persistLocked()
	jq.mu.Unlock()
	for _, job := range removed {
		for _, name := range []string{
			job.InputPath,
			job.SignedPath,
			job.PlistPath,
			job.LogPath,
			filepath.Join(jq.cfg.DataDir, "icons", job.ID+".png"),
			filepath.Join(jq.cfg.DataDir, "icons", job.ID+".jpg"),
			filepath.Join(jq.cfg.DataDir, "icons", job.ID+".jpeg"),
		} {
			if name != "" {
				_ = os.Remove(name)
			}
		}
	}
	return len(removed)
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

func (jq *JobQueue) persistLocked() error {
	items := make([]*Job, 0, len(jq.jobs))
	for _, job := range jq.jobs {
		items = append(items, snapshotJob(job))
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(jq.statePath), 0750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(jq.statePath), ".jobs-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, jq.statePath)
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
		jq.fail(job, fmt.Errorf("签名超时（超过 %s），详情见日志", jq.cfg.JobTimeout))
		_ = os.Remove(job.SignedPath)
		return
	}
	if err != nil {
		jq.fail(job, fmt.Errorf("zsign 执行失败：%v，详情见日志", err))
		_ = os.Remove(job.SignedPath)
		return
	}
	if info, statErr := os.Stat(job.SignedPath); statErr != nil || info.Size() == 0 {
		jq.fail(job, errors.New("zsign 未生成有效的 IPA 文件，详情见日志"))
		_ = os.Remove(job.SignedPath)
		return
	}
	if err := os.WriteFile(job.PlistPath, []byte(generateManifest(job.App, fmt.Sprintf("%s/signed/%s.ipa", strings.TrimRight(jq.cfg.BaseURL, "/"), job.ID))), 0644); err != nil {
		jq.fail(job, fmt.Errorf("写入 manifest 失败：%w", err))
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

func (jq *JobQueue) update(job *Job, fn func(*Job)) {
	jq.mu.Lock()
	fn(job)
	if err := jq.persistLocked(); err != nil {
		log.Printf("保存任务记录失败: %v", err)
	}
	jq.mu.Unlock()
}
