package apiclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Task struct {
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

type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(port int) *Client {
	return &Client{
		baseURL: fmt.Sprintf("http://127.0.0.1:%d/api", port),
		http: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

func (c *Client) Ping() bool {
	resp, err := c.http.Get(c.baseURL + "/tasks")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200
}

func (c *Client) ListTasks() ([]Task, error) {
	resp, err := c.http.Get(c.baseURL + "/tasks")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result struct {
		Success bool   `json:"success"`
		Tasks   []Task `json:"tasks"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return result.Tasks, nil
}

func (c *Client) AddTask(url, fileName string) (uint, error) {
	body, _ := json.Marshal(map[string]string{
		"url":       url,
		"file_name": fileName,
		"source":    "tui",
	})
	resp, err := c.http.Post(c.baseURL+"/add_task", "application/json", bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return 0, fmt.Errorf("%s", strings.TrimSpace(string(respBody)))
	}

	var result struct {
		Success bool `json:"success"`
		TaskID  uint `json:"task_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, err
	}
	if !result.Success {
		return 0, fmt.Errorf("add task failed")
	}
	return result.TaskID, nil
}

func (c *Client) CancelTask(id uint) error {
	body, _ := json.Marshal(map[string]uint{"id": id})
	resp, err := c.http.Post(c.baseURL+"/cancel", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}
