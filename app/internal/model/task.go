package model

import (
	"time"

	"opendownloader/pkg/types"
)

type Task struct {
	ID          uint        `json:"id"`
	URL         string      `json:"url"`
	DisplayName string      `json:"display_name"`
	Filename    string      `json:"filename"`
	FilePath    string      `json:"file_path"`
	Size        int64       `json:"size"`
	Downloaded  int64       `json:"downloaded"`
	Progress    int         `json:"progress"`
	Speed       int64       `json:"speed"`
	Status      types.TaskStatus `json:"status"`
	Error       string      `json:"error,omitempty"`
	Threads     int         `json:"threads"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
	CompletedAt *time.Time  `json:"completed_at,omitempty"`
}

func (t *Task) ToTypesTask() *types.Task {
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
		Status:      t.Status,
		Error:       t.Error,
		Threads:     t.Threads,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
		CompletedAt: t.CompletedAt,
	}
}

func FromTypesTask(t *types.Task) *Task {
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
		Status:      t.Status,
		Error:       t.Error,
		Threads:     t.Threads,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
		CompletedAt: t.CompletedAt,
	}
}