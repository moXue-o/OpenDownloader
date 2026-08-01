package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	nethttp "net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"go.uber.org/zap"
	"opendownloader/internal/database"
	"opendownloader/internal/http"
	"opendownloader/internal/logger"
	"opendownloader/pkg/types"
	"opendownloader/pkg/utils"
)

var (
	ErrTaskNotFound   = errors.New("task not found")
	ErrTaskRunning    = errors.New("task already running")
	ErrTaskNotRunning = errors.New("task not running")
)

const maxTaskListSize = 20

func toIntSlice(ids []uint) []int {
	result := make([]int, len(ids))
	for i, id := range ids {
		result[i] = int(id)
	}
	return result
}

type ProgressEvent struct {
	TaskID     uint
	Downloaded int64
	Total      int64
	Progress   int
	Speed      int64
}

type StatusEvent struct {
	TaskID   uint
	Status   types.TaskStatus
	FileName string
	Task     *types.Task
}

type Scheduler struct {
	cfg             Config
	db              *database.DB
	workers         *Pool
	limiter         *Limiter
	tasks           map[uint]*types.Task
	taskCancels     map[uint]context.CancelFunc
	taskQueue       chan *types.Task
	canceledIDs     map[uint]bool
	progressEvents  chan ProgressEvent
	statusEvents    chan StatusEvent
	submitEvents    chan uint
	statusCallbacks []func(StatusEvent)
	speedCache      map[uint]int64
	logger          *logger.Logger
	mu              sync.RWMutex
	wg              sync.WaitGroup
	running         bool
	ctx             context.Context
	cancel          context.CancelFunc
}

type Config struct {
	MaxConcurrent int
	MaxWorkers    int
	BufferSize    int
	DownloadDir   string
}

var DefaultConfig = Config{
	MaxConcurrent: 3,
	MaxWorkers:    16,
	BufferSize:    100,
	DownloadDir:   "./downloads",
}

func NewScheduler(cfg Config, db *database.DB, log *logger.Logger) (*Scheduler, error) {
	if cfg.MaxConcurrent <= 0 {
		cfg.MaxConcurrent = DefaultConfig.MaxConcurrent
	}
	if cfg.MaxWorkers <= 0 {
		cfg.MaxWorkers = DefaultConfig.MaxWorkers
	}
	if cfg.BufferSize <= 0 {
		cfg.BufferSize = DefaultConfig.BufferSize
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &Scheduler{
		cfg:            cfg,
		db:             db,
		workers:        NewPool(cfg.MaxWorkers),
		limiter:        NewLimiter(),
		tasks:          make(map[uint]*types.Task),
		taskCancels:    make(map[uint]context.CancelFunc),
		taskQueue:      make(chan *types.Task, cfg.BufferSize),
		canceledIDs:    make(map[uint]bool),
		progressEvents: make(chan ProgressEvent, 1024),
		statusEvents:   make(chan StatusEvent, 128),
		submitEvents:   make(chan uint, 128),
		speedCache:     make(map[uint]int64),
		logger:         log,
		running:        false,
		ctx:            ctx,
		cancel:         cancel,
	}, nil
}

func (s *Scheduler) Start() error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}
	s.running = true
	s.mu.Unlock()

	s.logger.Info("scheduler started",
		zap.Int("max_concurrent", s.cfg.MaxConcurrent),
		zap.Int("max_workers", s.cfg.MaxWorkers),
	)

	go s.runLoop()
	go s.recoverTasks()
	go s.progressPersistLoop()
	s.workers.Start(s.ctx)

	return nil
}

func (s *Scheduler) Stop() error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	s.running = false
	s.mu.Unlock()

	s.cancel()

	s.workers.StopAll()

	s.wg.Wait()

	s.logger.Info("scheduler stopped")

	return nil
}

func (s *Scheduler) progressPersistLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.mu.RLock()
			for _, task := range s.tasks {
				if task.Status == types.StatusDownloading {
					s.db.UpdateTaskProgress(task.ID, task.Downloaded, task.Size, task.Progress)
				}
			}
			s.mu.RUnlock()
		}
	}
}

func (s *Scheduler) runLoop() {
	s.logger.Info("runLoop started")
	for {
		select {
		case <-s.ctx.Done():
			s.logger.Info("runLoop exiting")
			return
		case task := <-s.taskQueue:
			s.logger.Info("runLoop received task", zap.Uint("id", task.ID), zap.String("url", task.URL))
			go s.processTask(task)
		}
	}
}

func (s *Scheduler) recoverTasks() {
	tasks, err := s.db.GetPendingTasks()
	if err != nil {
		s.logger.Error("recover tasks failed", zap.Error(err))
		return
	}

	for _, task := range tasks {
		s.logger.Info("recovering task",
			zap.Uint("id", task.ID),
			zap.String("url", task.URL),
		)

		if err := s.Submit(task); err != nil {
			s.logger.Error("recover task failed",
				zap.Uint("id", task.ID),
				zap.Error(err),
			)
		}
	}
}

func (s *Scheduler) Submit(task *types.Task) error {
	s.mu.RLock()
	if !s.running {
		s.mu.RUnlock()
		return errors.New("scheduler not running")
	}
	s.mu.RUnlock()

	s.logger.Info("Submit called", zap.String("url", task.URL))

	if err := s.db.SaveTask(task); err != nil {
		return fmt.Errorf("save task: %w", err)
	}

	s.logger.Info("task saved to db", zap.Uint("id", task.ID))

	// 保留最新的20条任务，删除更早的记录
	if deletedIDs, err := s.db.TrimTasks(maxTaskListSize); err != nil {
		s.logger.Warn("trim tasks failed", zap.Error(err))
	} else if len(deletedIDs) > 0 {
		s.logger.Info("trimmed old tasks", zap.Ints("deleted_ids", toIntSlice(deletedIDs)))
	}

	select {
	case s.taskQueue <- task:
		s.logger.Info("task submitted to queue", zap.Uint("id", task.ID), zap.Int("queue_len", len(s.taskQueue)))
		select {
		case s.submitEvents <- task.ID:
		default:
		}
		return nil
	default:
		return errors.New("task queue full")
	}
}

func (s *Scheduler) processTask(task *types.Task) {
	s.wg.Add(1)
	defer s.wg.Done()

	s.logger.Info("processTask called", zap.Uint("id", task.ID))

	s.mu.Lock()
	if s.canceledIDs[task.ID] {
		s.mu.Unlock()
		s.logger.Info("task was canceled before start, skipping",
			zap.Uint("id", task.ID),
		)
		task.Status = types.StatusCanceled
		s.db.UpdateTask(task)
		return
	}
	taskCtx, taskCancel := context.WithCancel(s.ctx)
	s.tasks[task.ID] = task
	s.taskCancels[task.ID] = taskCancel
	s.mu.Unlock()

	task.Status = types.StatusConnecting
	if err := s.db.UpdateTaskStatus(task.ID, types.StatusConnecting); err != nil {
		s.logger.Error("failed to update task status", zap.Uint("id", task.ID), zap.Error(err))
	}
	s.notifyStatus(task.ID, types.StatusConnecting)

	s.logger.Info("task connecting",
		zap.Uint("id", task.ID),
		zap.String("url", task.URL),
	)

	// 连接探测：快速校验服务器是否可达，连不上直接标记为无法连接
	if err := probeConnection(s.ctx, task.URL); err != nil {
		s.logger.Warn("connection probe failed",
			zap.Uint("id", task.ID),
			zap.String("url", task.URL),
			zap.Error(err),
		)
		task.Status = types.StatusConnectionError
		task.Error = err.Error()
		s.db.UpdateTask(task)
		s.notifyStatus(task.ID, types.StatusConnectionError)

		s.mu.Lock()
		delete(s.tasks, task.ID)
		delete(s.taskCancels, task.ID)
		delete(s.canceledIDs, task.ID)
		delete(s.speedCache, task.ID)
		s.mu.Unlock()
		return
	}

	tempDir := filepath.Join(os.TempDir(), "opendownloader", fmt.Sprintf("task_%d", task.ID))
	os.MkdirAll(tempDir, 0755)

	resumeInfo := loadResumeInfo(tempDir)

	downloader := http.NewDownloader(http.DefaultConfig, tempDir)

	var lastDownloaded int64
	var lastSpeedTime = time.Now()
	var currentSpeed int64
	var dataStarted bool

	result, err := downloader.Download(taskCtx, &http.DownloadTask{
		URL:        task.URL,
		Filename:   filepath.Join(s.cfg.DownloadDir, task.Filename),
		Threads:    task.Threads,
		ResumeInfo: resumeInfo,
		OnProgress: func(downloaded, total int64) {
			s.mu.Lock()
			if !dataStarted && downloaded > 0 {
				dataStarted = true
				task.Status = types.StatusDownloading
				s.db.UpdateTaskStatus(task.ID, types.StatusDownloading)
				s.mu.Unlock()
				s.notifyStatus(task.ID, types.StatusDownloading)
				s.mu.Lock()
			}
			task.Downloaded = downloaded
			if total > 0 {
				task.Size = total
				task.Progress = int(downloaded * 100 / total)
				if task.Progress > 100 {
					task.Progress = 100
				}
			}
			s.mu.Unlock()
			progress := 0
			if total > 0 {
				progress = int(downloaded * 100 / total)
				if progress > 100 {
					progress = 100
				}
			}

			now := time.Now()
			elapsed := now.Sub(lastSpeedTime).Seconds()
			if elapsed >= 0.5 {
				delta := downloaded - lastDownloaded
				if delta > 0 && elapsed > 0 {
					currentSpeed = int64(float64(delta) / elapsed)
					s.mu.Lock()
					s.speedCache[task.ID] = currentSpeed
					s.mu.Unlock()
				}
				lastDownloaded = downloaded
				lastSpeedTime = now
			}

			select {
			case s.progressEvents <- ProgressEvent{
				TaskID:     task.ID,
				Downloaded: downloaded,
				Total:      total,
				Progress:   progress,
				Speed:      currentSpeed,
			}:
			default:
			}
		},
	})

	if err != nil {
		if taskCtx.Err() != nil {
			task.Status = types.StatusCanceled
			os.RemoveAll(tempDir)
		} else if s.ctx.Err() != nil {
			task.Status = types.StatusPaused
		} else {
			task.Status = types.StatusFailed
			task.Error = err.Error()
			os.RemoveAll(tempDir)
		}
	} else {
		task.Status = types.StatusCompleted
		task.Downloaded = result.Size
		if task.Size <= 0 {
			task.Size = result.Size
		}
		task.Progress = 100

		select {
		case s.progressEvents <- ProgressEvent{
			TaskID:     task.ID,
			Downloaded: task.Size,
			Total:      task.Size,
			Progress:   100,
			Speed:      0,
		}:
		default:
		}

		now := time.Now()
		task.CompletedAt = &now
		os.RemoveAll(tempDir)
	}

	s.db.UpdateTask(task)
	s.notifyStatus(task.ID, task.Status)

	s.mu.Lock()
	delete(s.tasks, task.ID)
	delete(s.taskCancels, task.ID)
	delete(s.canceledIDs, task.ID)
	delete(s.speedCache, task.ID)
	s.mu.Unlock()
}

func loadResumeInfo(tempDir string) *http.ResumeInfo {
	stateFile := filepath.Join(tempDir, "state.json")
	if !utils.FileExists(stateFile) {
		return nil
	}

	data, err := os.ReadFile(stateFile)
	if err != nil {
		return nil
	}

	var resumeInfo http.ResumeInfo
	if err := json.Unmarshal(data, &resumeInfo); err != nil {
		return nil
	}

	return &resumeInfo
}

func (s *Scheduler) Pause(taskID uint) error {
	s.mu.RLock()
	task, ok := s.tasks[taskID]
	s.mu.RUnlock()

	if !ok {
		return ErrTaskNotFound
	}

	if task.Status != types.StatusDownloading {
		return ErrTaskNotRunning
	}

	task.Status = types.StatusPaused
	s.db.UpdateTaskStatus(taskID, types.StatusPaused)

	s.logger.Info("task paused", zap.Uint("id", taskID))

	return nil
}

func (s *Scheduler) Resume(taskID uint) error {
	task, err := s.db.GetTask(taskID)
	if err != nil {
		return ErrTaskNotFound
	}

	if task.Status != types.StatusPaused {
		return ErrTaskNotRunning
	}

	return s.Submit(task)
}

func (s *Scheduler) Cancel(taskID uint) error {
	s.mu.Lock()
	_, ok := s.tasks[taskID]
	taskCancel, hasCancel := s.taskCancels[taskID]
	if !ok {
		s.canceledIDs[taskID] = true
	}
	s.mu.Unlock()

	if err := s.db.UpdateTaskStatus(taskID, types.StatusCanceled); err != nil {
		return fmt.Errorf("update task status: %w", err)
	}

	if hasCancel {
		taskCancel()
		s.mu.Lock()
		delete(s.taskCancels, taskID)
		s.mu.Unlock()
		s.logger.Info("task canceled and stopped", zap.Uint("id", taskID))
	} else {
		s.logger.Info("task canceled (pending)", zap.Uint("id", taskID))
	}

	return nil
}

func (s *Scheduler) GetStatus(taskID uint) (*types.Task, error) {
	s.mu.RLock()
	task, ok := s.tasks[taskID]
	if ok {
		if speed, exists := s.speedCache[taskID]; exists {
			task.Speed = speed
		}
		s.mu.RUnlock()
		return task, nil
	}
	s.mu.RUnlock()

	task, err := s.db.GetTask(taskID)
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	if speed, exists := s.speedCache[taskID]; exists {
		task.Speed = speed
	}
	s.mu.RUnlock()
	return task, nil
}

func (s *Scheduler) ListTasks() ([]*types.Task, error) {
	tasks, err := s.db.ListTasks()
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	for _, t := range tasks {
		if speed, exists := s.speedCache[t.ID]; exists {
			t.Speed = speed
		}
	}
	s.mu.RUnlock()

	sort.Slice(tasks, func(i, j int) bool {
		iActive := tasks[i].Status == types.StatusDownloading || tasks[i].Status == types.StatusConnecting || tasks[i].Status == types.StatusPending
		jActive := tasks[j].Status == types.StatusDownloading || tasks[j].Status == types.StatusConnecting || tasks[j].Status == types.StatusPending
		if iActive != jActive {
			return iActive
		}
		return tasks[i].ID > tasks[j].ID
	})

	return tasks, nil
}

func (s *Scheduler) ProgressEvents() <-chan ProgressEvent {
	return s.progressEvents
}

func (s *Scheduler) StatusEvents() <-chan StatusEvent {
	return s.statusEvents
}

func (s *Scheduler) SubmitEvents() <-chan uint {
	return s.submitEvents
}

func (s *Scheduler) OnStatusChange(cb func(StatusEvent)) {
	s.mu.Lock()
	s.statusCallbacks = append(s.statusCallbacks, cb)
	s.mu.Unlock()
}

func (s *Scheduler) notifyStatus(taskID uint, status types.TaskStatus) {
	s.mu.RLock()
	task := s.tasks[taskID]
	callbacks := make([]func(StatusEvent), len(s.statusCallbacks))
	copy(callbacks, s.statusCallbacks)
	s.mu.RUnlock()
	evt := StatusEvent{TaskID: taskID, Status: status}
	if task != nil {
		evt.FileName = task.Filename
		evt.Task = task
	}
	for _, cb := range callbacks {
		go cb(evt)
	}
	select {
	case s.statusEvents <- evt:
	default:
	}
}

// probeConnection 快速探测目标 URL 是否可达。
// 通过发送一个带 Range: bytes=0-0 的 GET 请求来校验服务器连通性，
// 只要能收到 HTTP 响应（任意状态码）即视为可连接；
// DNS 解析失败、TCP 连接失败、TLS 握手失败等网络错误视为无法连接。
func probeConnection(ctx context.Context, rawURL string) error {
	probeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	req, err := nethttp.NewRequestWithContext(probeCtx, nethttp.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("无效的 URL: %w", err)
	}
	req.Header.Set("Range", "bytes=0-0")
	req.Header.Set("User-Agent", "OpenDownloader/1.0")

	transport := &nethttp.Transport{
		DialContext: (&net.Dialer{
			Timeout: 8 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: 12 * time.Second,
	}
	client := &nethttp.Client{
		Transport: transport,
		// 不跟随重定向也无所谓，能收到响应即可
		CheckRedirect: func(req *nethttp.Request, via []*nethttp.Request) error {
			return nethttp.ErrUseLastResponse
		},
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("无法连接到服务器: %w", err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
	return nil
}