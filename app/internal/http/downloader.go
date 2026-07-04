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
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"opendownloader/internal/logger"
	"opendownloader/pkg/utils"
)

var (
	ErrInvalidRange     = errors.New("invalid range")
	ErrRangeNotSupport  = errors.New("range not supported")
	ErrDownloadCanceled = errors.New("download canceled")
	ErrIdleTimeout      = errors.New("idle timeout")
)

type Downloader struct {
	client  *Client
	config  Config
	tempDir string
	mu      sync.Mutex
	logger  *logger.Logger
}

func NewDownloader(cfg Config, tempDir string) *Downloader {
	log, _ := logger.New(logger.DefaultConfig)
	return &Downloader{
		client:  NewClient(cfg),
		config:  cfg,
		tempDir: tempDir,
		logger:  log,
	}
}

func (d *Downloader) SetLogger(l *logger.Logger) {
	d.logger = l
}

func (d *Downloader) log() *logger.Logger {
	if d.logger == nil {
		log, _ := logger.New(logger.DefaultConfig)
		d.logger = log
	}
	return d.logger
}

type DownloadResult struct {
	Filename string
	Size     int64
	Speed    int64
	Duration time.Duration
}

type DownloadTask struct {
	URL        string
	Filename   string
	Size       int64
	Threads    int
	RangeSize  int64
	ResumeInfo *ResumeInfo
	OnProgress func(downloaded, total int64)
}

type ResumeInfo struct {
	TempDir   string      `json:"temp_dir"`
	FileSize  int64       `json:"file_size"`
	PieceSize int64       `json:"piece_size"`
	Pieces    []PieceState `json:"pieces"`
}

type PieceState struct {
	Index   int   `json:"index"`
	Start   int64 `json:"start"`
	End     int64 `json:"end"`
	Current int64 `json:"current"`
	Done    bool  `json:"done"`
}

func (d *Downloader) Download(ctx context.Context, task *DownloadTask) (*DownloadResult, error) {
	d.logger.Info("starting download", zap.String("url", task.URL), zap.String("filename", task.Filename))

	if err := os.MkdirAll(filepath.Dir(task.Filename), 0755); err != nil {
		d.logger.Error("failed to create download dir", zap.String("dir", filepath.Dir(task.Filename)), zap.Error(err))
		return nil, fmt.Errorf("create download dir: %w", err)
	}

	if task.OnProgress != nil {
		task.OnProgress(0, task.Size)
	}

	startTime := time.Now()
	var totalDownloaded int64
	var err error

	fileSize := task.Size
	acceptRanges := false

	if task.Threads > 1 && fileSize <= 0 {
		fileSize, acceptRanges, err = d.probeRangeSupport(ctx, task.URL)
		if err != nil {
			d.logger.Warn("range probe failed, falling back to single-thread", zap.Error(err))
		}
		if fileSize > 0 {
			task.Size = fileSize
			if task.OnProgress != nil {
				task.OnProgress(0, fileSize)
			}
		}
	}

	if acceptRanges && fileSize > 0 && task.Threads > 1 {
		pieces := d.calculatePieces(fileSize, fileSize/int64(task.Threads))
		d.logger.Info("starting multi-threaded download",
			zap.Int("threads", task.Threads),
			zap.Int("pieces", len(pieces)),
			zap.Int64("total_size", fileSize),
		)

		f, err2 := os.OpenFile(task.Filename, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0644)
		if err2 != nil {
			return nil, fmt.Errorf("open target file: %w", err2)
		}

		if err2 := f.Truncate(fileSize); err2 != nil {
			f.Close()
			return nil, fmt.Errorf("allocate file: %w", err2)
		}

		downloaded, dlErr := d.downloadPieces(ctx, task.URL, f, pieces, task.Threads, fileSize, task.OnProgress)
		totalDownloaded = downloaded
		f.Close()
		err = dlErr
		if err != nil {
			d.logger.Error("failed to download pieces", zap.String("url", task.URL), zap.Error(err))
			return nil, fmt.Errorf("download pieces: %w", err)
		}
	} else {
		if !acceptRanges {
			d.logger.Info("server does not support range requests, using single-threaded download")
		}
		totalDownloaded, err = d.downloadWholeFile(ctx, task.URL, task.Filename, fileSize, task.OnProgress)
		if err != nil {
			d.logger.Error("failed to download whole file", zap.String("url", task.URL), zap.Error(err))
			return nil, fmt.Errorf("download whole file: %w", err)
		}
	}

	duration := time.Since(startTime)
	speed := int64(float64(totalDownloaded) / duration.Seconds())

	d.logger.Info("download completed",
		zap.String("filename", task.Filename),
		zap.Int64("size", totalDownloaded),
		zap.Int64("speed", speed),
		zap.Duration("duration", duration),
	)

	return &DownloadResult{
		Filename: task.Filename,
		Size:     totalDownloaded,
		Speed:    speed,
		Duration: duration,
	}, nil
}

func (d *Downloader) probeRangeSupport(ctx context.Context, url string) (int64, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, false, err
	}
	req.Header.Set("Range", "bytes=0-0")

	resp, err := d.client.Do(req)
	if err != nil {
		return 0, false, err
	}
	defer resp.Body.Close()

	io.Copy(io.Discard, resp.Body)

	if resp.StatusCode == http.StatusPartialContent {
		cr := resp.Header.Get("Content-Range")
		var totalSize int64
		if cr != "" {
			parts := strings.Split(cr, "/")
			if len(parts) == 2 {
				totalSize, _ = strconv.ParseInt(parts[1], 10, 64)
			}
		}
		if totalSize <= 0 && resp.ContentLength > 0 {
			totalSize = resp.ContentLength
		}
		return totalSize, true, nil
	}

	if resp.StatusCode == http.StatusOK {
		return resp.ContentLength, false, nil
	}

	return 0, false, fmt.Errorf("unexpected status: %d", resp.StatusCode)
}

func (d *Downloader) downloadWholeFile(ctx context.Context, url, filename string, totalSize int64, onProgress func(int64, int64)) (int64, error) {
	d.logger.Debug("starting single-threaded download", zap.String("url", url), zap.String("filename", filename))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		d.logger.Error("failed to create request", zap.String("url", url), zap.Error(err))
		return 0, err
	}

	resp, err := d.client.Do(req)
	if err != nil {
		d.logger.Error("failed to execute request", zap.String("url", url), zap.Error(err))
		return 0, err
	}
	defer resp.Body.Close()

	d.logger.Debug("response received", zap.String("url", url), zap.Int("status_code", resp.StatusCode))

	if resp.StatusCode != http.StatusOK {
		d.logger.Error("unexpected status code", zap.String("url", url), zap.Int("status_code", resp.StatusCode))
		return 0, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	// 如果 totalSize 未知，从响应头获取
	if totalSize <= 0 && resp.ContentLength > 0 {
		totalSize = resp.ContentLength
		d.logger.Info("got file size from GET response", zap.Int64("size", totalSize))
	}
	if onProgress != nil && totalSize > 0 {
		onProgress(0, totalSize)
	}

	f, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		d.logger.Error("failed to open file for writing", zap.String("filename", filename), zap.Error(err))
		return 0, err
	}
	defer f.Close()

	buf := make([]byte, d.config.BufferSize)
	var downloaded int64

	for {
		select {
		case <-ctx.Done():
			d.logger.Info("download canceled", zap.String("url", url), zap.Int64("downloaded", downloaded))
			return downloaded, ctx.Err()
		default:
		}

		n, err := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := f.Write(buf[:n]); writeErr != nil {
				d.logger.Error("failed to write to file", zap.String("filename", filename), zap.Error(writeErr))
				return downloaded, fmt.Errorf("write file: %w", writeErr)
			}
			downloaded += int64(n)
			if onProgress != nil {
				onProgress(downloaded, totalSize)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			d.logger.Error("failed to read from response", zap.String("url", url), zap.Error(err))
			return downloaded, err
		}
	}

	if onProgress != nil {
		onProgress(downloaded, totalSize)
	}
	d.logger.Debug("single-threaded download completed", zap.String("filename", filename), zap.Int64("downloaded", downloaded))
	return downloaded, nil
}

func (d *Downloader) getFileInfo(ctx context.Context, url string) (*FileInfo, error) {
	// 先尝试 HEAD 请求
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := d.client.Do(req)
	if err == nil && resp != nil && (resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent) {
		defer resp.Body.Close()
		d.log().Info("file info from HEAD", zap.Int("status", resp.StatusCode), zap.Int64("size", resp.ContentLength))
		return d.parseFileInfo(resp), nil
	}
	if resp != nil {
		resp.Body.Close()
	}

	// HEAD 失败或不支持，直接用普通 GET 下载（不预先获取文件信息）
	d.log().Info("HEAD failed or not supported, will download without pre-fetching info", zap.String("url", url), zap.NamedError("head_error", err))

	// 返回一个默认的 FileInfo，让后续下载流程使用单线程下载
	return &FileInfo{
		Size:         -1, // 未知大小
		AcceptRanges: false,
		ContentType:  "",
		Filename:     "",
	}, nil
}

func (d *Downloader) parseFileInfo(resp *http.Response) *FileInfo {
	size := resp.ContentLength
	// 如果是 Range 请求，从 Content-Range 头解析实际文件大小
	if resp.StatusCode == http.StatusPartialContent {
		cr := resp.Header.Get("Content-Range")
		if cr != "" {
			// Content-Range 格式: bytes 0-1/1048576
			parts := strings.Split(cr, "/")
			if len(parts) == 2 {
				actualSize, err := strconv.ParseInt(parts[1], 10, 64)
				if err == nil {
					size = actualSize
				}
			}
		}
	}

	return &FileInfo{
		Size:         size,
		AcceptRanges: resp.Header.Get("Accept-Ranges") == "bytes" || resp.StatusCode == http.StatusPartialContent,
		ContentType:  resp.Header.Get("Content-Type"),
		Filename:     getFilenameFromHeader(resp.Header),
	}
}

type FileInfo struct {
	Size         int64
	AcceptRanges bool
	ContentType  string
	Filename     string
}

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

func (d *Downloader) downloadPieces(ctx context.Context, url string, f *os.File, _ []PieceState, threads int, totalSize int64, onProgress func(int64, int64)) (int64, error) {
	var mu sync.Mutex
	var firstErr error
	totalDownloaded := int64(0)
	minPieceSize := int64(64 * 1024)
	initialPieces := threads * 2

	if onProgress != nil && totalSize > 0 {
		onProgress(0, totalSize)
	}

	pieceSize := totalSize / int64(initialPieces)
	if pieceSize < minPieceSize {
		pieceSize = minPieceSize
	}

	pending := d.calculatePieces(totalSize, pieceSize)
	nextIndex := len(pending)
	for i := range pending {
		pending[i].Index = i
	}

	errs := make(chan error, threads)
	done := make(chan struct{}, threads*3)

	var activeCount int

	splitLargestPending := func() {
		if len(pending) == 0 {
			return
		}
		largestIdx := -1
		largestSize := int64(0)
		for i, p := range pending {
			sz := p.End - p.Start + 1
			if sz > largestSize {
				largestSize = sz
				largestIdx = i
			}
		}
		if largestIdx < 0 || largestSize < minPieceSize*2 {
			return
		}
		p := pending[largestIdx]
		mid := p.Start + largestSize/2
		pending = append(pending, PieceState{
			Index:   nextIndex,
			Start:   mid + 1,
			End:     p.End,
			Current: mid + 1,
			Done:    false,
		})
		nextIndex++
		p.End = mid
		pending[largestIdx] = p
	}

	startOne := func(p PieceState) {
		go func() {
			piece := p

			_, err := d.downloadPiece(ctx, url, f, &piece, func(n int64) {
				mu.Lock()
				totalDownloaded += n
				if totalDownloaded > totalSize {
					totalDownloaded = totalSize
				}
				if onProgress != nil {
					onProgress(totalDownloaded, totalSize)
				}
				mu.Unlock()
			})
			if err != nil {
				if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
					select {
					case errs <- err:
					default:
					}
				}
				done <- struct{}{}
				return
			}
			done <- struct{}{}
		}()
	}

	toStart := threads
	if toStart > len(pending) {
		toStart = len(pending)
	}

	activeCount = toStart
	for i := 0; i < toStart; i++ {
		startOne(pending[0])
		pending = pending[1:]
	}

	for {
		select {
		case <-ctx.Done():
			return totalDownloaded, ctx.Err()
		case <-done:
			mu.Lock()
			activeCount--

			if activeCount < threads && len(pending) > 0 {
				splitLargestPending()
			}

			if len(pending) > 0 {
				p := pending[0]
				startOne(p)
				pending = pending[1:]
				activeCount++
			}

			allDone := len(pending) == 0 && activeCount == 0
			firstErrVal := firstErr
			mu.Unlock()

			if allDone {
				goto finish
			}
			if firstErrVal != nil && activeCount == 0 {
				return totalDownloaded, firstErrVal
			}
		case err := <-errs:
			mu.Lock()
			if firstErr == nil {
				firstErr = err
			}
			ac := activeCount
			mu.Unlock()
			if ac == 0 {
				return totalDownloaded, firstErr
			}
		}
	}

finish:
	mu.Lock()
	if totalDownloaded > totalSize {
		totalDownloaded = totalSize
	}
	if onProgress != nil {
		onProgress(totalDownloaded, totalSize)
	}
	mu.Unlock()

	if firstErr != nil {
		return totalDownloaded, firstErr
	}

	return totalSize, nil
}

const partMaxTries = 10
const retryDelay = 1 * time.Second

func isRetryableError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	return true
}

func (d *Downloader) downloadPiece(ctx context.Context, url string, f *os.File, piece *PieceState, onChunk func(int64)) (int64, error) {
	var lastErr error
	for attempt := 0; attempt <= partMaxTries; attempt++ {
		if attempt > 0 {
			d.logger.Warn("retrying piece",
				zap.Int("index", piece.Index),
				zap.Int("attempt", attempt),
				zap.Int64("current", piece.Current),
			)
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-time.After(retryDelay):
			}
		}

		n, err := d.downloadPieceOnce(ctx, url, f, piece, onChunk)
		if err == nil {
			return n, nil
		}
		if !isRetryableError(err) {
			return n, err
		}
		lastErr = err
		d.logger.Error("piece download failed",
			zap.Int("index", piece.Index),
			zap.Int("attempt", attempt),
			zap.Error(err),
		)
	}
	return 0, fmt.Errorf("piece download failed after %d retries: %w", partMaxTries, lastErr)
}

const idleTimeout = 30 * time.Second

func (d *Downloader) downloadPieceOnce(ctx context.Context, url string, f *os.File, piece *PieceState, onChunk func(int64)) (int64, error) {
	if piece.Done {
		d.logger.Debug("piece already done, skipping", zap.Int("index", piece.Index))
		return piece.End - piece.Start + 1, nil
	}

	d.logger.Debug("downloading piece", zap.Int("index", piece.Index), zap.Int64("start", piece.Start), zap.Int64("end", piece.End), zap.Int64("current", piece.Current))

	pieceCtx, pieceCancel := context.WithCancel(ctx)
	defer pieceCancel()

	req, err := http.NewRequestWithContext(pieceCtx, http.MethodGet, url, nil)
	if err != nil {
		d.logger.Error("failed to create request for piece", zap.Int("index", piece.Index), zap.Error(err))
		return 0, err
	}

	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", piece.Current, piece.End))

	resp, err := d.client.Do(req)
	if err != nil {
		d.logger.Error("failed to execute request for piece", zap.Int("index", piece.Index), zap.Error(err))
		return 0, err
	}
	defer resp.Body.Close()

	d.logger.Debug("piece response received", zap.Int("index", piece.Index), zap.Int("status_code", resp.StatusCode))

	if resp.StatusCode != http.StatusPartialContent {
		d.logger.Error("unexpected status code for piece", zap.Int("index", piece.Index), zap.Int("status_code", resp.StatusCode))
		return 0, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	expectedLen := piece.End - piece.Current + 1
	cr := resp.Header.Get("Content-Range")
	if cr != "" {
		parts := strings.Split(cr, "/")
		if len(parts) == 2 {
			actualEnd, parseErr := parseContentRangeEnd(cr)
			if parseErr == nil && actualEnd >= 0 {
				if actualEnd < piece.End {
					piece.End = actualEnd
				}
			}
		}
	}
	actualLen := resp.ContentLength
	if actualLen > 0 && expectedLen > 0 && actualLen != expectedLen {
		d.logger.Warn("piece response length mismatch",
			zap.Int("index", piece.Index),
			zap.Int64("expected", expectedLen),
			zap.Int64("actual", actualLen),
		)
	}

	idleTimer := time.AfterFunc(idleTimeout, func() {
		d.logger.Warn("piece download idle timeout, canceling",
			zap.Int("index", piece.Index),
			zap.Duration("timeout", idleTimeout),
		)
		pieceCancel()
	})
	defer idleTimer.Stop()

	buf := make([]byte, d.config.BufferSize)
	downloaded := int64(0)
	writePos := piece.Current

	for {
		select {
		case <-pieceCtx.Done():
			if errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return downloaded, ctx.Err()
			}
			return downloaded, ErrIdleTimeout
		default:
		}

		n, err := resp.Body.Read(buf)
		if n > 0 {
			idleTimer.Reset(idleTimeout)
			if _, writeErr := f.WriteAt(buf[:n], writePos); writeErr != nil {
				return downloaded, fmt.Errorf("write file: %w", writeErr)
			}
			downloaded += int64(n)
			writePos += int64(n)
			piece.Current += int64(n)
			if onChunk != nil {
				onChunk(int64(n))
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return downloaded, err
		}
	}

	piece.Done = true

	return downloaded, nil
}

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

func getFilenameFromHeader(header http.Header) string {
	return utils.FilenameFromHeader(header)
}

func parseContentRangeEnd(cr string) (int64, error) {
	cr = strings.TrimPrefix(cr, "bytes ")
	parts := strings.SplitN(cr, "-", 2)
	if len(parts) < 2 {
		return -1, fmt.Errorf("invalid Content-Range: %s", cr)
	}
	endStr := strings.SplitN(parts[1], "/", 2)[0]
	return strconv.ParseInt(endStr, 10, 64)
}