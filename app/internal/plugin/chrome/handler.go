package chrome

import (
	"fmt"
	"net/url"
	"path"

	"opendownloader/internal/core"
	"opendownloader/pkg/types"
	"opendownloader/pkg/utils"
)

// SchedulerHandler 将 Scheduler 适配为 Native Messaging 的 MessageHandler
type SchedulerHandler struct {
	scheduler   *core.Scheduler
	downloadDir string
}

func NewSchedulerHandler(scheduler *core.Scheduler, downloadDir string) *SchedulerHandler {
	return &SchedulerHandler{
		scheduler:   scheduler,
		downloadDir: downloadDir,
	}
}

func (h *SchedulerHandler) HandleDownload(req *DownloadRequest) (*DownloadResponse, error) {
	if req.URL == "" {
		return nil, fmt.Errorf("url is required")
	}

	threads := req.Threads
	if threads <= 0 {
		threads = 8
	}

	filename := req.Filename
	if filename == "" {
		filename = filenameFromURL(req.URL)
	}

	task := &types.Task{
		URL:         req.URL,
		Filename:    filename,
		DisplayName: filename,
		Status:      types.StatusPending,
		Threads:     threads,
	}

	if err := h.scheduler.Submit(task); err != nil {
		return nil, fmt.Errorf("submit task: %w", err)
	}

	return &DownloadResponse{TaskID: task.ID}, nil
}

func (h *SchedulerHandler) HandleGetTasks(req *TasksRequest) (*TasksResponse, error) {
	tasks, err := h.scheduler.ListTasks()
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}

	var infos []*TaskInfo
	for _, t := range tasks {
		infos = append(infos, &TaskInfo{
			ID:         t.ID,
			Filename:   t.Filename,
			Size:       t.Size,
			Downloaded: t.Downloaded,
			Progress:   t.Progress,
			Speed:      t.Speed,
			Status:     t.Status.String(),
		})
	}

	return &TasksResponse{Tasks: infos}, nil
}

func (h *SchedulerHandler) HandlePauseTask(req *PauseRequest) (*PauseResponse, error) {
	if err := h.scheduler.Pause(req.TaskID); err != nil {
		return nil, fmt.Errorf("pause task %d: %w", req.TaskID, err)
	}
	return &PauseResponse{}, nil
}

func (h *SchedulerHandler) HandleResumeTask(req *ResumeRequest) (*ResumeResponse, error) {
	if err := h.scheduler.Resume(req.TaskID); err != nil {
		return nil, fmt.Errorf("resume task %d: %w", req.TaskID, err)
	}
	return &ResumeResponse{}, nil
}

func (h *SchedulerHandler) HandleCancelTask(req *CancelRequest) (*CancelResponse, error) {
	if err := h.scheduler.Cancel(req.TaskID); err != nil {
		return nil, fmt.Errorf("cancel task %d: %w", req.TaskID, err)
	}
	return &CancelResponse{}, nil
}

// filenameFromURL 从 URL 中提取文件名
func filenameFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return utils.SafeFilename(rawURL)
	}
	name := path.Base(u.Path)
	if name == "/" || name == "." || name == "" {
		return "download"
	}
	return utils.SafeFilename(name)
}
