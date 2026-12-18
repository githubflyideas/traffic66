//go:build windows

package main

// The Windows tray. Started from Explorer, traffic66 has a console
// window of its own; once the tray icon is up that console is let go,
// so it closes and the server runs behind the icon. Exit in the icon's
// menu, and the end of the Windows session, stop it the way Ctrl+C
// does: the collectors drain, the web server finishes its requests and
// the database is closed. Started from a terminal nothing changes.
//
// Written on Win32 through the standard library's syscall package, so
// the tray adds no dependency.

import (
	"context"
	_ "embed"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

//go:embed tray.ico
var trayICO []byte

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	procFreeConsole         = kernel32.NewProc("FreeConsole")
	procGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW    = user32.NewProc("RegisterClassExW")
	procCreateWindowExW     = user32.NewProc("CreateWindowExW")
	procDefWindowProcW      = user32.NewProc("DefWindowProcW")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procPostMessageW        = user32.NewProc("PostMessageW")
	procPostQuitMessage     = user32.NewProc("PostQuitMessage")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procDestroyIcon         = user32.NewProc("DestroyIcon")
	procRegisterWindowMsgW  = user32.NewProc("RegisterWindowMessageW")
	procCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	procAppendMenuW         = user32.NewProc("AppendMenuW")
	procSetMenuDefaultItem  = user32.NewProc("SetMenuDefaultItem")
	procTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	procDestroyMenu         = user32.NewProc("DestroyMenu")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procGetCursorPos        = user32.NewProc("GetCursorPos")
	procGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	procCreateIconFromResEx = user32.NewProc("CreateIconFromResourceEx")
	procMessageBoxW         = user32.NewProc("MessageBoxW")
	procShellNotifyIconW    = shell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW       = shell32.NewProc("ShellExecuteW")
)

const (
	wmNull             = 0x0000
	wmDestroy          = 0x0002
	wmClose            = 0x0010
	wmQueryEndSession  = 0x0011
	wmEndSession       = 0x0016
	wmCommand          = 0x0111
	wmLButtonDblClk    = 0x0203
	wmRButtonUp        = 0x0205
	wmTray             = 0x8000 + 1 // WM_APP + 1
	mfString           = 0x0000
	mfGrayed           = 0x0001
	mfSeparator        = 0x0800
	tpmRightButton     = 0x0002
	nimAdd             = 0x0000
	nimModify          = 0x0001
	nimDelete          = 0x0002
	nifMessage         = 0x0001
	nifIcon            = 0x0002
	nifTip             = 0x0004
	smCxSmIcon         = 49
	smCySmIcon         = 50
	mbIconError        = 0x0010
	mbSetForeground    = 0x00010000
	swShowNormal       = 1
	menuStatus         = 1000
	menuOpen           = 1001
	menuLog            = 1002
	menuExit           = 1003
	endSessionDeadline = 20 * time.Second
)

type notifyIconData struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uTimeoutVersion  uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winMsg struct {
	hWnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
}

type winPoint struct{ x, y int32 }

type tray struct {
	hwnd    uintptr
	icon    uintptr
	cancel  context.CancelFunc
	done    chan struct{}
	mu      sync.Mutex
	url     string
	logPath string
	exiting bool
}

// theTray is the running tray, nil when there is none.
var theTray *tray

// runTray runs serve behind a tray icon and reports whether it did. It
// does not when the icon cannot be made; the caller then runs serve in
// the console as before.
func runTray(serve func()) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cancel := context.WithCancel(context.Background())
	t := &tray{cancel: cancel, done: make(chan struct{})}
	if err := t.createWindow(); err != nil {
		cancel()
		return false
	}
	t.icon = trayIcon()
	if !t.notify(nimAdd, t.tip()) {
		procDestroyWindow.Call(t.hwnd)
		t.destroyIcon()
		cancel()
		return false
	}
	theTray = t
	baseCtx = ctx
	// The console window closes with nothing left attached to it.
	procFreeConsole.Call()

	go func() {
		defer close(t.done)
		serve()
		procPostMessageW.Call(t.hwnd, wmClose, 0, 0)
	}()
	var m winMsg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	<-t.done
	t.destroyIcon()
	return true
}

// tip is what the icon says now: starting, running or stopping.
func (t *tray) tip() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case t.exiting:
		return "traffic66 is stopping"
	case t.url != "":
		return "traffic66 is running"
	}
	return "traffic66 is starting"
}

func (t *tray) destroyIcon() {
	if t.icon != 0 {
		procDestroyIcon.Call(t.icon)
		t.icon = 0
	}
}

// trayLog sends the log, and what would have gone to the console, to
// traffic66.log in the data directory, since neither the tray nor a
// service has a console.
// The previous log is kept as traffic66.log.1 once it passes 10 MB.
func trayLog(dir string) {
	if theTray == nil && !asService {
		return
	}
	p := filepath.Join(dir, "traffic66.log")
	if fi, err := os.Stat(p); err == nil && fi.Size() > 10<<20 {
		os.Rename(p, p+".1")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	log.SetOutput(f)
	os.Stdout, os.Stderr = f, f
	if t := theTray; t != nil {
		t.mu.Lock()
		t.logPath = p
		t.mu.Unlock()
	}
}

// trayReady is told the web UI's address once it answers: the icon
// says so, and the browser opens on it.
func trayReady(url string) bool {
	t := theTray
	if t == nil {
		return false
	}
	t.mu.Lock()
	t.url = url
	t.mu.Unlock()
	t.notify(nimModify, t.tip())
	shellOpen(url)
	return true
}

// trayFatal shows why traffic66 stops, there being no console to
// read it in, and takes the icon away before the process ends. It
// reports whether there is a tray to do so.
func trayFatal(msg string) bool {
	t := theTray
	if t == nil {
		return false
	}
	t.notify(nimDelete, "")
	title, _ := syscall.UTF16PtrFromString("traffic66")
	text, _ := syscall.UTF16PtrFromString(msg)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), mbIconError|mbSetForeground)
	return true
}

func (t *tray) createWindow() error {
	name, _ := syscall.UTF16PtrFromString("traffic66-tray")
	inst, _, _ := procGetModuleHandleW.Call(0)
	wc := wndClassEx{lpfnWndProc: syscall.NewCallback(t.wndProc), hInstance: inst, lpszClassName: name}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return err
	}
	// A top-level window that is never shown, not a message-only one:
	// only top-level windows hear that the Windows session is ending.
	h, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0,
		0, 0, 0, 0, 0, 0, inst, 0)
	if h == 0 {
		return err
	}
	t.hwnd = h
	return nil
}

func (t *tray) wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmTray:
		switch lParam {
		case wmLButtonDblClk:
			t.open()
		case wmRButtonUp:
			t.menu()
		}
		return 0
	case wmCommand:
		switch wParam & 0xffff {
		case menuOpen:
			t.open()
		case menuLog:
			t.mu.Lock()
			p := t.logPath
			t.mu.Unlock()
			if p != "" {
				shellOpen(p)
			}
		case menuExit:
			t.exit()
		}
		return 0
	case wmQueryEndSession:
		return 1
	case wmEndSession:
		// Windows ends the process once this returns: stop first.
		if wParam != 0 {
			t.exit()
			select {
			case <-t.done:
			case <-time.After(endSessionDeadline):
			}
			t.notify(nimDelete, "")
		}
		return 0
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		t.notify(nimDelete, "")
		procPostQuitMessage.Call(0)
		return 0
	}
	// (0, when the message could not be registered, is WM_NULL, which
	// the menu posts itself.)
	if tm := taskbarCreated(); tm != 0 && msg == tm {
		// Explorer restarted and lost the icon: it comes back saying
		// what it said before.
		t.notify(nimAdd, t.tip())
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

// exit stops traffic66 as Ctrl+C does; the loop ends once serve returns.
func (t *tray) exit() {
	t.mu.Lock()
	again := t.exiting
	t.exiting = true
	t.mu.Unlock()
	if !again {
		t.notify(nimModify, t.tip())
		t.cancel()
	}
}

func (t *tray) open() {
	t.mu.Lock()
	u := t.url
	t.mu.Unlock()
	if u != "" {
		shellOpen(u)
	}
}

func (t *tray) menu() {
	m, _, _ := procCreatePopupMenu.Call()
	if m == 0 {
		return
	}
	defer procDestroyMenu.Call(m)
	t.mu.Lock()
	u, logPath, exiting := t.url, t.logPath, t.exiting
	t.mu.Unlock()
	status := "traffic66 is starting"
	switch {
	case exiting:
		status = "traffic66 is stopping"
	case u != "":
		status = "traffic66 is running at " + u
	}
	add := func(flags, id uintptr, text string) {
		p, _ := syscall.UTF16PtrFromString(text)
		procAppendMenuW.Call(m, flags, id, uintptr(unsafe.Pointer(p)))
	}
	grayed := func(off bool) uintptr {
		if off {
			return mfGrayed
		}
		return 0
	}
	add(mfString|mfGrayed, menuStatus, status)
	add(mfSeparator, 0, "")
	add(mfString|grayed(u == "" || exiting), menuOpen, "Open the web UI")
	add(mfString|grayed(logPath == ""), menuLog, "Show the log")
	add(mfSeparator, 0, "")
	add(mfString|grayed(exiting), menuExit, "Exit traffic66")
	procSetMenuDefaultItem.Call(m, menuOpen, 0)

	var pt winPoint
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// the menu closes on a click elsewhere only while the window is in front
	procSetForegroundWindow.Call(t.hwnd)
	procTrackPopupMenu.Call(m, tpmRightButton, uintptr(pt.x), uintptr(pt.y), 0, t.hwnd, 0)
	procPostMessageW.Call(t.hwnd, wmNull, 0, 0)
}

// notify adds, changes or removes the icon.
func (t *tray) notify(op uintptr, tip string) bool {
	d := notifyIconData{hWnd: t.hwnd, uID: 1, uFlags: nifMessage | nifIcon | nifTip, uCallbackMessage: wmTray, hIcon: t.icon}
	d.cbSize = uint32(unsafe.Sizeof(d))
	if s, err := syscall.UTF16FromString(tip); err == nil {
		copy(d.szTip[:len(d.szTip)-1], s)
	}
	r, _, _ := procShellNotifyIconW.Call(op, uintptr(unsafe.Pointer(&d)))
	return r != 0
}

var taskbarMsg uint32

func taskbarCreated() uint32 {
	if taskbarMsg == 0 {
		name, _ := syscall.UTF16PtrFromString("TaskbarCreated")
		r, _, _ := procRegisterWindowMsgW.Call(uintptr(unsafe.Pointer(name)))
		taskbarMsg = uint32(r)
	}
	return taskbarMsg
}

func shellOpen(target string) {
	verb, _ := syscall.UTF16PtrFromString("open")
	p, _ := syscall.UTF16PtrFromString(target)
	procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(p)), 0, 0, swShowNormal)
}

// trayIcon makes the icon, at the size the tray uses on this screen,
// from the embedded tray.ico (the logo's mark).
func trayIcon() uintptr {
	cx, _, _ := procGetSystemMetrics.Call(smCxSmIcon)
	cy, _, _ := procGetSystemMetrics.Call(smCySmIcon)
	img, ok := icoImage(trayICO, int(cx))
	if !ok {
		return 0
	}
	h, _, _ := procCreateIconFromResEx.Call(uintptr(unsafe.Pointer(&img[0])), uintptr(len(img)),
		1, 0x00030000, cx, cy, 0)
	return h
}
