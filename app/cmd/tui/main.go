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
	"github.com/charmbracelet/lipgloss"
	"opendownloader/internal/apiclient"
	"opendownloader/internal/config"
	"opendownloader/pkg/utils"
)

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#7DD3FC")).
			Background(lipgloss.Color("#0F172A")).
			Padding(0, 2).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#334155"))

	subtitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#94A3B8")).
			Italic(true)

	normalTaskStyle = lipgloss.NewStyle().
				PaddingLeft(2)

	activeTaskStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FBBF24")).
			PaddingLeft(2)

	completedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#34D399")).
			PaddingLeft(2)

	failedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#F87171")).
			PaddingLeft(2)

	canceledStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#94A3B8")).
			PaddingLeft(2)

	pendingStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#60A5FA")).
			PaddingLeft(2)

	hintStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#64748B")).
			Italic(true)

	errStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#F87171")).
			Bold(true)

	inputPromptStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#FBBF24")).
				Bold(true)

	emptyStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#64748B")).
			Italic(true).
			PaddingLeft(2)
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
	if m.inputMode || m.cancelMode {
		return nil
	}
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
	case "connection_error":
		return "无法连接"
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

func formatSize(size int64) string {
	if size <= 0 {
		return ""
	}
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	if size < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(size)/1024)
	}
	if size < 1024*1024*1024 {
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	}
	return fmt.Sprintf("%.2f GB", float64(size)/(1024*1024*1024))
}

func progressBar(progress int, width int) string {
	if progress < 0 {
		progress = 0
	}
	if progress > 100 {
		progress = 100
	}
	filled := progress * width / 100
	if filled > width {
		filled = width
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

func statusBadge(status string) string {
	switch status {
	case "downloading":
		return "[下载中]"
	case "connecting":
		return "[连接中]"
	case "pending":
		return "[等待中]"
	case "completed":
		return "[已完成]"
	case "failed":
		return "[失败]"
	case "connection_error":
		return "[无法连接]"
	case "canceled":
		return "[已取消]"
	case "paused":
		return "[已暂停]"
	default:
		return "[未知]"
	}
}

func taskStyle(status string) lipgloss.Style {
	switch status {
	case "downloading", "connecting":
		return activeTaskStyle
	case "completed":
		return completedStyle
	case "failed", "connection_error":
		return failedStyle
	case "canceled", "paused":
		return canceledStyle
	case "pending":
		return pendingStyle
	default:
		return normalTaskStyle
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case refreshMsg:
		if !m.inputMode && !m.cancelMode {
			m.tasks = msg.tasks
		}
		return m, m.tickRefresh()
	case tea.KeyMsg:
		if m.inputMode {
			switch msg.String() {
			case "enter":
				m.inputURL = strings.TrimSpace(m.inputURL)
				if m.inputURL == "" {
					m.inputMode = false
					m.inputURL = ""
					return m, tea.Batch(tea.ClearScreen, m.tickRefresh())
				}
				if !utils.IsValidURL(m.inputURL) {
					m.err = fmt.Errorf("地址不合法")
					m.inputMode = false
					m.inputURL = ""
					return m, tea.Batch(tea.ClearScreen, m.tickRefresh())
				}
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
				m.inputMode = false
				m.inputURL = ""
				return m, tea.Batch(tea.ClearScreen, m.tickRefresh())
			case "esc":
				m.inputMode = false
				m.inputURL = ""
				return m, tea.Batch(tea.ClearScreen, m.tickRefresh())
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
				return m, tea.Batch(tea.ClearScreen, m.tickRefresh())
			case "esc":
				m.cancelMode = false
				m.cancelID = ""
				return m, tea.Batch(tea.ClearScreen, m.tickRefresh())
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
				return m, tea.ClearScreen
			case "c":
				m.cancelMode = true
				m.cancelID = ""
				return m, tea.ClearScreen
			}
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	}

	return m, nil
}

func (m model) View() string {
	var b strings.Builder

	w := m.width
	if w < 80 {
		w = 80
	}

	title := titleStyle.Render(fmt.Sprintf(" OpenDownloader v%s ", version))
	b.WriteString(fullWidth(title, w))
	b.WriteString("\n")

	activeCount := 0
	for _, t := range m.tasks {
		if t.Status == "downloading" || t.Status == "connecting" {
			activeCount++
		}
	}
	subtitle := subtitleStyle.Render(fmt.Sprintf("多线程分段下载器 · %d 个任务 · %d 个进行中", len(m.tasks), activeCount))
	b.WriteString(fullWidth(subtitle, w))
	b.WriteString("\n\n")

	if m.err != nil {
		errLine := errStyle.Render(fmt.Sprintf("✗ 错误: %v", m.err))
		b.WriteString(fullWidth(errLine, w))
		b.WriteString("\n\n")
	}

	if len(m.tasks) == 0 {
		emptyLine := emptyStyle.Render("● 暂无任务，按 'a' 添加下载")
		b.WriteString(fullWidth(emptyLine, w))
		b.WriteString("\n")
	} else {
		b.WriteString(fullWidth(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#CBD5E1")).Render("  任务列表"), w))
		b.WriteString("\n")
		b.WriteString(fullWidth(lipgloss.NewStyle().Foreground(lipgloss.Color("#334155")).Render("  ─────────────────────────────────────────"), w))
		b.WriteString("\n")
		for _, task := range m.tasks {
			style := taskStyle(task.Status)
			badge := statusBadge(task.Status)

			var line string
			if task.Status == "downloading" || task.Status == "connecting" {
				pbar := progressBar(task.Progress, 20)
				speedStr := ""
				if task.Status == "downloading" && task.Speed > 0 {
					speedStr = "  " + formatSpeed(task.Speed)
				}
				sizeStr := ""
				if task.TotalSize > 0 {
					sizeStr = fmt.Sprintf("  %s / %s",
						formatSize(task.Downloaded),
						formatSize(task.TotalSize))
				}
				line = fmt.Sprintf("#%d  %s  %s %d%%  %s%s%s",
					task.ID,
					task.FileName,
					pbar,
					task.Progress,
					badge,
					sizeStr,
					speedStr,
				)
			} else if task.Status == "completed" {
				sizeStr := ""
				if task.TotalSize > 0 {
					sizeStr = "  " + formatSize(task.TotalSize)
				}
				line = fmt.Sprintf("#%d  %s  %s%s",
					task.ID,
					task.FileName,
					badge,
					sizeStr,
				)
			} else {
				sizeStr := ""
				if task.TotalSize > 0 {
					sizeStr = "  " + formatSize(task.TotalSize)
				}
				line = fmt.Sprintf("#%d  %s  %s%s",
					task.ID,
					task.FileName,
					badge,
					sizeStr,
				)
			}
			b.WriteString(fullWidth(style.Render(line), w))
			b.WriteString("\n")
		}
	}

	b.WriteString(strings.Repeat(" ", w))
	b.WriteString("\n")
	if m.inputMode {
		line1 := inputPromptStyle.Render(fmt.Sprintf("▼ 添加任务 - 输入 URL: %s█", m.inputURL))
		b.WriteString(fullWidth(line1, w))
		b.WriteString("\n")
		line2 := hintStyle.Render("  Enter 确认 · Esc 取消")
		b.WriteString(fullWidth(line2, w))
	} else if m.cancelMode {
		line1 := inputPromptStyle.Render(fmt.Sprintf("▼ 取消任务 - 输入 ID: %s█", m.cancelID))
		b.WriteString(fullWidth(line1, w))
		b.WriteString("\n")
		line2 := hintStyle.Render("  Enter 确认 · Esc 取消")
		b.WriteString(fullWidth(line2, w))
	} else {
		line1 := hintStyle.Render("  [a] 添加任务   [c] 取消任务   [r] 刷新   [q] 退出")
		b.WriteString(fullWidth(line1, w))
		b.WriteString("\n")
		b.WriteString(strings.Repeat(" ", w))
	}
	b.WriteString("\n")

	if m.height > 0 {
		lines := strings.Count(b.String(), "\n")
		for i := lines; i < m.height; i++ {
			b.WriteString(strings.Repeat(" ", w) + "\n")
		}
	}

	return b.String()
}

func fullWidth(s string, width int) string {
	return lipgloss.PlaceHorizontal(width, lipgloss.Left, s)
}
