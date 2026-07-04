package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/spf13/viper"
)

func Load(configPath string) (*Config, error) {
	v := viper.New()

	setDefaults(v)

	if configPath != "" {
		v.SetConfigFile(configPath)
	} else {
		v.SetConfigName("config")
		v.SetConfigType("yaml")
		v.AddConfigPath(".")
		v.AddConfigPath("./configs")

		// 从可执行文件所在目录向上查找 configs 目录
		if execPath, err := os.Executable(); err == nil {
			execDir := filepath.Dir(execPath)
			v.AddConfigPath(execDir)
			v.AddConfigPath(filepath.Join(execDir, "configs"))
			// 向上查找 3 级目录
			for i := 0; i < 3; i++ {
				execDir = filepath.Dir(execDir)
				v.AddConfigPath(filepath.Join(execDir, "configs"))
			}
		}

		// 开发环境：从当前源文件位置向上查找
		if _, file, _, ok := runtime.Caller(0); ok {
			srcDir := filepath.Dir(file)
			for i := 0; i < 3; i++ {
				srcDir = filepath.Dir(srcDir)
				v.AddConfigPath(filepath.Join(srcDir, "configs"))
			}
		}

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
	v.SetDefault("log.format", "console")
	v.SetDefault("log.output", "./logs/opendownloader.log")
	v.SetDefault("log.max_size", 100)
	v.SetDefault("log.max_backups", 5)
	v.SetDefault("log.max_age", 30)

	v.SetDefault("database.type", "sqlite")
	v.SetDefault("database.path", filepath.Join(homeDir, ".opendownloader", "data.db"))
}

func validate(cfg *Config) error {
	if cfg.Download.MaxConcurrent <= 0 {
		return fmt.Errorf("download.max_concurrent must be > 0")
	}

	if cfg.Download.MaxWorkers <= 0 {
		return fmt.Errorf("download.max_workers must be > 0")
	}

	return nil
}