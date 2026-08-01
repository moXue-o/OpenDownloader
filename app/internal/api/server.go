package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"go.uber.org/zap"
	"opendownloader/internal/core"
	"opendownloader/internal/logger"
	"opendownloader/internal/notify"
	"opendownloader/pkg/types"
	"opendownloader/pkg/utils"
)

type Server struct {
	scheduler *core.Scheduler
	log       *logger.Logger
	httpSrv   *http.Server
	addr      string
}

type TaskResponse struct {
	ID          uint   `json:"id"`
	URL         string `json:"url"`
	FileName    string `json:"file_name"`
	SavePath    string `json:"save_path"`
	TotalSize   int64  `json:"total_size"`
	Downloaded  int64  `json:"downloaded"`
	Status      string `json:"status"`
	Progress    int    `json:"progress"`
	Speed       int64  `json:"speed"`
	CreatedAt   string `json:"created_at"`
	CompletedAt string `json:"completed_at,omitempty"`
}

func NewServer(scheduler *core.Scheduler, log *logger.Logger, port int) *Server {
	s := &Server{
		scheduler: scheduler,
		log:       log,
		addr:      fmt.Sprintf("127.0.0.1:%d", port),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/add_task", s.handleAddTask)
	mux.HandleFunc("/api/tasks", s.handleListTasks)
	mux.HandleFunc("/api/task/", s.handleTaskDetail)
	mux.HandleFunc("/api/cancel", s.handleCancel)
	mux.HandleFunc("/api/pause", s.handlePause)
	mux.HandleFunc("/api/resume", s.handleResume)
	s.httpSrv = &http.Server{
		Addr:         s.addr,
		Handler:      corsMiddleware(mux),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}
	return s
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) Start() error {
	s.log.Info("HTTP API server listening", zap.String("addr", s.addr))
	go func() {
		if err := s.httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			s.log.Error("HTTP server error", zap.Error(err))
		}
	}()
	return nil
}

func (s *Server) Stop() error {
	return s.httpSrv.Close()
}

type addTaskRequest struct {
	URL      string `json:"url"`
	FileName string `json:"file_name"`
	SavePath string `json:"save_path"`
	Source   string `json:"source"`
}

func (s *Server) handleAddTask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req addTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.URL == "" {
		http.Error(w, "url is required", http.StatusBadRequest)
		return
	}
	if !utils.IsValidURL(req.URL) {
		http.Error(w, "invalid url: must be a valid http/https link", http.StatusBadRequest)
		return
	}
	filename := req.FileName
	if filename == "" {
		filename = utils.FilenameFromURL(req.URL)
		if filename == "" {
			filename = "download"
		}
	}
	task := &types.Task{
		URL:         req.URL,
		Filename:    filename,
		DisplayName: filename,
		Status:      types.StatusConnecting,
		Threads:     16,
	}
	if err := s.scheduler.Submit(task); err != nil {
		http.Error(w, "submit failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if req.Source != "tui" {
		notify.NotifyTaskCreated(filename)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"task_id": task.ID,
	})
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	tasks, err := s.scheduler.ListTasks()
	if err != nil {
		http.Error(w, "list failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	resp := make([]TaskResponse, 0, len(tasks))
	for _, t := range tasks {
		resp = append(resp, taskToResponse(t))
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"tasks":   resp,
	})
}

func (s *Server) handleTaskDetail(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Path[len("/api/task/"):]
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "invalid task id", http.StatusBadRequest)
		return
	}
	task, err := s.scheduler.GetStatus(uint(id))
	if err != nil {
		http.Error(w, "not found: "+err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"task":    taskToResponse(task),
	})
}

type idRequest struct {
	ID uint `json:"id"`
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req idRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if err := s.scheduler.Cancel(req.ID); err != nil {
		http.Error(w, "cancel failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"success": true})
}

func (s *Server) handlePause(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req idRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if err := s.scheduler.Pause(req.ID); err != nil {
		http.Error(w, "pause failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"success": true})
}

func (s *Server) handleResume(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req idRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if err := s.scheduler.Resume(req.ID); err != nil {
		http.Error(w, "resume failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"success": true})
}

func taskToResponse(t *types.Task) TaskResponse {
	progress := 0
	if t.Size > 0 {
		progress = int(t.Downloaded * 100 / t.Size)
		if progress > 100 {
			progress = 100
		}
	}
	resp := TaskResponse{
		ID:         t.ID,
		URL:        t.URL,
		FileName:   t.Filename,
		SavePath:   t.FilePath,
		TotalSize:  t.Size,
		Downloaded: t.Downloaded,
		Status:     t.Status.String(),
		Progress:   progress,
		Speed:      t.Speed,
		CreatedAt:  t.CreatedAt.Format("2006-01-02 15:04:05"),
	}
	if t.CompletedAt != nil && !t.CompletedAt.IsZero() {
		resp.CompletedAt = t.CompletedAt.Format("2006-01-02 15:04:05")
	}
	return resp
}
