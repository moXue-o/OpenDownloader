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
	ErrNoResumeInfo      = errors.New("no resume info")
	ErrResumeInfoCorrupt = errors.New("resume info corrupt")
)

type ResumeManager struct {
	tempDir string
	mu      sync.RWMutex
}

func NewResumeManager(tempDir string) *ResumeManager {
	return &ResumeManager{
		tempDir: tempDir,
	}
}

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

func (rm *ResumeManager) SaveResumeInfo(taskID uint, url string, info *ResumeInfo) error {
	key := rm.makeKey(taskID, url)
	infoFile := filepath.Join(rm.tempDir, key+".json")

	data, err := json.Marshal(info)
	if err != nil {
		return err
	}

	return os.WriteFile(infoFile, data, 0644)
}

func (rm *ResumeManager) DeleteResumeInfo(taskID uint, url string) error {
	key := rm.makeKey(taskID, url)
	infoFile := filepath.Join(rm.tempDir, key+".json")

	return os.Remove(infoFile)
}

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

func (rm *ResumeManager) makeKey(taskID uint, url string) string {
	return fmt.Sprintf("task.%d", taskID)
}