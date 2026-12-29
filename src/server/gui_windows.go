//go:build windows

package main

import (
	"net"
	"path/filepath"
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
	guiDBPath   string     // 当前使用的数据库路径（默认同目录 poetry.db，可在界面中更换）
	guiSvc      *Service   // 正在运行的服务
	guiRunning  bool       // 服务是否处于运行状态
	guiBusy     bool       // 正在启动、停止或切换数据库
	guiLocalURL string     // 本机访问地址
	guiPort     int        // 最近一次启动使用的端口
	guiConc     int        // 最近一次启动使用的并发连接数
)

// runGUI 启动图形界面主窗口，返回进程退出码。
func runGUI(cfg Config) int {
	if ap, err := filepath.Abs(cfg.DBPath); err == nil {
		guiDBPath = ap
	} else {
		guiDBPath = cfg.DBPath
	}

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
		btnDB     *walk.PushButton
		lblDB     *walk.TextLabel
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
		MinSize:  d.Size{Width: 560, Height: 480},
		Size:     d.Size{Width: 600, Height: 510},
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
					d.Composite{
						Layout: d.HBox{MarginsZero: true, Spacing: 8},
						Children: []d.Widget{
							d.Label{Text: "数据库文件", Font: subFont, Alignment: d.AlignHNearVCenter},
							d.PushButton{AssignTo: &btnDB, Text: "选择数据库…", MinSize: d.Size{Width: 110, Height: 28}, Font: subFont},
							d.TextLabel{AssignTo: &lblDB, Text: filepath.Base(guiDBPath), Font: subFont, TextColor: walk.RGB(0x55, 0x55, 0x55), MinSize: d.Size{Width: 260}},
						},
					},
					d.TextLabel{Text: "默认自动使用程序同目录下的 poetry.db；也可手动选择其他位置的数据库文件，切换后立即生效。", Font: subFont, TextColor: walk.RGB(0x77, 0x77, 0x77), MinSize: d.Size{Width: 480}},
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

	// 数据库路径在界面上的显示：文件名 + 所在目录（过长时截断），完整路径放在悬停提示里
	var showDB func(string)
	showDB = func(p string) {
		if lblDB == nil {
			return
		}
		dir := filepath.Dir(p)
		rd := []rune(dir)
		if len(rd) > 30 {
			dir = "…" + string(rd[len(rd)-30:])
		}
		_ = lblDB.SetText(filepath.Base(p) + "（" + dir + "）")
		_ = lblDB.SetToolTipText(p)
	}

	if err := decl.Create(); err != nil {
		walk.MsgBox(nil, "启动失败", "无法创建窗口："+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return 1
	}
	showDB(guiDBPath)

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

	// （showDB 已在上方声明）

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
		guiMu.Lock()
		guiPort, guiConc = port, conc
		dbPath := guiDBPath
		guiMu.Unlock()
		btnToggle.SetText("正在启动…")
		btnToggle.SetEnabled(false)
		_ = lblState.SetText("正在启动服务，请稍候…")
		_ = lblLocal.SetText("")
		_ = lblLAN.SetText("")

		go func() {
			s, err := serve(Config{DBPath: dbPath, Addr: ":" + strconv.Itoa(port), Conc: conc})
			mw.Synchronize(func() {
				guiMu.Lock()
				guiBusy = false
				if err != nil {
					guiRunning = false
					guiMu.Unlock()
					updateUI(false)
					setIdle("stopped")
					_ = lblState.SetText("启动失败：" + err.Error())
					if strings.Contains(err.Error(), "找不到数据库文件") {
						_ = lblLocal.SetText("请点击上方「选择数据库…」指定数据库文件，或把 poetry.db 放到程序同目录后重试。")
					} else {
						_ = lblLocal.SetText("可检查端口是否被占用，或数据库文件是否完整。")
					}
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

	// 运行中切换数据库：先停掉旧服务，再用新数据库按原端口和并发重新启动
	switchDB := func(newPath string) {
		guiMu.Lock()
		if guiBusy {
			guiMu.Unlock()
			return
		}
		guiBusy = true
		old := guiSvc
		guiSvc = nil
		guiRunning = false
		guiDBPath = newPath
		port, conc := guiPort, guiConc
		guiMu.Unlock()
		if port < 1 || port > 65535 {
			port = 8080
		}
		if conc < 1 || conc > 256 {
			conc = 16
		}
		btnToggle.SetText("正在切换数据库…")
		btnToggle.SetEnabled(false)
		_ = lblLocal.SetText("")
		_ = lblLAN.SetText("")
		_ = lblState.SetText("正在加载新的数据库，请稍候…")
		go func() {
			if old != nil {
				old.Close()
			}
			s, err := serve(Config{DBPath: newPath, Addr: ":" + strconv.Itoa(port), Conc: conc})
			mw.Synchronize(func() {
				guiMu.Lock()
				guiBusy = false
				if err != nil {
					guiRunning = false
					guiMu.Unlock()
					updateUI(false)
					setIdle("stopped")
					_ = lblState.SetText("切换数据库失败：" + err.Error())
					_ = lblLocal.SetText("原来的服务已停止，可重新选择数据库后再点「启动服务」。")
					return
				}
				guiSvc = s
				guiRunning = true
				local, _ := accessURLs(s.Port)
				guiLocalURL = local
				guiMu.Unlock()
				updateUI(true)
				setIdle("running")
				_ = lblState.SetText("● 服务运行中（已切换数据库：" + filepath.Base(newPath) + "）")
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

	// 选择数据库：默认定位到当前数据库所在目录；校验通过后立即生效
	btnDB.Clicked().Attach(func() {
		guiMu.Lock()
		busy := guiBusy
		cur := guiDBPath
		guiMu.Unlock()
		if busy {
			return
		}
		dlg := new(walk.FileDialog)
		dlg.Title = "选择诗词数据库文件（*.db）"
		dlg.Filter = "SQLite 数据库 (*.db)|*.db|所有文件 (*.*)|*.*"
		dlg.FilePath = cur
		if dir := filepath.Dir(cur); dir != "" {
			dlg.InitialDirPath = dir
		}
		accepted, err := dlg.ShowOpen(mw)
		if err != nil {
			walk.MsgBox(mw, "选择数据库", "无法打开文件选择窗口："+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
			return
		}
		if !accepted || strings.TrimSpace(dlg.FilePath) == "" {
			return
		}
		newPath := dlg.FilePath
		if ap, e := filepath.Abs(newPath); e == nil {
			newPath = ap
		}
		if err := checkDBFile(newPath); err != nil {
			walk.MsgBox(mw, "数据库不可用", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
			return
		}
		showDB(newPath)
		guiMu.Lock()
		running := guiRunning
		guiMu.Unlock()
		if running {
			switchDB(newPath)
		} else {
			guiMu.Lock()
			guiDBPath = newPath
			guiMu.Unlock()
			_ = lblState.SetText("已选择数据库：" + filepath.Base(newPath) + "，点击「启动服务」后生效。")
			_ = lblLocal.SetText("")
			_ = lblLAN.SetText("")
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
