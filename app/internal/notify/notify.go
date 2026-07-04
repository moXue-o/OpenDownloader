package notify

import (
	"os"
	"os/exec"
	"syscall"

	toast "git.sr.ht/~jackmordaunt/go-toast"
)

var appID = "OpenDownloader"

func Init() error {
	return toast.SetAppData(toast.AppData{
		AppID:    appID,
		IconPath: "",
	})
}

func Notify(title, message string) {
	n := &toast.Notification{
		AppID:               appID,
		Title:               title,
		Body:                message,
		ActivationType:      toast.Foreground,
		ActivationArguments: "open",
		Audio:               toast.Default,
	}
	_ = n.Push()
}

func NotifyTaskCreated(fileName string) {
	Notify("已创建下载任务", fileName)
}

func NotifyDownloadComplete(fileName string) {
	Notify("下载完成", fileName)
}

func NotifyDownloadFailed(fileName, err string) {
	Notify("下载失败", fileName+": "+err)
}

func SetOnActivated(cb func(args string)) {
	toast.SetActivationCallback(func(args string, data []toast.UserData) {
		if args == "open" {
			openTUI()
		}
		if cb != nil {
			cb(args)
		}
	})
}

func openTUI() {
	exePath, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command("cmd", "/c", "start", "", exePath)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x08000000,
	}
	cmd.Start()
}
