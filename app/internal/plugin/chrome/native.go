package chrome

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
)

type Host struct {
	handler MessageHandler
	running bool
	mu      sync.Mutex
}

type MessageHandler interface {
	HandleDownload(req *DownloadRequest) (*DownloadResponse, error)
	HandleGetTasks(req *TasksRequest) (*TasksResponse, error)
	HandlePauseTask(req *PauseRequest) (*PauseResponse, error)
	HandleResumeTask(req *ResumeRequest) (*ResumeResponse, error)
	HandleCancelTask(req *CancelRequest) (*CancelResponse, error)
}

func NewHost(handler MessageHandler) *Host {
	return &Host{
		handler: handler,
		running: true,
	}
}

func (h *Host) Run() error {
	reader := bufio.NewReader(os.Stdin)
	writer := bufio.NewWriter(os.Stdout)

	for {
		h.mu.Lock()
		running := h.running
		h.mu.Unlock()
		if !running {
			return nil
		}

		lengthBuf := make([]byte, 4)
		_, err := io.ReadFull(reader, lengthBuf)
		if err != nil {
			return err
		}

		length := int(lengthBuf[0]) | int(lengthBuf[1])<<8 |
			int(lengthBuf[2])<<16 | int(lengthBuf[3])<<24

		if length <= 0 || length > 10*1024*1024 {
			return fmt.Errorf("invalid message length: %d", length)
		}

		messageBuf := make([]byte, length)
		_, err = io.ReadFull(reader, messageBuf)
		if err != nil {
			return err
		}

		var message Message
		if err := json.Unmarshal(messageBuf, &message); err != nil {
			continue
		}

		response := h.processMessage(&message)

		responseBuf, err := json.Marshal(response)
		if err != nil {
			continue
		}

		responseLength := len(responseBuf)
		responseHeader := []byte{
			byte(responseLength),
			byte(responseLength >> 8),
			byte(responseLength >> 16),
			byte(responseLength >> 24),
		}

		if _, err := writer.Write(responseHeader); err != nil {
			return err
		}

		if _, err := writer.Write(responseBuf); err != nil {
			return err
		}

		writer.Flush()
	}
}

func (h *Host) processMessage(msg *Message) *Response {
	switch msg.Type {
	case "download", "add_task":
		req := &DownloadRequest{}
		if data, ok := msg.Data.(map[string]interface{}); ok {
			if url, ok := data["url"].(string); ok {
				req.URL = url
			}
			if filename, ok := data["filename"].(string); ok {
				req.Filename = filename
			}
			if threads, ok := data["threads"].(float64); ok {
				req.Threads = int(threads)
			}
		}

		resp, err := h.handler.HandleDownload(req)
		if err != nil {
			return &Response{
				Success: false,
				Message: err.Error(),
			}
		}

		return &Response{
			Success: true,
			Type:    "response",
			Data:    resp,
		}

	case "get_tasks":
		resp, err := h.handler.HandleGetTasks(&TasksRequest{})
		if err != nil {
			return &Response{
				Success: false,
				Message: err.Error(),
			}
		}

		return &Response{
			Success: true,
			Type:    "response",
			Data:    resp,
		}

	case "pause":
		req := &PauseRequest{}
		if data, ok := msg.Data.(map[string]interface{}); ok {
			if taskID, ok := data["task_id"].(float64); ok {
				req.TaskID = uint(taskID)
			}
		}

		_, err := h.handler.HandlePauseTask(req)
		if err != nil {
			return &Response{
				Success: false,
				Message: err.Error(),
			}
		}

		return &Response{
			Success: true,
			Type:    "response",
		}

	case "resume":
		req := &ResumeRequest{}
		if data, ok := msg.Data.(map[string]interface{}); ok {
			if taskID, ok := data["task_id"].(float64); ok {
				req.TaskID = uint(taskID)
			}
		}

		_, err := h.handler.HandleResumeTask(req)
		if err != nil {
			return &Response{
				Success: false,
				Message: err.Error(),
			}
		}

		return &Response{
			Success: true,
			Type:    "response",
		}

	case "cancel", "cancel_task":
		req := &CancelRequest{}
		if data, ok := msg.Data.(map[string]interface{}); ok {
			if taskID, ok := data["task_id"].(float64); ok {
				req.TaskID = uint(taskID)
			}
			if taskID, ok := data["taskId"].(float64); ok {
				req.TaskID = uint(taskID)
			}
		}

		_, err := h.handler.HandleCancelTask(req)
		if err != nil {
			return &Response{
				Success: false,
				Message: err.Error(),
			}
		}

		return &Response{
			Success: true,
			Type:    "response",
		}

	default:
		return &Response{
			Success: false,
			Message: fmt.Sprintf("unknown message type: %s", msg.Type),
		}
	}
}