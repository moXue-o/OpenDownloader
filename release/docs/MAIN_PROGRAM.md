# OpenDownloader 主程序开发文档

## 目录

1. [概述](#1-概述)
2. [HTTP/HTTPS下载模块](#2-httphttps下载模块)
3. [任务调度系统](#3-任务调度系统)
4. [数据库层](#4-数据库层)
5. [配置系统](#5-配置系统)
6. [日志系统](#6-日志系统)

---

## 1. 概述

### 1.1 模块定位

主程序是 OpenDownloader 的核心部分，负责实现HTTP下载相关的核心功能：

```
┌─────────────────────────────────────────────┐
│              OpenDownloader 主程序           │
├─────────────────────────────────────────────┤
│  ┌─────────────┐                            │
│  │ HTTP/HTTPS  │                            │
│  │   下载器     │                            │
│  └─────────────┘                            │
│                                             │
│  ┌─────────────────────────────────────┐   │
│  │           任务调度系统               │   │
│  │  (Scheduler / Worker Pool / Limiter) │   │
│  └─────────────────────────────────────┘   │
│                                             │
│  ┌─────────────┐  ┌─────────────────────┐  │
│  │   数据库     │  │       配置系统       │  │
│  │  (SQLite)   │  │       (Viper)        │  │
│  └─────────────┘  └─────────────────────┘  │
│                                             │
│  ┌─────────────────────────────────────┐   │
│  │            日志系统 (zap)            │   │
│  └─────────────────────────────────────┘   │
└─────────────────────────────────────────────┘
```

### 1.2 核心类型定义

```go
// pkg/types/task.go

package types

import "time"

// TaskStatus 任务状态
type TaskStatus int

const (
    StatusPending TaskStatus = iota
    StatusDownloading
    StatusPaused
    StatusCompleted
    StatusFailed
    StatusCanceled
)

// String 状态字符串
func (s TaskStatus) String() string {
    switch s {
    case StatusPending:
        return "pending"
    case StatusDownloading:
        return "downloading"
    case StatusPaused:
        return "paused"
    case StatusCompleted:
        return "completed"
    case StatusFailed:
        return "failed"
    case StatusCanceled:
        return "canceled"
    default:
        return "unknown"
    }
}

// TaskStatusFromString 从字符串解析状态
func TaskStatusFromString(s string) TaskStatus {
    switch s {
    case "pending":
        return StatusPending
    case "downloading":
        return StatusDownloading
    case "paused":
        return StatusPaused
    case "completed":
        return StatusCompleted
    case "failed":
        return StatusFailed
    case "canceled":
        return StatusCanceled
    default:
        return StatusPending
    }
}

// Task 下载任务
type Task struct {
    ID          uint        `json:"id" gorm:"primaryKey"`
    URL         string      `json:"url" gorm:"size:2048;not null"`
    DisplayName string      `json:"display_name" gorm:"size:255"`
    Filename    string      `json:"filename" gorm:"size:512"`
    FilePath    string      `json:"file_path" gorm:"size:1024"`
    Size        int64       `json:"size" gorm:"default:0"`
    Downloaded  int64       `json:"downloaded" gorm:"default:0"`
    Progress    int         `json:"progress" gorm:"default:0"`
    Speed       int64       `json:"speed"`
    Status      TaskStatus  `json:"status" gorm:"size:32;default:'pending'"`
    Error       string      `json:"error,omitempty" gorm:"size:1024"`
    Threads     int         `json:"threads" gorm:"default:4"`
    CreatedAt   time.Time
    UpdatedAt   time.Time
    CompletedAt *time.Time `json:"completed_at,omitempty"`
}
```

---

## 2. HTTP/HTTPS下载模块

### 2.1 模块结构

```
internal/http/
├── client.go        # HTTP客户端封装
├── downloader.go    # 下载器实现
├── range.go         # Range请求处理
└── resume.go        # 断点续传
```

### 2.2 HTTP客户端

```go
// internal/http/client.go

package http

import (
    "crypto/tls"
    "net/http"
    "time"
)

// Config HTTP客户端配置
type Config struct {
    Timeout        time.Duration
    ConnectTimeout time.Duration
    MaxRetries     int
    BufferSize     int
    UserAgent      string
    FollowRedirect bool
    TLSConfig      *tls.Config
}

// DefaultConfig 默认配置
var DefaultConfig = Config{
    Timeout:        5 * time.Minute,
    ConnectTimeout: 30 * time.Second,
    MaxRetries:     3,
    BufferSize:     32 * 1024,
    UserAgent:      "OpenDownloader/1.0",
    FollowRedirect: true,
    TLSConfig:      &tls.Config{MinVersion: tls.VersionTLS12},
}

// Client HTTP客户端
type Client struct {
    config Config
    client *http.Client
}

// NewClient 创建HTTP客户端
func NewClient(cfg Config) *Client {
    if cfg.Timeout == 0 {
        cfg = DefaultConfig
    }

    transport := &http.Transport{
        Proxy:             http.ProxyFromEnvironment,
        TLSClientConfig:   cfg.TLSConfig,
        DialContext:       newDialer(cfg.ConnectTimeout),
        IdleConnTimeout:   90 * time.Second,
        DisableKeepAlives: false,
    }

    return &Client{
        config: cfg,
        client: &http.Client{
            Transport: transport,
            Timeout:   cfg.Timeout,
            CheckRedirect: func(req *http.Request, via []*http.Request) error {
                if !cfg.FollowRedirect {
                    return http.ErrUseLastResponse
                }
                return nil
            },
        },
    }
}

// Do 执行请求
func (c *Client) Do(req *http.Request) (*http.Response, error) {
    req.Header.Set("User-Agent", c.config.UserAgent)
    return c.client.Do(req)
}
```

### 2.3 分片下载器

```go
// internal/http/downloader.go

package http

import (
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "net/http"
    "os"
    "path/filepath"
    "sync"
    "time"
)

var (
    ErrInvalidRange     = errors.New("invalid range")
    ErrRangeNotSupport  = errors.New("range not supported")
    ErrDownloadCanceled = errors.New("download canceled")
)

// Downloader HTTP下载器
type Downloader struct {
    client  *Client
    config  Config
    tempDir string
    mu      sync.Mutex
}

// NewDownloader 创建下载器
func NewDownloader(cfg Config, tempDir string) *Downloader {
    return &Downloader{
        client:  NewClient(cfg),
        config:  cfg,
        tempDir: tempDir,
    }
}

// DownloadResult 下载结果
type DownloadResult struct {
    Filename string
    Size     int64
    Speed    int64
    Duration time.Duration
}

// DownloadTask 下载任务
type DownloadTask struct {
    URL       string
    Filename  string
    Size      int64
    Threads   int
    RangeSize int64
    ResumeInfo *ResumeInfo
}

// ResumeInfo 断点续传信息
type ResumeInfo struct {
    TempDir   string      `json:"temp_dir"`
    FileSize  int64       `json:"file_size"`
    PieceSize int64       `json:"piece_size"`
    Pieces    []PieceState `json:"pieces"`
}

// PieceState 分片状态
type PieceState struct {
    Index   int   `json:"index"`
    Start   int64 `json:"start"`
    End     int64 `json:"end"`
    Current int64 `json:"current"`
    Done    bool  `json:"done"`
}

// Download 执行下载
func (d *Downloader) Download(ctx context.Context, task *DownloadTask) (*DownloadResult, error) {
    info, err := d.getFileInfo(ctx, task.URL)
    if err != nil {
        return nil, fmt.Errorf("get file info: %w", err)
    }

    task.Size = info.Size

    tempDir := filepath.Join(d.tempDir, fmt.Sprintf(".opendownloader.%d", time.Now().UnixNano()))
    if err := os.MkdirAll(tempDir, 0755); err != nil {
        return nil, fmt.Errorf("create temp dir: %w", err)
    }
    defer os.RemoveAll(tempDir)

    startTime := time.Now()
    var totalDownloaded int64

    if info.AcceptRanges && info.Size > 0 && task.Threads > 1 {
        if task.RangeSize == 0 {
            task.RangeSize = 2 * 1024 * 1024
        }
        pieces := d.calculatePieces(info.Size, task.RangeSize)

        totalDownloaded, err = d.downloadPieces(ctx, task.URL, tempDir, pieces, task.Threads)
        if err != nil {
            return nil, fmt.Errorf("download pieces: %w", err)
        }

        if err := d.mergePieces(tempDir, pieces, task.Filename); err != nil {
            return nil, fmt.Errorf("merge pieces: %w", err)
        }
    } else {
        totalDownloaded, err = d.downloadWholeFile(ctx, task.URL, task.Filename)
        if err != nil {
            return nil, fmt.Errorf("download whole file: %w", err)
        }
    }

    duration := time.Since(startTime)
    speed := int64(float64(totalDownloaded) / duration.Seconds())

    return &DownloadResult{
        Filename: task.Filename,
        Size:     totalDownloaded,
        Speed:    speed,
        Duration: duration,
    }, nil
}

// downloadWholeFile 不分片下载整个文件（回退机制）
func (d *Downloader) downloadWholeFile(ctx context.Context, url, filename string) (int64, error) {
    req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
    if err != nil {
        return 0, err
    }

    resp, err := d.client.Do(req)
    if err != nil {
        return 0, err
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        return 0, fmt.Errorf("unexpected status: %d", resp.StatusCode)
    }

    f, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
    if err != nil {
        return 0, err
    }
    defer f.Close()

    buf := make([]byte, d.config.BufferSize)
    var downloaded int64

    for {
        select {
        case <-ctx.Done():
            return downloaded, ctx.Err()
        default:
        }

        n, err := resp.Body.Read(buf)
        if n > 0 {
            if _, writeErr := f.Write(buf[:n]); writeErr != nil {
                return downloaded, fmt.Errorf("write file: %w", writeErr)
            }
            downloaded += int64(n)
        }
        if err == io.EOF {
            break
        }
        if err != nil {
            return downloaded, err
        }
    }

    return downloaded, nil
}

// getFileInfo 获取文件信息
func (d *Downloader) getFileInfo(ctx context.Context, url string) (*FileInfo, error) {
    req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
    if err != nil {
        return nil, err
    }

    resp, err := d.client.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
        return nil, fmt.Errorf("unexpected status: %d", resp.StatusCode)
    }

    size := resp.ContentLength
    acceptRanges := resp.Header.Get("Accept-Ranges") == "bytes"

    return &FileInfo{
        Size:         size,
        AcceptRanges: acceptRanges,
        ContentType:  resp.Header.Get("Content-Type"),
        Filename:     getFilenameFromHeader(resp.Header),
    }, nil
}

// FileInfo 文件信息
type FileInfo struct {
    Size         int64
    AcceptRanges bool
    ContentType  string
    Filename     string
}

// calculatePieces 计算分片
func (d *Downloader) calculatePieces(totalSize, pieceSize int64) []PieceState {
    var pieces []PieceState
    var start int64
    var index int

    for start < totalSize {
        end := start + pieceSize - 1
        if end >= totalSize {
            end = totalSize - 1
        }

        pieces = append(pieces, PieceState{
            Index:   index,
            Start:   start,
            End:     end,
            Current: start,
            Done:    false,
        })

        start = end + 1
        index++
    }

    return pieces
}

// downloadPieces 并发下载分片
func (d *Downloader) downloadPieces(ctx context.Context, url, tempDir string, pieces []PieceState, threads int) (int64, error) {
    var wg sync.WaitGroup
    var mu sync.Mutex
    totalDownloaded := int64(0)
    var firstErr error

    semaphore := make(chan struct{}, threads)

    for i := range pieces {
        wg.Add(1)
        go func(index int) {
            defer wg.Done()

            select {
            case <-ctx.Done():
                return
            case semaphore <- struct{}{}:
                defer func() { <-semaphore }()
            }

            downloaded, err := d.downloadPiece(ctx, url, tempDir, &pieces[index])
            if err != nil {
                if firstErr == nil {
                    firstErr = err
                }
                return
            }

            mu.Lock()
            totalDownloaded += downloaded
            mu.Unlock()
        }(i)
    }

    wg.Wait()

    if firstErr != nil {
        return totalDownloaded, firstErr
    }

    return totalDownloaded, nil
}

// downloadPiece 下载单个分片
func (d *Downloader) downloadPiece(ctx context.Context, url, tempDir string, piece *PieceState) (int64, error) {
    if piece.Done {
        return piece.End - piece.Start + 1, nil
    }

    req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
    if err != nil {
        return 0, err
    }

    req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", piece.Current, piece.End))

    resp, err := d.client.Do(req)
    if err != nil {
        return 0, err
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusPartialContent {
        return 0, fmt.Errorf("unexpected status: %d", resp.StatusCode)
    }

    pieceFile := filepath.Join(tempDir, fmt.Sprintf("piece.%d", piece.Index))
    f, err := os.OpenFile(pieceFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
    if err != nil {
        return 0, err
    }

    buf := make([]byte, d.config.BufferSize)
    downloaded := int64(0)

    for {
        select {
        case <-ctx.Done():
            f.Close()
            return downloaded, ctx.Err()
        default:
        }

        n, err := resp.Body.Read(buf)
        if n > 0 {
            if _, writeErr := f.Write(buf[:n]); writeErr != nil {
                return 0, writeErr
            }
            downloaded += int64(n)
            piece.Current += int64(n)
        }
        if err == io.EOF {
            break
        }
        if err != nil {
            f.Close()
            return downloaded, err
        }
    }

    f.Close()
    piece.Done = true

    return downloaded, nil
}

// mergePieces 合并分片（流式读取避免OOM）
func (d *Downloader) mergePieces(tempDir string, pieces []PieceState, filename string) error {
    f, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
    if err != nil {
        return err
    }
    defer f.Close()

    buf := make([]byte, d.config.BufferSize)

    for _, piece := range pieces {
        pieceFile := filepath.Join(tempDir, fmt.Sprintf("piece.%d", piece.Index))
        pf, err := os.Open(pieceFile)
        if err != nil {
            return err
        }

        for {
            n, readErr := pf.Read(buf)
            if n > 0 {
                if _, writeErr := f.Write(buf[:n]); writeErr != nil {
                    pf.Close()
                    return fmt.Errorf("write piece: %w", writeErr)
                }
            }
            if readErr == io.EOF {
                break
            }
            if readErr != nil {
                pf.Close()
                return fmt.Errorf("read piece: %w", readErr)
            }
        }

        pf.Close()
    }

    return nil
}

// saveState 保存断点续传状态（线程安全）
func (d *Downloader) saveState(stateFile string, pieces []PieceState, fileSize, pieceSize int64) error {
    d.mu.Lock()
    defer d.mu.Unlock()

    resumeInfo := ResumeInfo{
        TempDir:   d.tempDir,
        FileSize:  fileSize,
        PieceSize: pieceSize,
        Pieces:    pieces,
    }

    data, err := json.Marshal(resumeInfo)
    if err != nil {
        return err
    }
    return os.WriteFile(stateFile, data, 0644)
}

// getFilenameFromHeader 从响应头获取文件名
func getFilenameFromHeader(header http.Header) string {
    disposition := header.Get("Content-Disposition")
    if disposition == "" {
        return ""
    }
    return ""
}
```

### 2.4 Range请求处理

```go
// internal/http/range.go

package http

import (
    "fmt"
    "strconv"
    "strings"
)

// RangeParser Range请求解析器
type RangeParser struct{}

// ParseRange 解析Range头
func (rp *RangeParser) ParseRange(header string, size int64) ([]Range, error) {
    if header == "" {
        return nil, nil
    }

    if !strings.HasPrefix(header, "bytes=") {
        return nil, ErrInvalidRange
    }

    parts := strings.Split(header[6:], ",")
    var ranges []Range

    for _, part := range parts {
        part = strings.TrimSpace(part)
        if part == "" {
            continue
        }

        idx := strings.Index(part, "-")
        if idx < 0 {
            return nil, ErrInvalidRange
        }

        startStr := strings.TrimSpace(part[:idx])
        endStr := strings.TrimSpace(part[idx+1:])

        var start, end int64
        var parseErr error

        if startStr == "" {
            end, parseErr = parseInt64(endStr)
            if parseErr != nil {
                return nil, ErrInvalidRange
            }
            start = size - end - 1
            end = size - 1
        } else if endStr == "" {
            start, parseErr = parseInt64(startStr)
            if parseErr != nil {
                return nil, ErrInvalidRange
            }
            end = size - 1
        } else {
            start, parseErr = parseInt64(startStr)
            if parseErr != nil {
                return nil, ErrInvalidRange
            }
            end, parseErr = parseInt64(endStr)
            if parseErr != nil {
                return nil, ErrInvalidRange
            }
        }

        if start > end || start < 0 || end >= size {
            return nil, ErrInvalidRange
        }

        ranges = append(ranges, Range{
            Start: start,
            End:   end,
        })
    }

    return ranges, nil
}

// Range 表示一个字节范围
type Range struct {
    Start int64
    End   int64
}

// ContentRange Content-Range头的值
func (r Range) ContentRange(size int64) string {
    return fmt.Sprintf("bytes %d-%d/%d", r.Start, r.End, size)
}

// Length 返回范围长度
func (r Range) Length() int64 {
    return r.End - r.Start + 1
}

// parseInt64 解析int64
func parseInt64(s string) (int64, error) {
    v, err := strconv.ParseInt(s, 10, 64)
    if err != nil {
        return 0, fmt.Errorf("parse int64 %q: %w", s, err)
    }
    return v, nil
}
```

### 2.5 断点续传

```go
// internal/http/resume.go

package http

import (
    "encoding/json"
    "errors"
    "fmt"
    "os"
    "path/filepath"
    "sync"
)

var (
    ErrNoResumeInfo   = errors.New("no resume info")
    ErrResumeInfoCorrupt = errors.New("resume info corrupt")
)

// ResumeManager 断点续传管理器
type ResumeManager struct {
    tempDir string
    mu      sync.RWMutex
}

// NewResumeManager 创建断点续传管理器
func NewResumeManager(tempDir string) *ResumeManager {
    return &ResumeManager{
        tempDir: tempDir,
    }
}

// GetResumeInfo 获取断点信息
func (rm *ResumeManager) GetResumeInfo(taskID uint, url string) (*ResumeInfo, error) {
    key := rm.makeKey(taskID, url)
    infoFile := filepath.Join(rm.tempDir, key+".json")

    data, err := os.ReadFile(infoFile)
    if err != nil {
        if os.IsNotExist(err) {
            return nil, ErrNoResumeInfo
        }
        return nil, err
    }

    var info ResumeInfo
    if err := json.Unmarshal(data, &info); err != nil {
        return nil, ErrResumeInfoCorrupt
    }

    return &info, nil
}

// SaveResumeInfo 保存断点信息
func (rm *ResumeManager) SaveResumeInfo(taskID uint, url string, info *ResumeInfo) error {
    key := rm.makeKey(taskID, url)
    infoFile := filepath.Join(rm.tempDir, key+".json")

    data, err := json.Marshal(info)
    if err != nil {
        return err
    }

    return os.WriteFile(infoFile, data, 0644)
}

// DeleteResumeInfo 删除断点信息
func (rm *ResumeManager) DeleteResumeInfo(taskID uint, url string) error {
    key := rm.makeKey(taskID, url)
    infoFile := filepath.Join(rm.tempDir, key+".json")

    return os.Remove(infoFile)
}

// UpdatePieceProgress 更新分片进度
func (rm *ResumeManager) UpdatePieceProgress(taskID uint, url string, pieceIndex int, current int64) error {
    info, err := rm.GetResumeInfo(taskID, url)
    if err != nil {
        return err
    }

    if pieceIndex >= len(info.Pieces) {
        return errors.New("piece index out of range")
    }

    info.Pieces[pieceIndex].Current = current

    return rm.SaveResumeInfo(taskID, url, info)
}

// makeKey 生成任务key
func (rm *ResumeManager) makeKey(taskID uint, url string) string {
    return fmt.Sprintf("task.%d", taskID)
}
```

---

## 3. 任务调度系统

### 3.1 模块结构

```
internal/core/
├── scheduler.go   # 调度器
├── worker.go      # Worker实现
├── pool.go        # goroutine池
└── limiter.go     # 限速器
```

### 3.2 调度器

```go
// internal/core/scheduler.go

package core

import (
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "os"
    "path/filepath"
    "sync"
    "time"

    "go.uber.org/zap"
    "opendownloader/internal/database"
    "opendownloader/internal/http"
    "opendownloader/internal/logger"
    "opendownloader/pkg/types"
)

var (
    ErrTaskNotFound   = errors.New("task not found")
    ErrTaskRunning    = errors.New("task already running")
    ErrTaskNotRunning = errors.New("task not running")
)

// Scheduler 下载调度器
type Scheduler struct {
    cfg          Config
    db           *database.DB
    workers      *Pool
    limiter      *Limiter
    tasks        map[uint]*types.Task
    taskCancels  map[uint]context.CancelFunc
    taskQueue    chan *types.Task
    logger       *logger.Logger
    mu           sync.RWMutex
    wg           sync.WaitGroup
    running      bool
    ctx          context.Context
    cancel       context.CancelFunc
}

// Config 调度器配置
type Config struct {
    MaxConcurrent int
    MaxWorkers    int
    BufferSize    int
    DownloadDir   string
}

// DefaultConfig 默认配置
var DefaultConfig = Config{
    MaxConcurrent: 3,
    MaxWorkers:    16,
    BufferSize:    100,
    DownloadDir:   "./downloads",
}

// NewScheduler 创建调度器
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
        cfg:          cfg,
        db:           db,
        workers:      NewPool(cfg.MaxWorkers),
        limiter:      NewLimiter(),
        tasks:        make(map[uint]*types.Task),
        taskCancels:  make(map[uint]context.CancelFunc),
        taskQueue:    make(chan *types.Task, cfg.BufferSize),
        logger:       log,
        running:      false,
        ctx:          ctx,
        cancel:    cancel,
    }, nil
}

// Start 启动调度器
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
    s.workers.Start(s.ctx)

    return nil
}

// Stop 停止调度器（优雅关闭）
func (s *Scheduler) Stop() error {
    s.mu.Lock()
    if !s.running {
        s.mu.Unlock()
        return nil
    }
    s.running = false
    s.mu.Unlock()

    // 1. 取消 context，通知所有 goroutine 退出
    s.cancel()

    // 2. 停止 Worker Pool，等待正在执行的任务完成
    s.workers.StopAll()

    // 3. 等待所有活跃的 processTask goroutine 退出
    s.wg.Wait()

    s.logger.Info("scheduler stopped")

    return nil
}

// runLoop 任务处理循环
func (s *Scheduler) runLoop() {
    for {
        select {
        case <-s.ctx.Done():
            return
        case task := <-s.taskQueue:
            s.processTask(task)
        }
    }
}

// recoverTasks 恢复未完成的任务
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

// Submit 提交任务
func (s *Scheduler) Submit(task *types.Task) error {
    s.mu.RLock()
    if !s.running {
        s.mu.RUnlock()
        return errors.New("scheduler not running")
    }
    s.mu.RUnlock()

    if err := s.db.SaveTask(task); err != nil {
        return fmt.Errorf("save task: %w", err)
    }

    select {
    case s.taskQueue <- task:
        return nil
    default:
        return errors.New("task queue full")
    }
}

// processTask 处理任务
func (s *Scheduler) processTask(task *types.Task) {
    s.wg.Add(1)
    defer s.wg.Done()

    s.mu.Lock()
    taskCtx, taskCancel := context.WithCancel(s.ctx)
    s.tasks[task.ID] = task
    s.taskCancels[task.ID] = taskCancel
    s.mu.Unlock()

    task.Status = types.StatusDownloading
    s.db.UpdateTaskStatus(task.ID, types.StatusDownloading)

    s.logger.Info("task started",
        zap.Uint("id", task.ID),
        zap.String("url", task.URL),
    )

    tempDir := filepath.Join(os.TempDir(), "opendownloader", fmt.Sprintf("task_%d", task.ID))
    os.MkdirAll(tempDir, 0755)

    resumeInfo := loadResumeInfo(tempDir)

    downloader := http.NewDownloader(http.DefaultConfig, tempDir)

    err := downloader.Download(taskCtx, &http.DownloadTask{
        URL:       task.URL,
        Filename:  filepath.Join(s.cfg.DownloadDir, task.Filename),
        Threads:   task.Threads,
        ResumeInfo: resumeInfo,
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
        now := time.Now()
        task.CompletedAt = &now
        os.RemoveAll(tempDir)
    }

    s.db.UpdateTask(task)

    s.mu.Lock()
    delete(s.tasks, task.ID)
    delete(s.taskCancels, task.ID)
    s.mu.Unlock()
}

// loadResumeInfo 加载断点续传信息
func loadResumeInfo(tempDir string) *http.ResumeInfo {
    stateFile := filepath.Join(tempDir, "state.json")
    if !fileExists(stateFile) {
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

// fileExists 检查文件是否存在
func fileExists(path string) bool {
    _, err := os.Stat(path)
    return !os.IsNotExist(err)
}

// Pause 暂停任务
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

// Resume 恢复任务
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

// Cancel 取消任务
func (s *Scheduler) Cancel(taskID uint) error {
    s.mu.Lock()
    task, ok := s.tasks[taskID]
    taskCancel, hasCancel := s.taskCancels[taskID]
    s.mu.Unlock()

    if !ok {
        var err error
        task, err = s.db.GetTask(taskID)
        if err != nil {
            return ErrTaskNotFound
        }
    }

    task.Status = types.StatusCanceled
    s.db.UpdateTaskStatus(taskID, types.StatusCanceled)

    if hasCancel {
        taskCancel()
        s.mu.Lock()
        delete(s.taskCancels, taskID)
        s.mu.Unlock()
        s.logger.Info("task canceled and stopped", zap.Uint("id", taskID))
    } else {
        s.logger.Info("task canceled", zap.Uint("id", taskID))
    }

    return nil
}

// GetStatus 获取任务状态
func (s *Scheduler) GetStatus(taskID uint) (*types.Task, error) {
    s.mu.RLock()
    task, ok := s.tasks[taskID]
    s.mu.RUnlock()

    if ok {
        return task, nil
    }

    return s.db.GetTask(taskID)
}

// ListTasks 列出所有任务
func (s *Scheduler) ListTasks() ([]*types.Task, error) {
    return s.db.ListTasks()
}
```

### 3.3 Worker池

```go
// internal/core/pool.go

package core

import (
    "context"
    "sync"
)

// Pool goroutine池
type Pool struct {
    workers int
    tasks   chan func()
    wg      sync.WaitGroup
    running bool
    mu      sync.Mutex
}

// NewPool 创建goroutine池
func NewPool(workers int) *Pool {
    return &Pool{
        workers: workers,
        tasks:   make(chan func(), workers*10),
        running: true,
    }
}

// Start 启动池
func (p *Pool) Start(ctx context.Context) {
    p.mu.Lock()
    if !p.running {
        p.mu.Unlock()
        return
    }
    p.mu.Unlock()

    for i := 0; i < p.workers; i++ {
        p.wg.Add(1)
        go p.worker(ctx, i)
    }
}

// worker 工作goroutine
func (p *Pool) worker(ctx context.Context, id int) {
    defer p.wg.Done()

    for {
        select {
        case <-ctx.Done():
            return
        case task, ok := <-p.tasks:
            if !ok {
                return
            }
            task()
        }
    }
}

// Submit 提交任务
func (p *Pool) Submit(task func()) bool {
    p.mu.Lock()
    if !p.running {
        p.mu.Unlock()
        return false
    }
    p.mu.Unlock()

    select {
    case p.tasks <- task:
        return true
    default:
        return false
    }
}

// StopAll 停止所有worker
func (p *Pool) StopAll() {
    p.mu.Lock()
    p.running = false
    close(p.tasks)
    p.mu.Unlock()

    p.wg.Wait()
}
```

### 3.4 限速器

```go
// internal/core/limiter.go

package core

import (
    "sync"
    "time"
)

// Limiter 限速器
type Limiter struct {
    maxSpeed    int64
    currentSpeed int64
    burst       int64
    tokens      int64
    lastUpdate  time.Time
    mu          sync.Mutex
}

// NewLimiter 创建限速器
func NewLimiter() *Limiter {
    return &Limiter{
        maxSpeed:    0,
        burst:       1024 * 1024,
        tokens:      1024 * 1024,
        lastUpdate:  time.Now(),
    }
}

// SetMaxSpeed 设置最大速度
func (l *Limiter) SetMaxSpeed(maxSpeed int64) {
    l.mu.Lock()
    defer l.mu.Unlock()

    l.maxSpeed = maxSpeed
}

// Allow 允许n字节通过
func (l *Limiter) Allow(n int64) bool {
    l.mu.Lock()
    defer l.mu.Unlock()

    if l.maxSpeed == 0 {
        return true
    }

    now := time.Now()
    elapsed := now.Sub(l.lastUpdate).Seconds()
    l.tokens += int64(float64(l.maxSpeed) * elapsed)
    if l.tokens > l.burst {
        l.tokens = l.burst
    }
    l.lastUpdate = now

    if l.tokens >= n {
        l.tokens -= n
        return true
    }

    return false
}

// Wait 等待直到允许n字节通过
func (l *Limiter) Wait(n int64) {
    for {
        if l.Allow(n) {
            return
        }
        time.Sleep(10 * time.Millisecond)
    }
}
```

---

## 4. 数据库层

### 4.1 模块结构

```
internal/database/
├── db.go         # 数据库连接
├── task.go       # 任务表操作
└── migrate.go    # 数据迁移
```

### 4.2 数据库实现

```go
// internal/database/db.go

package database

import (
    "errors"
    "fmt"
    "os"
    "path/filepath"
    "time"

    "github.com/glebarez/sqlite"
    "gorm.io/gorm"
    "gorm.io/gorm/logger"
)

// ErrTaskNotFound 任务不存在
var ErrTaskNotFound = errors.New("task not found in database")

// DB 数据库连接
type DB struct {
    *gorm.DB
}

// Config 数据库配置
type Config struct {
    Path string
}

// NewDB 创建数据库连接
func NewDB(cfg Config) (*DB, error) {
    if cfg.Path == "" {
        cfg.Path = "./data/opendownloader.db"
    }

    dir := filepath.Dir(cfg.Path)
    if err := os.MkdirAll(dir, 0755); err != nil {
        return nil, fmt.Errorf("create db dir: %w", err)
    }

    db, err := gorm.Open(sqlite.Open(cfg.Path), &gorm.Config{
        Logger: logger.Default.LogMode(logger.Info),
    })
    if err != nil {
        return nil, fmt.Errorf("open db: %w", err)
    }

    sqlDB, err := db.DB()
    if err != nil {
        return nil, fmt.Errorf("get sql.DB: %w", err)
    }

    sqlDB.SetMaxIdleConns(10)
    sqlDB.SetMaxOpenConns(100)
    sqlDB.SetConnMaxLifetime(time.Hour)

    return &DB{db}, nil
}

// Close 关闭数据库
func (db *DB) Close() error {
    sqlDB, err := db.DB.DB()
    if err != nil {
        return err
    }
    return sqlDB.Close()
}
```

```go
// internal/database/task.go

package database

import (
    "errors"
    "time"

    "gorm.io/gorm"
    "opendownloader/pkg/types"
)

// Task 任务模型
type Task struct {
    ID          uint           `gorm:"primaryKey"`
    URL         string         `gorm:"size:2048;not null"`
    DisplayName string         `gorm:"size:255"`
    Filename    string         `gorm:"size:512"`
    FilePath    string         `gorm:"size:1024"`
    Size        int64          `gorm:"default:0"`
    Downloaded  int64          `gorm:"default:0"`
    Progress    int            `gorm:"default:0"`
    Speed       int64          `gorm:"default:0"`
    Status      string         `gorm:"size:32;default:'pending'"`
    Error       string         `gorm:"size:1024"`
    Threads     int            `gorm:"default:4"`
    CreatedAt   time.Time
    UpdatedAt   time.Time
    CompletedAt *time.Time
}

// ToTask 转换为types.Task
func (t *Task) ToTask() *types.Task {
    return &types.Task{
        ID:          t.ID,
        URL:         t.URL,
        DisplayName: t.DisplayName,
        Filename:    t.Filename,
        FilePath:    t.FilePath,
        Size:        t.Size,
        Downloaded:  t.Downloaded,
        Progress:    t.Progress,
        Speed:       t.Speed,
        Status:      types.TaskStatusFromString(t.Status),
        Error:       t.Error,
        Threads:     t.Threads,
        CreatedAt:   t.CreatedAt,
        UpdatedAt:   t.UpdatedAt,
        CompletedAt: t.CompletedAt,
    }
}

// FromTask 从types.Task创建
func FromTask(t *types.Task) *Task {
    return &Task{
        ID:          t.ID,
        URL:         t.URL,
        DisplayName: t.DisplayName,
        Filename:    t.Filename,
        FilePath:    t.FilePath,
        Size:        t.Size,
        Downloaded:  t.Downloaded,
        Progress:    t.Progress,
        Speed:       t.Speed,
        Status:      t.Status.String(),
        Error:       t.Error,
        Threads:     t.Threads,
        CreatedAt:   t.CreatedAt,
        UpdatedAt:   t.UpdatedAt,
        CompletedAt: t.CompletedAt,
    }
}

// SaveTask 保存任务
func (db *DB) SaveTask(task *types.Task) error {
    return db.DB.Create(FromTask(task)).Error
}

// GetTask 获取任务
func (db *DB) GetTask(id uint) (*types.Task, error) {
    var task Task
    if err := db.DB.First(&task, id).Error; err != nil {
        if errors.Is(err, gorm.ErrRecordNotFound) {
            return nil, ErrTaskNotFound
        }
        return nil, err
    }
    return task.ToTask(), nil
}

// UpdateTask 更新任务
func (db *DB) UpdateTask(task *types.Task) error {
    return db.DB.Save(FromTask(task)).Error
}

// UpdateTaskStatus 更新任务状态
func (db *DB) UpdateTaskStatus(id uint, status types.TaskStatus) error {
    return db.DB.Model(&Task{}).Where("id = ?", id).Update("status", status.String()).Error
}

// DeleteTask 删除任务
func (db *DB) DeleteTask(id uint) error {
    return db.DB.Delete(&Task{}, id).Error
}

// ListTasks 列出所有任务
func (db *DB) ListTasks() ([]*types.Task, error) {
    var tasks []Task
    if err := db.DB.Order("created_at DESC").Find(&tasks).Error; err != nil {
        return nil, err
    }

    var result []*types.Task
    for _, t := range tasks {
        result = append(result, t.ToTask())
    }
    return result, nil
}

// GetPendingTasks 获取待处理任务
func (db *DB) GetPendingTasks() ([]*types.Task, error) {
    var tasks []Task
    if err := db.DB.Where("status IN ?", []string{"pending", "paused"}).Find(&tasks).Error; err != nil {
        return nil, err
    }

    var result []*types.Task
    for _, t := range tasks {
        result = append(result, t.ToTask())
    }
    return result, nil
}
```

```go
// internal/database/migrate.go

package database

import (
    "fmt"

    "gorm.io/gorm"
)

// Migrate 执行数据库迁移
func Migrate(db *gorm.DB) error {
    if err := db.AutoMigrate(&Task{}); err != nil {
        return fmt.Errorf("auto migrate: %w", err)
    }

    return nil
}
```

---

## 5. 配置系统

### 5.1 模块结构

```
internal/config/
├── config.go      # 配置结构
└── loader.go      # 配置加载
```

### 5.2 配置实现

```go
// internal/config/config.go

package config

import (
    "time"
)

// Config 全局配置
type Config struct {
    App      AppConfig
    Download DownloadConfig
    TUI      TUIConfig
    Chrome   ChromeConfig
    Log      LogConfig
    Database DatabaseConfig
}

// AppConfig 应用配置
type AppConfig struct {
    Name    string
    Version string
    DataDir string
}

// DownloadConfig 下载配置
type DownloadConfig struct {
    MaxConcurrent    int
    MaxWorkers       int
    BufferSize       int
    TempDir          string
    DownloadDir      string
    MaxSpeed         int64
    ConnectTimeout   time.Duration
    ReadTimeout      time.Duration
    MaxRetries       int
    FollowRedirect   bool
}

// TUIConfig TUI配置
type TUIConfig struct {
    Theme      string
    RefreshRate time.Duration
}

// ChromeConfig Chrome插件配置
type ChromeConfig struct {
    Enabled       bool
    NativeHost    string
    AutoIntercept bool
}

// LogConfig 日志配置
type LogConfig struct {
    Level      string
    Format     string
    Output     string
    MaxSize    int64
    MaxBackups int
    MaxAge     int
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
    Type string
    Path string
}
```

```go
// internal/config/loader.go

package config

import (
    "fmt"
    "os"
    "path/filepath"

    "github.com/spf13/viper"
)

// Load 加载配置
func Load(configPath string) (*Config, error) {
    v := viper.New()

    setDefaults(v)

    if configPath != "" {
        v.SetConfigFile(configPath)
    } else {
        v.SetConfigName("config")
        v.SetConfigType("yaml")
        v.AddConfigPath(".")
        v.AddConfigPath("./config")
        homeDir, _ := os.UserHomeDir()
        v.AddConfigPath(filepath.Join(homeDir, ".opendownloader"))
    }

    v.AutomaticEnv()

    if err := v.ReadInConfig(); err != nil {
        if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
            return nil, fmt.Errorf("read config: %w", err)
        }
    }

    var cfg Config

    if err := v.Unmarshal(&cfg); err != nil {
        return nil, fmt.Errorf("unmarshal config: %w", err)
    }

    if err := validate(&cfg); err != nil {
        return nil, fmt.Errorf("validate config: %w", err)
    }

    return &cfg, nil
}

// setDefaults 设置默认值
func setDefaults(v *viper.Viper) {
    v.SetDefault("app.name", "OpenDownloader")
    v.SetDefault("app.version", "1.0.0")
    
    homeDir, _ := os.UserHomeDir()
    v.SetDefault("app.data_dir", filepath.Join(homeDir, ".opendownloader"))

    v.SetDefault("download.max_concurrent", 3)
    v.SetDefault("download.max_workers", 16)
    v.SetDefault("download.buffer_size", 32*1024)
    v.SetDefault("download.download_dir", "./downloads")
    v.SetDefault("download.connect_timeout", "30s")
    v.SetDefault("download.read_timeout", "5m")
    v.SetDefault("download.max_retries", 3)
    v.SetDefault("download.follow_redirect", true)

    v.SetDefault("tui.theme", "default")
    v.SetDefault("tui.refresh_rate", "100ms")

    v.SetDefault("chrome.enabled", true)
    v.SetDefault("chrome.auto_intercept", true)

    v.SetDefault("log.level", "info")
    v.SetDefault("log.format", "json")
    v.SetDefault("log.output", "stdout")
    v.SetDefault("log.max_size", 100)
    v.SetDefault("log.max_backups", 5)
    v.SetDefault("log.max_age", 30)

    v.SetDefault("database.type", "sqlite")
    v.SetDefault("database.path", filepath.Join(homeDir, ".opendownloader", "data.db"))
}

// validate 验证配置
func validate(cfg *Config) error {
    if cfg.Download.MaxConcurrent <= 0 {
        return fmt.Errorf("download.max_concurrent must be > 0")
    }

    if cfg.Download.MaxWorkers <= 0 {
        return fmt.Errorf("download.max_workers must be > 0")
    }

    return nil
}
```

---

## 6. 日志系统

### 6.1 模块结构

```
internal/logger/
└── logger.go     # 日志封装
```

### 6.2 日志实现

```go
// internal/logger/logger.go

package logger

import (
    "os"

    "go.uber.org/zap"
    "go.uber.org/zap/zapcore"
    "gopkg.in/natefinch/lumberjack.v2"
)

// Logger 日志器
type Logger struct {
    *zap.Logger
}

// Config 日志配置
type Config struct {
    Level      string
    Format     string
    Output     string
    MaxSize    int
    MaxBackups int
    MaxAge     int
}

// DefaultConfig 默认配置
var DefaultConfig = Config{
    Level:      "info",
    Format:     "json",
    Output:     "stdout",
    MaxSize:    100,
    MaxBackups: 5,
    MaxAge:     30,
}

// New 创建日志器
func New(cfg Config) (*Logger, error) {
    if cfg.Level == "" {
        cfg.Level = DefaultConfig.Level
    }
    if cfg.Format == "" {
        cfg.Format = DefaultConfig.Format
    }
    if cfg.Output == "" {
        cfg.Output = DefaultConfig.Output
    }

    level := parseLevel(cfg.Level)

    var encoder zapcore.Encoder
    var encoderConfig zapcore.EncoderConfig

    if cfg.Format == "console" {
        encoderConfig = zap.NewDevelopmentEncoderConfig()
        encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
        encoder = zapcore.NewConsoleEncoder(encoderConfig)
    } else {
        encoderConfig = zap.NewProductionEncoderConfig()
        encoderConfig.TimeKey = "time"
        encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
        encoder = zapcore.NewJSONEncoder(encoderConfig)
    }

    var writeSyncer zapcore.WriteSyncer

    if cfg.Output == "stdout" {
        writeSyncer = zapcore.AddSync(os.Stdout)
    } else if cfg.Output == "stderr" {
        writeSyncer = zapcore.AddSync(os.Stderr)
    } else {
        writer := &lumberjack.Logger{
            Filename:   cfg.Output,
            MaxSize:    cfg.MaxSize,
            MaxBackups: cfg.MaxBackups,
            MaxAge:     cfg.MaxAge,
            Compress:   true,
        }
        writeSyncer = zapcore.AddSync(writer)
    }

    core := zapcore.NewCore(
        encoder,
        writeSyncer,
        level,
    )

    zapLogger := zap.New(core, zap.AddCaller(), zap.AddCallerSkip(1))

    return &Logger{Logger: zapLogger}, nil
}

// parseLevel 解析日志级别
func parseLevel(level string) zapcore.Level {
    switch level {
    case "debug":
        return zapcore.DebugLevel
    case "info":
        return zapcore.InfoLevel
    case "warn":
        return zapcore.WarnLevel
    case "error":
        return zapcore.ErrorLevel
    default:
        return zapcore.InfoLevel
    }
}

// Sync 同步日志
func (l *Logger) Sync() error {
    return l.Logger.Sync()
}
```

---

## 附录

### A. 相关文档

- [总开发文档](./DEVELOPMENT.md) - 项目整体规划
- [扩展开发文档](./EXTENSION.md) - Chrome插件开发
- [打包文档](./BUILD.md) - 构建与发布
