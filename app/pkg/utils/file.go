package utils

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FileExists 检查文件或目录是否存在
func FileExists(path string) bool {
	_, err := os.Stat(path)
	return !os.IsNotExist(err)
}

// EnsureDir 确保目录存在，不存在则创建
func EnsureDir(path string) error {
	if err := os.MkdirAll(path, 0755); err != nil {
		return fmt.Errorf("create dir %s: %w", path, err)
	}
	return nil
}

// SafeFilename 从 URL 或字符串中提取安全的文件名
func SafeFilename(name string) string {
	name = filepath.Base(name)
	name = strings.TrimSpace(name)

	invalid := []string{"<", ">", ":", "\"", "/", "\\", "|", "?", "*"}
	for _, ch := range invalid {
		name = strings.ReplaceAll(name, ch, "_")
	}

	if name == "" || name == "." || name == ".." {
		name = "download"
	}

	return name
}

// FormatBytes 将字节数格式化为人类可读的字符串
func FormatBytes(bytes int64) string {
	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
		TB = 1024 * GB
	)

	switch {
	case bytes >= TB:
		return fmt.Sprintf("%.2f TB", float64(bytes)/TB)
	case bytes >= GB:
		return fmt.Sprintf("%.2f GB", float64(bytes)/GB)
	case bytes >= MB:
		return fmt.Sprintf("%.2f MB", float64(bytes)/MB)
	case bytes >= KB:
		return fmt.Sprintf("%.2f KB", float64(bytes)/KB)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

// FormatSpeed 格式化速度
func FormatSpeed(bytesPerSecond int64) string {
	if bytesPerSecond < 0 {
		return "0 B/s"
	}
	return FormatBytes(bytesPerSecond) + "/s"
}

// FileSize 获取文件大小，文件不存在返回 0
func FileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}
