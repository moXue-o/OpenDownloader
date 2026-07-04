package tray

import (
	"os"

	"github.com/getlantern/systray"
)

type Tray struct {
	onShow func()
	onExit func()
}

func NewTray(onShow, onExit func()) *Tray {
	return &Tray{
		onShow:  onShow,
		onExit:  onExit,
	}
}

func (t *Tray) Start() {
	go systray.Run(t.onReady, func() {})
}

func (t *Tray) onReady() {
	systray.SetTitle("OD")
	systray.SetTooltip("OpenDownloader 下载器")

	mShow := systray.AddMenuItem("显示主窗口", "显示主窗口")
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("退出", "退出程序")

	go func() {
		for {
			select {
			case <-mShow.ClickedCh:
				if t.onShow != nil {
					t.onShow()
				}
			case <-mQuit.ClickedCh:
				if t.onExit != nil {
					t.onExit()
				}
				systray.Quit()
				os.Exit(0)
			}
		}
	}()
}

func (t *Tray) Stop() {
	systray.Quit()
}
