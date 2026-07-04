package database

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"opendownloader/pkg/types"
)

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

func (db *DB) SaveTask(task *types.Task) error {
	t := FromTask(task)
	if err := db.DB.Create(t).Error; err != nil {
		return err
	}
	task.ID = t.ID
	return nil
}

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

func (db *DB) UpdateTask(task *types.Task) error {
	return db.DB.Save(FromTask(task)).Error
}

func (db *DB) UpdateTaskStatus(id uint, status types.TaskStatus) error {
	return db.DB.Model(&Task{}).Where("id = ?", id).Update("status", status.String()).Error
}

func (db *DB) UpdateTaskProgress(id uint, downloaded, total int64, progress int) error {
	return db.DB.Model(&Task{}).Where("id = ?", id).Updates(map[string]interface{}{
		"downloaded": downloaded,
		"size":       total,
		"progress":   progress,
	}).Error
}

func (db *DB) DeleteTask(id uint) error {
	return db.DB.Delete(&Task{}, id).Error
}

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

// TrimTasks 保留最新的 limit 条任务，删除更早的记录，返回被删除的 ID
func (db *DB) TrimTasks(limit int) ([]uint, error) {
	var count int64
	if err := db.DB.Model(&Task{}).Count(&count).Error; err != nil {
		return nil, err
	}
	if count <= int64(limit) {
		return nil, nil
	}

	var oldTasks []Task
	if err := db.DB.Order("created_at DESC").Offset(limit).Find(&oldTasks).Error; err != nil {
		return nil, err
	}

	var ids []uint
	for _, t := range oldTasks {
		ids = append(ids, t.ID)
	}

	if err := db.DB.Where("id IN ?", ids).Delete(&Task{}).Error; err != nil {
		return nil, err
	}

	return ids, nil
}