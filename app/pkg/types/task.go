package types

import "time"

type TaskStatus int

const (
	StatusPending TaskStatus = iota
	StatusDownloading
	StatusPaused
	StatusCompleted
	StatusFailed
	StatusCanceled
	StatusConnecting
	StatusConnectionError
)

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
	case StatusConnecting:
		return "connecting"
	case StatusConnectionError:
		return "connection_error"
	default:
		return "unknown"
	}
}

func TaskStatusFromString(s string) TaskStatus {
	switch s {
	case "pending", "等待中":
		return StatusPending
	case "downloading", "下载中":
		return StatusDownloading
	case "paused", "已暂停":
		return StatusPaused
	case "completed", "已完成":
		return StatusCompleted
	case "failed", "失败":
		return StatusFailed
	case "canceled", "已取消":
		return StatusCanceled
	case "connecting", "连接中":
		return StatusConnecting
	case "connection_error", "无法连接":
		return StatusConnectionError
	default:
		return StatusPending
	}
}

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