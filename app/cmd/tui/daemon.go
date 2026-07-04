package main

import (
	"os"
	"os/exec"
	"syscall"

	"go.uber.org/zap"
	"opendownloader/internal/api"
	"opendownloader/internal/config"
	"opendownloader/internal/core"
	"opendownloader/internal/database"
	"opendownloader/internal/logger"
	"opendownloader/internal/notify"
	"opendownloader/internal/tray"
)

func runDaemon(cfg *config.Config, _ *logger.Logger) {
	log, err := logger.New(logger.Config{
		Level:      cfg.Log.Level,
		Format:     cfg.Log.Format,
		Output:     cfg.Log.Output,
		MaxSize:    int(cfg.Log.MaxSize),
		MaxBackups: cfg.Log.MaxBackups,
		MaxAge:     cfg.Log.MaxAge,
	})
	if err != nil {
		os.Exit(1)
	}
	defer log.Sync()

	db, err := database.NewDB(database.Config{
		Path: cfg.Database.Path,
	})
	if err != nil {
		log.Error("Failed to connect to database", zap.Error(err))
		os.Exit(1)
	}
	defer db.Close()

	if err := database.Migrate(db.DB); err != nil {
		log.Error("Failed to migrate database", zap.Error(err))
		os.Exit(1)
	}

	scheduler, err := core.NewScheduler(core.Config{
		MaxConcurrent: cfg.Download.MaxConcurrent,
		MaxWorkers:    cfg.Download.MaxWorkers,
		DownloadDir:   cfg.Download.DownloadDir,
	}, db, log)
	if err != nil {
		log.Error("Failed to create scheduler", zap.Error(err))
		os.Exit(1)
	}

	if err := scheduler.Start(); err != nil {
		log.Error("Failed to start scheduler", zap.Error(err))
		os.Exit(1)
	}
	defer scheduler.Stop()

	apiPort := cfg.App.APIPort
	if apiPort <= 0 {
		apiPort = 18080
	}
	apiSrv := api.NewServer(scheduler, log, apiPort)
	if err := apiSrv.Start(); err != nil {
		log.Error("Failed to start API server", zap.Error(err))
		os.Exit(1)
	}
	defer apiSrv.Stop()

	if err := notify.Init(); err != nil {
		log.Error("Failed to init notify", zap.Error(err))
	}
	notify.SetOnActivated(nil)

	exitChan := make(chan struct{})
	t := tray.NewTray(
		func() {
			exePath, _ := os.Executable()
			cmd := exec.Command("cmd", "/c", "start", "", exePath)
			cmd.SysProcAttr = &syscall.SysProcAttr{
				CreationFlags: 0x08000000,
			}
			cmd.Start()
		},
		func() {
			close(exitChan)
		},
	)
	t.Start()

	<-exitChan

	log.Info("daemon shutting down")
}
