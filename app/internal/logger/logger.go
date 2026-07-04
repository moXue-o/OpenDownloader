package logger

import (
	"os"
	"path/filepath"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

type Logger struct {
	*zap.Logger
}

type Config struct {
	Level      string
	Format     string
	Output     string
	MaxSize    int
	MaxBackups int
	MaxAge     int
}

var DefaultConfig = Config{
	Level:      "info",
	Format:     "json",
	Output:     "./logs/opendownloader.log",
	MaxSize:    100,
	MaxBackups: 5,
	MaxAge:     30,
}

func New(cfg Config) (*Logger, error) {
	if cfg.Level == "" {
		cfg.Level = DefaultConfig.Level
	}
	if cfg.Format == "" {
		cfg.Format = DefaultConfig.Format
	}
	if cfg.Output == "" {
		cfg.Output = DefaultConfig.Output
	}

	level := parseLevel(cfg.Level)

	var encoder zapcore.Encoder
	var encoderConfig zapcore.EncoderConfig

	if cfg.Format == "console" {
		encoderConfig = zap.NewDevelopmentEncoderConfig()
		encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
		encoder = zapcore.NewConsoleEncoder(encoderConfig)
	} else {
		encoderConfig = zap.NewProductionEncoderConfig()
		encoderConfig.TimeKey = "time"
		encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	}

	var writeSyncer zapcore.WriteSyncer

	if cfg.Output == "stdout" {
		writeSyncer = zapcore.AddSync(os.Stdout)
	} else if cfg.Output == "stderr" {
		writeSyncer = zapcore.AddSync(os.Stderr)
	} else {
		dir := filepath.Dir(cfg.Output)
		if dir != "" && dir != "." {
			os.MkdirAll(dir, 0755)
		}
		if _, err := os.Stat(cfg.Output); os.IsNotExist(err) {
			f, _ := os.Create(cfg.Output)
			if f != nil {
				f.Close()
			}
		}
		writer := &lumberjack.Logger{
			Filename:   cfg.Output,
			MaxSize:    cfg.MaxSize,
			MaxBackups: cfg.MaxBackups,
			MaxAge:     cfg.MaxAge,
			Compress:   true,
		}
		writeSyncer = zapcore.AddSync(writer)
	}

	core := zapcore.NewCore(
		encoder,
		writeSyncer,
		level,
	)

	zapLogger := zap.New(core, zap.AddCaller(), zap.AddCallerSkip(1))

	return &Logger{Logger: zapLogger}, nil
}

func parseLevel(level string) zapcore.Level {
	switch level {
	case "debug":
		return zapcore.DebugLevel
	case "info":
		return zapcore.InfoLevel
	case "warn":
		return zapcore.WarnLevel
	case "error":
		return zapcore.ErrorLevel
	default:
		return zapcore.InfoLevel
	}
}

func (l *Logger) Sync() error {
	return l.Logger.Sync()
}