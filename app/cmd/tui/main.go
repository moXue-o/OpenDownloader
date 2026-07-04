package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/bubbletea"
	"opendownloader/internal/apiclient"
	"opendownloader/internal/config"
	"opendownloader/pkg/utils"
)

var (
	version   = "dev"
	buildTime = ""
)

type taskItem struct {
	ID         uint
	URL        string
	FileName   string
	TotalSize  int64
	Downloaded int64
	Status     string
	Progress   int
	Speed      int64
}

type refreshMsg struct {
	tasks []taskItem
}

type model struct {
	client     *apiclient.Client
	cfg        *config.Config
	tasks      []taskItem
	err        error
	width      int
	height     int
	inputMode  bool
	inputURL   string
	cancelMode bool
	cancelID   string
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--daemon" {
		runDaemonMode()
		return
	}

	runTUIMode()
}

func runDaemonMode() {
	cfg, err := config.Load("")
	if err != nil {
		os.Exit(1)
	}
	runDaemon(cfg, nil)
}

func runTUIMode() {
	cfg, err := config.Load("")
	if err != nil {
		fmt.Printf("Failed to load config: %v\n", err)
		os.Exit(1)
	}

	apiPort := cfg.App.APIPort
	if apiPort <= 0 {
		apiPort = 18080
	}

	if !isPortOpen(apiPort) {
		startDaemon()
		for i := 0; i < 50; i++ {
			if isPortOpen(apiPort) {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}

	client := apiclient.NewClient(apiPort)

	tasks, err := client.ListTasks()
	if err != nil {
		fmt.Printf("Failed to connect to daemon: %v\n", err)
		os.Exit(1)
	}

	m := model{
		client: client,
		cfg:    cfg,
		tasks:  toTaskItems(tasks),
	}

	program := tea.NewProgram(m, tea.WithAltScreen())

	if _, err := program.Run(); err != nil {
		fmt.Printf("Program exited with error: %v\n", err)
		os.Exit(1)
	}
}

func isPortOpen(port int) bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 200*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func startDaemon() {
	exePath, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(exePath, "--daemon")
	cmd.Dir = filepath.Dir(exePath)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x01000000 | 0x00000008 | 0x00000200 | 0x08000000,
	}
	if err := cmd.Start(); err == nil {
		cmd.Process.Release()
	}
}

func toTaskItems(tasks []apiclient.Task) []taskItem {
	items := make([]taskItem, len(tasks))
	for i, t := range tasks {
		items[i] = taskItem{
			ID:         t.ID,
			URL:        t.URL,
			FileName:   t.FileName,
			TotalSize:  t.TotalSize,
			Downloaded: t.Downloaded,
			Status:     t.Status,
			Progress:   t.Progress,
			Speed:      t.Speed,
		}
	}
	return items
}

func (m model) Init() tea.Cmd {
	return m.tickRefresh()
}

func (m model) tickRefresh() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(t time.Time) tea.Msg {
		tasks, err := m.client.ListTasks()
		if err != nil {
			return refreshMsg{}
		}
		return refreshMsg{tasks: toTaskItems(tasks)}
	})
}

func statusToChinese(s string) string {
	switch s {
	case "pending":
		return "等待中"
	case "connecting":
		return "连接中"
	case "downloading":
		return "下载中"
	case "paused":
		return "已暂停"
	case "completed":
		return "已完成"
	case "failed":
		return "失败"
	case "canceled":
		return "已取消"
	default:
		return "未知"
	}
}

func formatSpeed(speed int64) string {
	if speed <= 0 {
		return ""
	}
	if speed < 1024 {
		return fmt.Sprintf("%d B/s", speed)
	}
	if speed < 1024*1024 {
		return fmt.Sprintf("%.1f KB/s", float64(speed)/1024)
	}
	return fmt.Sprintf("%.2f MB/s", float64(speed)/(1024*1024))
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case refreshMsg:
		m.tasks = msg.tasks
		return m, m.tickRefresh()
	case tea.KeyMsg:
		if m.inputMode {
			switch msg.String() {
			case "enter":
				m.inputURL = strings.TrimSpace(m.inputURL)
				if m.inputURL != "" {
					filename := utils.FilenameFromURL(m.inputURL)
					if filename == "" {
						filename = "download"
					}
					if _, err := m.client.AddTask(m.inputURL, filename); err != nil {
						m.err = err
					} else {
						m.err = nil
						tasks, _ := m.client.ListTasks()
						m.tasks = toTaskItems(tasks)
					}
				}
				m.inputMode = false
				m.inputURL = ""
			case "esc":
				m.inputMode = false
				m.inputURL = ""
			case "backspace":
				if len(m.inputURL) > 0 {
					m.inputURL = m.inputURL[:len(m.inputURL)-1]
				}
			default:
				if msg.Type == tea.KeyRunes {
					for _, r := range msg.Runes {
						if r >= ' ' {
							m.inputURL += string(r)
						}
					}
				}
			}
		} else if m.cancelMode {
			switch msg.String() {
			case "enter":
				if m.cancelID != "" {
					var id uint
					if _, err := fmt.Sscanf(m.cancelID, "%d", &id); err == nil {
						if err := m.client.CancelTask(id); err != nil {
							m.err = err
						} else {
							m.err = nil
							tasks, _ := m.client.ListTasks()
							m.tasks = toTaskItems(tasks)
						}
					} else {
						m.err = fmt.Errorf("无效的任务ID: %s", m.cancelID)
					}
				}
				m.cancelMode = false
				m.cancelID = ""
			case "esc":
				m.cancelMode = false
				m.cancelID = ""
			case "backspace":
				if len(m.cancelID) > 0 {
					m.cancelID = m.cancelID[:len(m.cancelID)-1]
				}
			default:
				if msg.Type == tea.KeyRunes {
					m.cancelID += string(msg.Runes)
				}
			}
		} else {
			switch msg.String() {
			case "q", "ctrl+c":
				return m, tea.Quit
			case "r":
				tasks, err := m.client.ListTasks()
				if err != nil {
					m.err = err
				} else {
					m.tasks = toTaskItems(tasks)
					m.err = nil
				}
			case "a":
				m.inputMode = true
				m.inputURL = ""
			case "c":
				m.cancelMode = true
				m.cancelID = ""
			}
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	}

	return m, nil
}

func (m model) View() string {
	s := fmt.Sprintf("OpenDownloader v%s\n\n", version)

	if m.err != nil {
		s += fmt.Sprintf("错误: %v\n", m.err)
	}

	s += "任务列表:\n"
	if len(m.tasks) == 0 {
		s += "  暂无任务\n"
	} else {
		for _, task := range m.tasks {
			speedStr := ""
			if task.Status == "downloading" {
				if task.Speed > 0 {
					speedStr = " " + formatSpeed(task.Speed)
				}
			}
			if task.Status == "connecting" {
				s += fmt.Sprintf("  [%d] %s - %s (连接中)%s\n",
					task.ID,
					task.URL,
					statusToChinese(task.Status),
					speedStr,
				)
			} else {
				s += fmt.Sprintf("  [%d] %s - %s (%d%%)%s\n",
					task.ID,
					task.URL,
					statusToChinese(task.Status),
					task.Progress,
					speedStr,
				)
			}
		}
	}

	if m.inputMode {
		s += fmt.Sprintf("\n输入下载 URL: %s█\n", m.inputURL)
		s += "按 Enter 确认, Esc 取消"
	} else if m.cancelMode {
		s += fmt.Sprintf("\n取消模式 - 输入要取消的任务ID: %s█\n", m.cancelID)
		s += "按 Enter 确认, Esc 退出"
	} else {
		s += "\n按 'a' 添加任务, 'c' 取消任务, 'r' 刷新, 'q' 退出"
	}

	return s
}
