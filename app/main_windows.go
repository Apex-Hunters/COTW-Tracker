//go:build windows

package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
)

func messageBox(title, text string) {
	u := user32.NewProc("MessageBoxW")
	t, _ := syscall.UTF16PtrFromString(title)
	x, _ := syscall.UTF16PtrFromString(text)
	u.Call(0, uintptr(unsafe.Pointer(x)), uintptr(unsafe.Pointer(t)), 0x40)
}

var (
	user32             = syscall.NewLazyDLL("user32.dll")
	shell32            = syscall.NewLazyDLL("shell32.dll")
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	pSetWindowPos      = user32.NewProc("SetWindowPos")
	pGetWindowRect     = user32.NewProc("GetWindowRect")
	pShowWindow        = user32.NewProc("ShowWindow")
	pIsZoomed          = user32.NewProc("IsZoomed")
	pIsIconic          = user32.NewProc("IsIconic")
	pIsWindowVisible   = user32.NewProc("IsWindowVisible")
	pGetDpiForWindow   = user32.NewProc("GetDpiForWindow")
	pSetForeground     = user32.NewProc("SetForegroundWindow")
	pFlashWindow       = user32.NewProc("FlashWindow")
	pGetWindowLongPtr  = user32.NewProc("GetWindowLongPtrW")
	pSetWindowLongPtr  = user32.NewProc("SetWindowLongPtrW")
	pSetLayeredAttr    = user32.NewProc("SetLayeredWindowAttributes")
	pCallWindowProc    = user32.NewProc("CallWindowProcW")
	pPostMessage       = user32.NewProc("PostMessageW")
	pCreatePopupMenu   = user32.NewProc("CreatePopupMenu")
	pAppendMenu        = user32.NewProc("AppendMenuW")
	pTrackPopupMenu    = user32.NewProc("TrackPopupMenu")
	pDestroyMenu       = user32.NewProc("DestroyMenu")
	pGetCursorPos      = user32.NewProc("GetCursorPos")
	pLoadImage         = user32.NewProc("LoadImageW")
	pGetSystemMetrics  = user32.NewProc("GetSystemMetrics")
	pShellNotifyIcon   = shell32.NewProc("Shell_NotifyIconW")
	pGetModuleHandle   = kernel32.NewProc("GetModuleHandleW")
	pGetUserDefaultUIL = kernel32.NewProc("GetUserDefaultUILanguage")
	pRegisterHotKey    = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey  = user32.NewProc("UnregisterHotKey")
)

const (
	wmClose   = 0x0010
	trayMsg   = 0x8000 + 0x40 // WM_APP + 0x40 (WM_APP seul sert déjà au tracker)
	gwlExStyl = ^uintptr(19)  // -20
	gwlpProc  = ^uintptr(3)   // -4
	wsExLayer = 0x00080000
	wsExTrans = 0x00000020 // WS_EX_TRANSPARENT : la souris passe à travers
	wsExNoAct = 0x08000000 // WS_EX_NOACTIVATE
)

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }

type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

// winUI gère la fenêtre : mode compact, icône près de l'horloge, fermeture vers l'icône.
type winUI struct {
	w        webview2.WebView
	hwnd     uintptr
	orig     uintptr
	tray     bool
	quitting bool
	french   bool
	// mode compact
	saved          rect
	wasMax, compct bool
	zoom           int
	alpha          int  // opacité du mode compact (%)
	through        bool // jeu au premier plan : la petite fenêtre laisse passer la souris
	mo             *Monitor
	hk             *hotkeyThread
	notif          *notifier
}

// saveCompactPos mémorise où se trouve la petite fenêtre (pour la remettre au même endroit).
func (u *winUI) saveCompactPos() {
	if !u.compct || u.mo == nil {
		return
	}
	var r rect
	pGetWindowRect.Call(u.hwnd, uintptr(unsafe.Pointer(&r)))
	go u.mo.setCompactPos(int(r.L), int(r.T))
}

func (u *winUI) visible() bool {
	v, _, _ := pIsWindowVisible.Call(u.hwnd)
	ic, _, _ := pIsIconic.Call(u.hwnd)
	return v != 0 && ic == 0
}

// show affiche la fenêtre ; activate = la passer devant (sinon elle ne vole pas le focus au jeu).
func (u *winUI) show(activate bool) {
	if ic, _, _ := pIsIconic.Call(u.hwnd); ic != 0 && activate {
		pShowWindow.Call(u.hwnd, 9) // SW_RESTORE
	} else if activate {
		pShowWindow.Call(u.hwnd, 5) // SW_SHOW
	} else {
		pShowWindow.Call(u.hwnd, 4) // SW_SHOWNOACTIVATE
	}
	if activate {
		pSetForeground.Call(u.hwnd)
	}
}

func (u *winUI) proc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmClose:
		if u.tray && !u.quitting {
			pShowWindow.Call(hwnd, 0) // SW_HIDE : le tracker continue près de l'horloge
			return 0
		}
	case 0x0232: // WM_EXITSIZEMOVE : la petite fenêtre a été déplacée
		u.saveCompactPos()
	case 0x0021: // WM_MOUSEACTIVATE : en mode compact, un clic ne retire pas le focus au jeu
		if u.compct {
			return 3 // MA_NOACTIVATE
		}
	case trayMsg:
		switch lp & 0xffff {
		case 0x0202, 0x0203: // clic gauche / double-clic
			u.show(true)
		case 0x0205: // clic droit
			u.menu()
		}
		return 0
	}
	r, _, _ := pCallWindowProc.Call(u.orig, hwnd, msg, wp, lp)
	return r
}

func utf16(s string) uintptr {
	p, _ := syscall.UTF16PtrFromString(s)
	return uintptr(unsafe.Pointer(p))
}

func (u *winUI) menu() {
	m, _, _ := pCreatePopupMenu.Call()
	open, quit := "Ouvrir COTW Tracker", "Quitter"
	if !u.french {
		open, quit = "Open COTW Tracker", "Quit"
	}
	pAppendMenu.Call(m, 0, 1, utf16(open))
	pAppendMenu.Call(m, 0x800, 0, 0) // séparateur
	pAppendMenu.Call(m, 0, 2, utf16(quit))
	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForeground.Call(u.hwnd)
	cmd, _, _ := pTrackPopupMenu.Call(m, 0x0100|0x0080|0x0020, uintptr(pt.X), uintptr(pt.Y), 0, u.hwnd, 0)
	pDestroyMenu.Call(m)
	switch cmd {
	case 1:
		u.show(true)
	case 2:
		u.quitting = true
		u.setTray(false)
		pPostMessage.Call(u.hwnd, wmClose, 0, 0)
	}
}

func (u *winUI) setTray(on bool) {
	if on == u.tray {
		return
	}
	var nid notifyIconData
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = u.hwnd
	nid.UID = 1
	if on {
		h, _, _ := pGetModuleHandle.Call(0)
		sz, _, _ := pGetSystemMetrics.Call(49) // SM_CXSMICON
		nid.HIcon, _, _ = pLoadImage.Call(h, 2, 1, sz, sz, 0)
		nid.UFlags = 1 | 2 | 4 // NIF_MESSAGE | NIF_ICON | NIF_TIP
		nid.UCallbackMessage = trayMsg
		tip, _ := syscall.UTF16FromString("COTW Tracker")
		copy(nid.SzTip[:], tip)
		pShellNotifyIcon.Call(0, uintptr(unsafe.Pointer(&nid))) // NIM_ADD
	} else {
		pShellNotifyIcon.Call(2, uintptr(unsafe.Pointer(&nid))) // NIM_DELETE
	}
	u.tray = on
}

// Mode compact : petite fenêtre (au premier plan si demandé, opacité réglable), puis retour à la taille d'avant.
func (u *winUI) compact(on, top bool, alpha, zoom int) {
	hwnd := u.hwnd
	if on && !u.compct {
		z, _, _ := pIsZoomed.Call(hwnd)
		u.wasMax = z != 0
		if u.wasMax {
			pShowWindow.Call(hwnd, 9)
		}
		pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&u.saved)))
		dpi := uintptr(96)
		if pGetDpiForWindow.Find() == nil {
			if d, _, _ := pGetDpiForWindow.Call(hwnd); d > 0 {
				dpi = d
			}
		}
		if zoom < 80 || zoom > 150 {
			zoom = 100
		}
		cw, ch := int32(640*uintptr(zoom)/100*dpi/96), int32(440*dpi/96) // plus large si le texte est agrandi
		x, y := u.compactOrigin()
		pSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(cw), uintptr(ch), 0x0040|0x0004|0x0010) // SHOWWINDOW|NOZORDER|NOACTIVATE : ne prend pas le focus au jeu
	} else if on && u.compct && zoom != u.zoom && zoom >= 80 && zoom <= 150 {
		var r rect // taille du texte changée : on élargit ou rétrécit la petite fenêtre
		pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
		nw := (r.R - r.L) * int32(zoom) / int32(u.zoom)
		pSetWindowPos.Call(hwnd, 0, uintptr(r.L), uintptr(r.T), uintptr(nw), uintptr(r.B-r.T), 0x0004|0x0010)
	} else if !on && u.compct {
		u.saveCompactPos()
		pSetWindowPos.Call(hwnd, ^uintptr(1), uintptr(u.saved.L), uintptr(u.saved.T), uintptr(u.saved.R-u.saved.L), uintptr(u.saved.B-u.saved.T), 0x0040)
		if u.wasMax {
			pShowWindow.Call(hwnd, 3)
		}
	}
	u.compct = on
	if zoom >= 80 && zoom <= 150 {
		u.zoom = zoom
	}
	// premier plan
	z := ^uintptr(1) // HWND_NOTOPMOST
	if on && top {
		z = ^uintptr(0) // HWND_TOPMOST
	}
	pSetWindowPos.Call(hwnd, z, 0, 0, 0, 0, 0x0001|0x0002|0x0010) // NOSIZE|NOMOVE|NOACTIVATE
	u.alpha = alpha
	u.applyStyle()
}

// applyStyle : opacité du mode compact, et fenêtre « traversable » par la souris quand le jeu est
// au premier plan (la souris va au jeu, la fenêtre ne peut pas prendre le focus). Hors du jeu
// (Alt+Tab…), la petite fenêtre redevient cliquable.
func (u *winUI) applyStyle() {
	hwnd := u.hwnd
	ex, _, _ := pGetWindowLongPtr.Call(hwnd, gwlExStyl)
	want := ex &^ (wsExLayer | wsExTrans | wsExNoAct)
	translucent := u.alpha >= 40 && u.alpha < 100
	layered := u.compct && (translucent || u.through)
	if layered {
		want |= wsExLayer
	}
	if u.compct && u.through {
		want |= wsExTrans | wsExNoAct
	}
	if want != ex {
		pSetWindowLongPtr.Call(hwnd, gwlExStyl, want)
	}
	if layered {
		a := uintptr(255)
		if translucent {
			a = uintptr(u.alpha * 255 / 100)
		}
		pSetLayeredAttr.Call(hwnd, 0, a, 2) // LWA_ALPHA
	}
}

// gameForeground : la fenêtre active appartient-elle au jeu ? (PID du jeu gardé quelques secondes)
var fgGame struct {
	pid uint32
	at  time.Time
}

func gameForeground() bool {
	fg, _, _ := pGetForegroundWindow.Call()
	if fg == 0 {
		return false
	}
	var pid uint32
	pGetWindowThreadProcessId.Call(fg, uintptr(unsafe.Pointer(&pid)))
	if time.Since(fgGame.at) > 5*time.Second {
		_, fgGame.pid, _ = gameProc()
		fgGame.at = time.Now()
	}
	return pid != 0 && pid == fgGame.pid
}

// compactOrigin : position de la petite fenêtre. Celle mémorisée si elle est encore sur un écran,
// sinon en haut à gauche de l'écran où se trouve la fenêtre (le jeu affiche ses infos à droite).
func (u *winUI) compactOrigin() (int32, int32) {
	if u.mo != nil {
		u.mo.mu.Lock()
		st := u.mo.settings
		u.mo.mu.Unlock()
		if st.CompactPos {
			pt := uintptr(uint32(int32(st.CompactX+40))) | uintptr(uint32(int32(st.CompactY+20)))<<32
			if m, _, _ := pMonitorFromPoint.Call(pt, 0); m != 0 { // MONITOR_DEFAULTTONULL
				return int32(st.CompactX), int32(st.CompactY)
			}
		}
	}
	mon, _, _ := pMonitorFromWindow.Call(u.hwnd, 1)
	var mi monitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	pGetMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&mi)))
	return mi.Work.L, mi.Work.T
}

func isFrench(s Settings) bool {
	if s.Lang != "" {
		return s.Lang == "fr"
	}
	l, _, _ := pGetUserDefaultUIL.Call()
	return l&0x3ff == 0x0c
}

// Une autre instance tourne déjà ?
func existing() bool {
	c := http.Client{Timeout: 700 * time.Millisecond}
	r, err := c.Get("http://127.0.0.1:47811/api/ping")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return string(b) == "cotw-tracker"
}

func main() {
	background, updated := false, false
	for _, a := range os.Args[1:] {
		switch a {
		case "--background":
			background = true
		case "--updated":
			updated = true // relancé par une mise à jour : l'ancienne version est en train de se fermer
		}
	}
	go cleanupOld()
	if !updated && existing() {
		if !background {
			(&http.Client{Timeout: time.Second}).Post("http://127.0.0.1:47811/api/show", "text/plain", nil)
		}
		return
	}
	loadData()
	mo := NewMonitor()
	go mo.Run()
	url, err := startServer(mo)
	for i := 0; err != nil && updated && i < 30; i++ { // attendre que l'ancienne version libère le port
		time.Sleep(500 * time.Millisecond)
		url, err = startServer(mo)
	}
	if err != nil {
		messageBox("COTW Tracker", "Impossible de démarrer : "+err.Error())
		return
	}
	mo.mu.Lock()
	st := mo.settings
	mo.mu.Unlock()
	if st.Autostart {
		setAutostart(true) // met à jour le chemin si l'exe a été déplacé
	}
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  filepath.Join(mo.dataDir, "webview"),
		WindowOptions: webview2.WindowOptions{
			Title:  "COTW Tracker",
			Width:  1680,
			Height: 1000,
			Center: true,
			IconId: 2,
		},
	})
	if w == nil {
		// Pas de WebView2 : on ouvre l'interface dans le navigateur par défaut.
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
		messageBox("COTW Tracker", "Le composant WebView2 de Windows est absent.\nL'interface s'ouvre dans ton navigateur.\nFerme cette fenêtre pour arrêter le tracker.")
		return
	}
	defer w.Destroy()
	u := &winUI{w: w, hwnd: uintptr(w.Window()), french: isFrench(st), mo: mo}
	u.notif = &notifier{ui: u}
	u.hk = startHotkeyThread(func() {
		w.Dispatch(func() { u.w.Eval(fmt.Sprintf("hotkey(%v)", !u.visible())) })
	})
	u.orig, _, _ = pGetWindowLongPtr.Call(u.hwnd, gwlpProc)
	pSetWindowLongPtr.Call(u.hwnd, gwlpProc, syscall.NewCallback(u.proc))
	u.setTray(st.Autostart || background)
	if background {
		pShowWindow.Call(u.hwnd, 0) // démarrage avec Windows : caché, près de l'horloge
		if run, _, _ := gameProc(); run && !st.OpenOnGameOff {
			u.show(false)
		}
	}
	onShow = func() { w.Dispatch(func() { u.show(true) }) }
	onRestart = func() {
		w.Dispatch(func() {
			if exe, err := os.Executable(); err == nil {
				args := []string{"--updated"}
				if !u.visible() {
					args = append(args, "--background")
				}
				exec.Command(exe, args...).Start()
			}
			u.quitting = true
			u.setTray(false)
			u.hk.set(false, 0, 0)
			u.notif.clear()
			w.Terminate()
		})
	}
	onGameStart = func() {
		w.Dispatch(func() {
			if !u.visible() {
				u.show(false)
			}
		})
	}
	onSettings = func(s Settings) {
		setAutostart(s.Autostart)
		w.Dispatch(func() {
			u.french = isFrench(s)
			u.setTray(s.Autostart || background)
		})
	}
	w.Bind("cotwCompact", func(on, top bool, alpha, zoom int) { u.compact(on, top, alpha, zoom) })
	go func() { // suit le jeu au premier plan pour rendre la petite fenêtre traversable
		last := false
		for range time.Tick(300 * time.Millisecond) {
			in := gameForeground()
			if in != last {
				last = in
				w.Dispatch(func() { u.through = in; u.applyStyle() })
			}
		}
	}()
	w.Bind("cotwHotkey", func(on bool, mods, key int) bool {
		if !on || hotkeyProblem(mods, key) != "" {
			u.hk.set(false, 0, 0)
			return true
		}
		return u.hk.set(true, mods, key) // false : déjà pris par une autre application
	})
	w.Bind("cotwNotify", func(png string, lifeMs int) { u.notif.add(png, lifeMs) })
	w.Bind("cotwNotifClear", func() { u.notif.clear() })
	w.Bind("cotwShowQuiet", func() {
		if !u.visible() {
			u.show(false)
		}
	})
	w.Bind("cotwHide", func() {
		if u.tray {
			pShowWindow.Call(u.hwnd, 0) // SW_HIDE
		} else {
			pShowWindow.Call(u.hwnd, 7) // SW_SHOWMINNOACTIVE
		}
	})
	w.Bind("cotwFocus", func() {
		u.show(true)
		pFlashWindow.Call(u.hwnd, 1)
	})
	w.Navigate(url)
	w.Run()
	u.hk.set(false, 0, 0)
	u.notif.clear()
	u.setTray(false)
}
