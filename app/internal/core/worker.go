package core

import (
	"context"
	"os"

	"go.uber.org/zap"
	"opendownloader/internal/database"
	"opendownloader/internal/http"
	"opendownloader/internal/logger"
	"opendownloader/pkg/types"
)

type Worker struct {
	id        int
	scheduler *Scheduler
	logger    *logger.Logger
	db        *database.DB
}

func NewWorker(id int, scheduler *Scheduler, db *database.DB, log *logger.Logger) *Worker {
	return &Worker{
		id:        id,
		scheduler: scheduler,
		logger:    log,
		db:        db,
	}
}

func (w *Worker) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case task := <-w.scheduler.taskQueue:
			w.processTask(ctx, task)
		}
	}
}

func (w *Worker) processTask(ctx context.Context, task *types.Task) {
	w.logger.Info("worker processing task",
		zap.Int("worker_id", w.id),
		zap.Uint("task_id", task.ID),
		zap.String("url", task.URL),
	)

	task.Status = types.StatusDownloading
	w.db.UpdateTaskStatus(task.ID, types.StatusDownloading)

	tempDir := w.scheduler.getTempDir(task.ID)
	if err := ensureDir(tempDir); err != nil {
		w.logger.Error("create temp dir failed",
			zap.Uint("task_id", task.ID),
			zap.Error(err),
		)
		task.Status = types.StatusFailed
		task.Error = err.Error()
		w.db.UpdateTask(task)
		return
	}

	resumeInfo := loadResumeInfo(tempDir)

	downloader := http.NewDownloader(http.DefaultConfig, tempDir)

	result, err := downloader.Download(ctx, &http.DownloadTask{
		URL:        task.URL,
		Filename:   w.scheduler.getFilePath(task),
		Threads:    task.Threads,
		ResumeInfo: resumeInfo,
		OnProgress: func(downloaded, total int64) {
			task.Downloaded = downloaded
			task.Size = total
			if total > 0 {
				task.Progress = int(downloaded * 100 / total)
			}
			w.db.UpdateTask(task)
		},
	})

	if err != nil {
		if ctx.Err() != nil {
			task.Status = types.StatusCanceled
			cleanupTempDir(tempDir)
		} else {
			task.Status = types.StatusFailed
			task.Error = err.Error()
			cleanupTempDir(tempDir)
		}
	} else {
		task.Status = types.StatusCompleted
		task.Downloaded = result.Size
		if task.Size <= 0 {
			task.Size = result.Size
		}
		if task.Size > 0 {
			task.Progress = int(task.Downloaded * 100 / task.Size)
		} else {
			task.Progress = 100
		}
		cleanupTempDir(tempDir)
	}

	w.db.UpdateTask(task)

	w.logger.Info("worker finished task",
		zap.Int("worker_id", w.id),
		zap.Uint("task_id", task.ID),
		zap.String("status", task.Status.String()),
	)
}

func (s *Scheduler) getTempDir(taskID uint) string {
	return s.cfg.DownloadDir + "/.temp/task_" + string(rune(taskID))
}

func (s *Scheduler) getFilePath(task *types.Task) string {
	return s.cfg.DownloadDir + "/" + task.Filename
}

func ensureDir(path string) error {
	return os.MkdirAll(path, 0755)
}

func cleanupTempDir(path string) {
	os.RemoveAll(path)
}