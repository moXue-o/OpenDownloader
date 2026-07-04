package chrome

type Message struct {
	Type string      `json:"type"`
	Data interface{} `json:"data,omitempty"`
}

type Response struct {
	Success bool        `json:"success"`
	Type    string      `json:"type,omitempty"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}

type DownloadRequest struct {
	URL      string                 `json:"url"`
	Filename string                 `json:"filename"`
	Threads  int                    `json:"threads"`
	Options  map[string]interface{} `json:"options,omitempty"`
}

type DownloadResponse struct {
	TaskID uint `json:"task_id"`
}

type TasksRequest struct{}

type TasksResponse struct {
	Tasks []*TaskInfo `json:"tasks"`
}

type TaskInfo struct {
	ID         uint   `json:"id"`
	Filename   string `json:"filename"`
	Size       int64  `json:"size"`
	Downloaded int64  `json:"downloaded"`
	Progress   int    `json:"progress"`
	Speed      int64  `json:"speed"`
	Status     string `json:"status"`
}

type PauseRequest struct {
	TaskID uint `json:"task_id"`
}

type PauseResponse struct{}

type ResumeRequest struct {
	TaskID uint `json:"task_id"`
}

type ResumeResponse struct{}

type CancelRequest struct {
	TaskID uint `json:"task_id"`
}

type CancelResponse struct{}