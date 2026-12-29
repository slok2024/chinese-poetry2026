//go:build windows

package main

import (
	"net"
	"strconv"
	"strings"
	"sync"

	"github.com/lxn/walk"
	d "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
)

// useGUI 表示当前平台支持图形界面
const useGUI = true

var (
	guiMu       sync.Mutex // 保护运行状态字段
	guiDBPath   string     // 数据库路径（由命令行参数决定）
	guiSvc      *Service   // 正在运行的服务
	guiRunning  bool       // 服务是否处于运行状态
	guiBusy     bool       // 正在启动或停止
	guiLocalURL string     // 本机访问地址
)

// runGUI 启动图形界面主窗口，返回进程退出码。
func runGUI(cfg Config) int {
	guiDBPath = cfg.DBPath

	defPort := 8080
	if _, p, err := net.SplitHostPort(cfg.Addr); err == nil {
		if n, e := strconv.Atoi(p); e == nil && n > 0 && n <= 65535 {
			defPort = n
		}
	}
	defConc := cfg.Conc
	if defConc < 1 || defConc > 256 {
		defConc = 16
	}

	var icon *walk.Icon
	if ic, err := walk.NewIconFromResourceId(2); err == nil {
		icon = ic
	}

	var (
		mw        *walk.MainWindow
		nePort    *walk.NumberEdit
		neConc    *walk.NumberEdit
		btnToggle *walk.PushButton
		btnOpen   *walk.PushButton
		chkAuto   *walk.CheckBox
		lblState  *walk.TextLabel
		lblLocal  *walk.TextLabel
		lblLAN    *walk.TextLabel
	)

	titleFont := d.Font{Family: "KaiTi", PointSize: 20, Bold: true}
	subFont := d.Font{Family: "Microsoft YaHei UI", PointSize: 9}
	waitFont := d.Font{Family: "Microsoft YaHei UI", PointSize: 10, Bold: true}
	monoFont := d.Font{Family: "Consolas", PointSize: 10}

	decl := d.MainWindow{
		AssignTo: &mw,
		Title:    "中华诗歌 · 本地诗词服务",
		Icon:     icon,
		MinSize:  d.Size{Width: 560, Height: 440},
		Size:     d.Size{Width: 600, Height: 470},
		Layout:   d.VBox{Margins: d.Margins{Left: 20, Top: 16, Right: 20, Bottom: 16}, Spacing: 10},
		Children: []d.Widget{
			d.Label{Text: "中华诗歌", Font: titleFont, TextColor: walk.RGB(0x8c, 0x2f, 0x24)},
			d.Label{Text: "上起先秦 · 下迄明清 · 万首诗词随身可读", Font: subFont, TextColor: walk.RGB(0x77, 0x77, 0x77)},

			d.GroupBox{
				Title:  "服务设置",
				Layout: d.VBox{Margins: d.Margins{Left: 12, Top: 10, Right: 12, Bottom: 10}, Spacing: 8},
				Children: []d.Widget{
					d.Composite{
						Layout: d.Grid{Columns: 2, Spacing: 8},
						Children: []d.Widget{
							d.Label{Text: "监听端口（1–65535）", Font: subFont, Alignment: d.AlignHNearVCenter},
							d.NumberEdit{AssignTo: &nePort, MinValue: 1, MaxValue: 65535, Value: float64(defPort), Decimals: 0, Increment: 1, Font: subFont},
							d.Label{Text: "最大并发连接（1–256）", Font: subFont, Alignment: d.AlignHNearVCenter},
							d.NumberEdit{AssignTo: &neConc, MinValue: 1, MaxValue: 256, Value: float64(defConc), Decimals: 0, Increment: 1, Font: subFont},
						},
					},
					d.TextLabel{Text: "服务对所有网卡开放（0.0.0.0），同一局域网内的手机、平板、电脑可用下方地址访问。", Font: subFont, TextColor: walk.RGB(0x77, 0x77, 0x77), MinSize: d.Size{Width: 480}},
				},
			},

			d.Composite{
				Layout: d.HBox{MarginsZero: true, Spacing: 10},
				Children: []d.Widget{
					d.PushButton{AssignTo: &btnToggle, Text: "启动服务", MinSize: d.Size{Width: 110, Height: 32}, Font: waitFont},
					d.PushButton{AssignTo: &btnOpen, Text: "打开页面", MinSize: d.Size{Width: 110, Height: 32}, Enabled: false, Font: subFont},
					d.HSpacer{},
					d.CheckBox{AssignTo: &chkAuto, Text: "启动后自动打开浏览器", Checked: cfg.AutoOpen, Font: subFont},
				},
			},

			d.GroupBox{
				Title:  "服务状态",
				Layout: d.VBox{Margins: d.Margins{Left: 12, Top: 10, Right: 12, Bottom: 12}, Spacing: 6},
				Children: []d.Widget{
					d.TextLabel{AssignTo: &lblState, Text: "准备就绪，稍候将自动启动服务…", Font: waitFont, MinSize: d.Size{Width: 480}},
					d.TextLabel{AssignTo: &lblLocal, Text: "", Font: monoFont, MinSize: d.Size{Width: 480}},
					d.TextLabel{AssignTo: &lblLAN, Text: "", Font: monoFont, MinSize: d.Size{Width: 480}},
				},
			},
		},
	}

	if err := decl.Create(); err != nil {
		walk.MsgBox(nil, "启动失败", "无法创建窗口："+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return 1
	}

	setIdle := func(stateText string) {
		setToggle := func(text string, enabled bool) {
			if btnToggle != nil {
				btnToggle.SetText(text)
				btnToggle.SetEnabled(enabled)
			}
		}
		guiMu.Lock()
		busy := guiBusy
		guiMu.Unlock()
		if busy {
			setToggle("请稍候…", false)
		} else if stateText == "running" {
			setToggle("停止服务", true)
		} else {
			setToggle("启动服务", true)
		}
	}

	updateUI := func(running bool) {
		if running {
			guiMu.Lock()
			local, lans := guiLocalURL, []string(nil)
			if guiSvc != nil {
				local, lans = accessURLs(guiSvc.Port)
			}
			guiMu.Unlock()
			_ = lblState.SetText("● 服务运行中")
			_ = lblLocal.SetText("本机访问：" + local)
			if len(lans) > 0 {
				_ = lblLAN.SetText("局域网访问：" + strings.Join(lans, "    "))
			} else {
				_ = lblLAN.SetText("局域网访问：未检测到可用的局域网地址")
			}
			btnOpen.SetEnabled(true)
			nePort.SetEnabled(false)
			neConc.SetEnabled(false)
		} else {
			_ = lblLocal.SetText("")
			_ = lblLAN.SetText("")
			btnOpen.SetEnabled(false)
			nePort.SetEnabled(true)
			neConc.SetEnabled(true)
		}
	}

	var startSvc func()
	var stopSvc func()

	startSvc = func() {
		guiMu.Lock()
		if guiBusy || guiRunning {
			guiMu.Unlock()
			return
		}
		guiBusy = true
		guiMu.Unlock()

		port := int(nePort.Value() + 0.5)
		conc := int(neConc.Value() + 0.5)
		if port < 1 || port > 65535 {
			port = 8080
		}
		if conc < 1 || conc > 256 {
			conc = 16
		}
		btnToggle.SetText("正在启动…")
		btnToggle.SetEnabled(false)
		_ = lblState.SetText("正在启动服务，请稍候…")
		_ = lblLocal.SetText("")
		_ = lblLAN.SetText("")

		go func() {
			s, err := serve(Config{DBPath: guiDBPath, Addr: ":" + strconv.Itoa(port), Conc: conc})
			mw.Synchronize(func() {
				guiMu.Lock()
				guiBusy = false
				if err != nil {
					guiRunning = false
					guiMu.Unlock()
					_ = lblState.SetText("启动失败：" + err.Error())
					_ = lblLocal.SetText("可检查端口是否被占用，或数据库文件是否完整。")
					updateUI(false)
					setIdle("stopped")
					return
				}
				guiSvc = s
				guiRunning = true
				local, _ := accessURLs(s.Port)
				guiLocalURL = local
				guiMu.Unlock()
				updateUI(true)
				setIdle("running")
				if chkAuto.Checked() {
					openURL(local)
				}
			})
		}()
	}

	stopSvc = func() {
		guiMu.Lock()
		if guiBusy || !guiRunning {
			guiMu.Unlock()
			return
		}
		guiBusy = true
		s := guiSvc
		guiSvc = nil
		guiRunning = false
		guiMu.Unlock()

		btnToggle.SetText("正在停止…")
		btnToggle.SetEnabled(false)
		_ = lblState.SetText("正在停止服务…")
		go func() {
			if s != nil {
				s.Close()
			}
			mw.Synchronize(func() {
				guiMu.Lock()
				guiBusy = false
				guiMu.Unlock()
				_ = lblState.SetText("服务已停止，可修改端口和并发数后重新启动。")
				updateUI(false)
				setIdle("stopped")
			})
		}()
	}

	btnToggle.Clicked().Attach(func() {
		guiMu.Lock()
		running, busy := guiRunning, guiBusy
		guiMu.Unlock()
		if busy {
			return
		}
		if running {
			stopSvc()
		} else {
			startSvc()
		}
	})

	btnOpen.Clicked().Attach(func() {
		guiMu.Lock()
		u := guiLocalURL
		guiMu.Unlock()
		if u != "" {
			openURL(u)
		}
	})

	// 窗口显示后自动启动服务
	mw.Starting().Attach(func() {
		go mw.Synchronize(func() { startSvc() })
	})

	// 关闭窗口时若服务仍在运行，先确认再停止
	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		guiMu.Lock()
		running := guiRunning
		s := guiSvc
		guiSvc = nil
		guiRunning = false
		guiMu.Unlock()
		if running {
			if walk.MsgBox(mw, "退出确认", "诗词服务正在运行，确定要退出吗？", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != win.IDYES {
				guiMu.Lock()
				guiSvc = s
				guiRunning = true
				guiMu.Unlock()
				*canceled = true
				return
			}
			if s != nil {
				s.Close()
			}
		}
	})

	mw.Run()
	return 0
}
