//go:build windows

package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/draw"
	"image/png"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// ---------- raccourci clavier global ----------
// Le raccourci est enregistré sur un fil Windows à part, avec sa propre file de messages :
// il ne dépend plus de la boucle de la fenêtre WebView2.

var (
	pGetCurrentThreadId = kernel32.NewProc("GetCurrentThreadId")
	pPeekMessage        = user32.NewProc("PeekMessageW")
	pGetMessage         = user32.NewProc("GetMessageW")
	pPostThreadMessage  = user32.NewProc("PostThreadMessageW")
)

type winMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

const hkSet = 0x8000 + 0x41 // WM_APP + 0x41 : (dés)enregistrer le raccourci

type hotkeyThread struct {
	tid uint32
	res chan bool
}

func startHotkeyThread(onPress func()) *hotkeyThread {
	h := &hotkeyThread{res: make(chan bool, 1)}
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		tid, _, _ := pGetCurrentThreadId.Call()
		h.tid = uint32(tid)
		var m winMsg
		pPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0) // crée la file de messages du fil
		close(ready)
		for {
			r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			switch m.Message {
			case 0x0312: // WM_HOTKEY
				onPress()
			case hkSet:
				pUnregisterHotKey.Call(0, 1)
				ok := true
				if m.WParam != 0 {
					r, _, _ := pRegisterHotKey.Call(0, 1, m.WParam, m.LParam)
					ok = r != 0
				}
				h.res <- ok
			}
		}
	}()
	<-ready
	return h
}

// set enregistre (ou retire) le raccourci. false : combinaison déjà prise par une autre application.
func (h *hotkeyThread) set(on bool, mods, key int) bool {
	wp := uintptr(0)
	if on {
		wp = uintptr(mods) | 0x4000 // MOD_NOREPEAT
	}
	r, _, _ := pPostThreadMessage.Call(uintptr(h.tid), hkSet, wp, uintptr(key))
	if r == 0 {
		return false
	}
	select {
	case ok := <-h.res:
		return ok
	case <-time.After(2 * time.Second):
		return false
	}
}

// ---------- bulles de notification ----------
// Chaque bulle est une petite fenêtre transparente, au premier plan, que la souris traverse.
// L'image de la bulle est dessinée par l'interface (canvas) puis affichée ici avec UpdateLayeredWindow.

var (
	gdi32                = syscall.NewLazyDLL("gdi32.dll")
	pRegisterClassEx     = user32.NewProc("RegisterClassExW")
	pCreateWindowEx      = user32.NewProc("CreateWindowExW")
	pDestroyWindow       = user32.NewProc("DestroyWindow")
	pDefWindowProc       = user32.NewProc("DefWindowProcW")
	pUpdateLayeredWindow = user32.NewProc("UpdateLayeredWindow")
	pGetDC               = user32.NewProc("GetDC")
	pReleaseDC           = user32.NewProc("ReleaseDC")
	pGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	pMonitorFromWindow   = user32.NewProc("MonitorFromWindow")
	pMonitorFromPoint    = user32.NewProc("MonitorFromPoint")
	pGetMonitorInfo      = user32.NewProc("GetMonitorInfoW")
	pCreateCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection    = gdi32.NewProc("CreateDIBSection")
	pSelectObject        = gdi32.NewProc("SelectObject")
	pDeleteObject        = gdi32.NewProc("DeleteObject")
	pDeleteDC            = gdi32.NewProc("DeleteDC")
)

type wndClassEx struct {
	CbSize     uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type monitorInfo struct {
	CbSize  uint32
	Monitor rect
	Work    rect
	Flags   uint32
}

type size struct{ CX, CY int32 }

type blendFunc struct{ Op, Flags, Alpha, Format byte }

const (
	notifLife    = 20 * time.Second
	notifFade    = 900 * time.Millisecond
	notifMax     = 10
	notifGap     = 6
	notifClass   = "CotwTrackerNotif"
	notifExStyle = 0x00080000 | 0x00000020 | 0x00000008 | 0x00000080 | 0x08000000 // LAYERED|TRANSPARENT|TOPMOST|TOOLWINDOW|NOACTIVATE
)

type bubble struct {
	hwnd, dc, bmp, old uintptr
	w, h               int32
	x, y               int32
	alpha              byte
	born, fadeAt       time.Time
}

type notifier struct {
	ui      *winUI
	list    []*bubble
	class   bool
	active  atomic.Bool
	started bool
}

func (n *notifier) register() bool {
	if n.class {
		return true
	}
	h, _, _ := pGetModuleHandle.Call(0)
	name, _ := syscall.UTF16PtrFromString(notifClass)
	wc := wndClassEx{WndProc: pDefWindowProc.Addr(), Instance: h, ClassName: name}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	r, _, _ := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	n.class = r != 0
	return n.class
}

// area renvoie le coin en haut à gauche où empiler les bulles (écran du jeu, sous la petite fenêtre si elle y est).
func (n *notifier) area() (int32, int32) {
	fg, _, _ := pGetForegroundWindow.Call()
	if fg == 0 || fg == n.ui.hwnd {
		fg = n.ui.hwnd
	}
	mon, _, _ := pMonitorFromWindow.Call(fg, 1) // MONITOR_DEFAULTTOPRIMARY
	var mi monitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	pGetMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&mi)))
	x, y := mi.Monitor.L+12, mi.Monitor.T+12
	if n.ui.compct && n.ui.visible() {
		var r rect
		pGetWindowRect.Call(n.ui.hwnd, uintptr(unsafe.Pointer(&r)))
		if r.L < mi.Monitor.L+400 && r.T < mi.Monitor.T+200 && r.R > mi.Monitor.L && r.B > mi.Monitor.T {
			x, y = r.L, r.B+notifGap // la petite fenêtre est en haut à gauche : les bulles se mettent dessous
		}
	}
	return x, y
}

func (n *notifier) layout() {
	x, y := n.area()
	for _, b := range n.list {
		b.x, b.y = x, y
		n.paint(b)
		y += b.h + notifGap
	}
}

func (n *notifier) paint(b *bubble) {
	screen, _, _ := pGetDC.Call(0)
	pt := point{b.x, b.y}
	sz := size{b.w, b.h}
	src := point{}
	bf := blendFunc{0, 0, b.alpha, 1} // AC_SRC_OVER, AC_SRC_ALPHA
	pUpdateLayeredWindow.Call(b.hwnd, screen, uintptr(unsafe.Pointer(&pt)), uintptr(unsafe.Pointer(&sz)),
		b.dc, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&bf)), 2) // ULW_ALPHA
	pReleaseDC.Call(0, screen)
}

func (n *notifier) destroy(b *bubble) {
	pDestroyWindow.Call(b.hwnd)
	pSelectObject.Call(b.dc, b.old)
	pDeleteObject.Call(b.bmp)
	pDeleteDC.Call(b.dc)
}

// add affiche une nouvelle bulle à partir d'une image PNG (base64).
func (n *notifier) add(pngB64 string) {
	raw, err := base64.StdEncoding.DecodeString(pngB64)
	if err != nil {
		return
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil || !n.register() {
		return
	}
	bnd := img.Bounds()
	w, h := int32(bnd.Dx()), int32(bnd.Dy())
	if w <= 0 || h <= 0 || w > 4000 || h > 1000 {
		return
	}
	nrgba := image.NewNRGBA(image.Rect(0, 0, int(w), int(h)))
	draw.Draw(nrgba, nrgba.Bounds(), img, bnd.Min, draw.Src)

	bi := bitmapInfoHeader{Width: w, Height: -h, Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	screen, _, _ := pGetDC.Call(0)
	dc, _, _ := pCreateCompatibleDC.Call(screen)
	pReleaseDC.Call(0, screen)
	var bits unsafe.Pointer
	bmp, _, _ := pCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		pDeleteDC.Call(dc)
		return
	}
	dst := unsafe.Slice((*byte)(bits), int(w*h*4))
	for i := 0; i < int(w*h); i++ { // RGBA -> BGRA prémultiplié
		r, g, bl, a := uint32(nrgba.Pix[i*4]), uint32(nrgba.Pix[i*4+1]), uint32(nrgba.Pix[i*4+2]), uint32(nrgba.Pix[i*4+3])
		dst[i*4] = byte(bl * a / 255)
		dst[i*4+1] = byte(g * a / 255)
		dst[i*4+2] = byte(r * a / 255)
		dst[i*4+3] = byte(a)
	}
	old, _, _ := pSelectObject.Call(dc, bmp)

	cls, _ := syscall.UTF16PtrFromString(notifClass)
	hinst, _, _ := pGetModuleHandle.Call(0)
	hwnd, _, _ := pCreateWindowEx.Call(notifExStyle, uintptr(unsafe.Pointer(cls)), 0, 0x80000000, // WS_POPUP
		0, 0, uintptr(w), uintptr(h), 0, 0, hinst, 0)
	if hwnd == 0 {
		pSelectObject.Call(dc, old)
		pDeleteObject.Call(bmp)
		pDeleteDC.Call(dc)
		return
	}
	now := time.Now()
	b := &bubble{hwnd: hwnd, dc: dc, bmp: bmp, old: old, w: w, h: h, alpha: 255, born: now}
	n.list = append(n.list, b)
	// trop de bulles : les plus anciennes s'effacent tout de suite
	for i := 0; i < len(n.list)-notifMax; i++ {
		if n.list[i].fadeAt.IsZero() {
			n.list[i].fadeAt = now
		}
	}
	n.layout()
	pShowWindow.Call(hwnd, 4) // SW_SHOWNOACTIVATE
	pSetWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, 0x0001|0x0002|0x0010)
	n.start()
}

// clear retire toutes les bulles d'un coup.
func (n *notifier) clear() {
	for _, b := range n.list {
		n.destroy(b)
	}
	n.list = nil
	n.active.Store(false)
}

func (n *notifier) start() {
	n.active.Store(true)
	if n.started {
		return
	}
	n.started = true
	go func() {
		for {
			time.Sleep(40 * time.Millisecond)
			if n.active.Load() {
				n.ui.w.Dispatch(n.tick)
			}
		}
	}()
}

// tick : fondu des bulles arrivées en fin de vie (appelé sur le fil de la fenêtre).
func (n *notifier) tick() {
	now := time.Now()
	keep := n.list[:0]
	removed := false
	for _, b := range n.list {
		if b.fadeAt.IsZero() && now.Sub(b.born) >= notifLife {
			b.fadeAt = now
		}
		if !b.fadeAt.IsZero() {
			p := float64(now.Sub(b.fadeAt)) / float64(notifFade)
			if p >= 1 {
				n.destroy(b)
				removed = true
				continue
			}
			b.alpha = byte(255 * (1 - p))
			n.paint(b)
		}
		keep = append(keep, b)
	}
	n.list = keep
	if removed {
		n.layout()
	}
	if len(n.list) == 0 {
		n.active.Store(false)
	}
}
