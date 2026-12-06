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
}

func (u *winUI) visible() bool {
	v, _, _ := pIsWindowVisible.Call(u.hwnd)
	ic, _, _ := pIsIconic.Call(u.hwnd)
	return v != 0 && ic == 0
}

// show affiche la fenêtre ; activate = la passer devant (sinon elle ne vole pas le focus au jeu).
func (u *winUI) show(activate bool) {
	if ic, _, _ := pIsIconic.Call(u.hwnd); ic != 0 {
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
	case 0x0312: // WM_HOTKEY : afficher / cacher la petite fenêtre du mode compact
		wasHidden := !u.visible()
		if wasHidden {
			u.show(false)
		}
		u.w.Eval(fmt.Sprintf("hotkey(%v)", wasHidden))
		return 0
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
		x, y := u.saved.R-cw, u.saved.T
		if x < 0 {
			x = 0
		}
		pSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(cw), uintptr(ch), 0x0040|0x0004) // SWP_SHOWWINDOW|SWP_NOZORDER
	} else if on && u.compct && zoom != u.zoom && zoom >= 80 && zoom <= 150 {
		var r rect // taille du texte changée : on élargit ou rétrécit la petite fenêtre
		pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
		nw := (r.R - r.L) * int32(zoom) / int32(u.zoom)
		pSetWindowPos.Call(hwnd, 0, uintptr(r.R-nw), uintptr(r.T), uintptr(nw), uintptr(r.B-r.T), 0x0004|0x0010)
	} else if !on && u.compct {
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
	// opacité
	ex, _, _ := pGetWindowLongPtr.Call(hwnd, gwlExStyl)
	if on && alpha >= 40 && alpha < 100 {
		pSetWindowLongPtr.Call(hwnd, gwlExStyl, ex|wsExLayer)
		pSetLayeredAttr.Call(hwnd, 0, uintptr(alpha*255/100), 2) // LWA_ALPHA
	} else if ex&wsExLayer != 0 {
		pSetWindowLongPtr.Call(hwnd, gwlExStyl, ex&^wsExLayer)
	}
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
	u := &winUI{w: w, hwnd: uintptr(w.Window()), french: isFrench(st)}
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
			pUnregisterHotKey.Call(u.hwnd, 1)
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
	w.Bind("cotwHotkey", func(on bool, mods, key int) bool {
		pUnregisterHotKey.Call(u.hwnd, 1)
		if !on || hotkeyProblem(mods, key) != "" {
			return true
		}
		r, _, _ := pRegisterHotKey.Call(u.hwnd, 1, uintptr(mods)|0x4000, uintptr(key)) // MOD_NOREPEAT
		return r != 0                                                                  // false : déjà pris par une autre application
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
	pUnregisterHotKey.Call(u.hwnd, 1)
	u.setTray(false)
}
