package config

import (
	"time"
)

type Config struct {
	App      AppConfig      `mapstructure:"app"`
	Download DownloadConfig `mapstructure:"download"`
	TUI      TUIConfig      `mapstructure:"tui"`
	Chrome   ChromeConfig   `mapstructure:"chrome"`
	Log      LogConfig      `mapstructure:"log"`
	Database DatabaseConfig `mapstructure:"database"`
}

type AppConfig struct {
	Name    string `mapstructure:"name"`
	Version string `mapstructure:"version"`
	DataDir string `mapstructure:"data_dir"`
	APIPort int    `mapstructure:"api_port"`
}

type DownloadConfig struct {
	MaxConcurrent    int           `mapstructure:"max_concurrent"`
	MaxWorkers       int           `mapstructure:"max_workers"`
	BufferSize       int           `mapstructure:"buffer_size"`
	TempDir          string        `mapstructure:"temp_dir"`
	DownloadDir      string        `mapstructure:"download_dir"`
	MaxSpeed         int64         `mapstructure:"max_speed"`
	ConnectTimeout   time.Duration `mapstructure:"connect_timeout"`
	ReadTimeout      time.Duration `mapstructure:"read_timeout"`
	MaxRetries       int           `mapstructure:"max_retries"`
	FollowRedirect   bool          `mapstructure:"follow_redirect"`
}

type TUIConfig struct {
	Theme      string        `mapstructure:"theme"`
	RefreshRate time.Duration `mapstructure:"refresh_rate"`
}

type ChromeConfig struct {
	Enabled       bool   `mapstructure:"enabled"`
	NativeHost    string `mapstructure:"native_host"`
	AutoIntercept bool   `mapstructure:"auto_intercept"`
}

type LogConfig struct {
	Level      string `mapstructure:"level"`
	Format     string `mapstructure:"format"`
	Output     string `mapstructure:"output"`
	MaxSize    int64  `mapstructure:"max_size"`
	MaxBackups int    `mapstructure:"max_backups"`
	MaxAge     int    `mapstructure:"max_age"`
}

type DatabaseConfig struct {
	Type string `mapstructure:"type"`
	Path string `mapstructure:"path"`
}