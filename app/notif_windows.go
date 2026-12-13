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
// Le raccourci est géré sur un fil Windows à part, avec sa propre file de messages.
// Deux voies :
//  1. RegisterHotKey : marche partout… sauf dans les jeux qui bloquent les raccourcis des
//     autres applications (c'est le cas de theHunter).
//  2. Entrée « brute » du clavier (Raw Input) : seulement quand le jeu est au premier plan,
//     et le tracker ne regarde que la touche choisie et Ctrl / Alt / Maj.
// Les deux voies ne déclenchent qu'une fois par appui.

var (
	pGetCurrentThreadId       = kernel32.NewProc("GetCurrentThreadId")
	pPeekMessage              = user32.NewProc("PeekMessageW")
	pGetMessage               = user32.NewProc("GetMessageW")
	pPostThreadMessage        = user32.NewProc("PostThreadMessageW")
	pDispatchMessage          = user32.NewProc("DispatchMessageW")
	pRegisterRawInputDevices  = user32.NewProc("RegisterRawInputDevices")
	pGetRawInputData          = user32.NewProc("GetRawInputData")
	pGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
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

type rawInputDevice struct {
	UsagePage uint16
	Usage     uint16
	Flags     uint32
	Target    uintptr
}

const (
	hkSet       = 0x8000 + 0x41 // WM_APP + 0x41 : (dés)enregistrer le raccourci
	hkSinkClass = "CotwTrackerKeys"
)

type hotkeyThread struct {
	tid  uint32
	res  chan bool
	sink uintptr // fenêtre invisible qui reçoit l'entrée brute du clavier
	raw  bool
	mods int
	key  int
	down map[uint16]bool
	last time.Time
	game struct {
		pid uint32
		at  time.Time
	}
}

func startHotkeyThread(onPress func()) *hotkeyThread {
	h := &hotkeyThread{res: make(chan bool, 1), down: map[uint16]bool{}}
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		tid, _, _ := pGetCurrentThreadId.Call()
		h.tid = uint32(tid)
		var m winMsg
		pPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0) // crée la file de messages du fil
		h.sink = makeSinkWindow()
		close(ready)
		fire := func() {
			if time.Since(h.last) < 400*time.Millisecond {
				return // déjà déclenché par l'autre voie
			}
			h.last = time.Now()
			onPress()
		}
		for {
			r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			switch m.Message {
			case 0x0312: // WM_HOTKEY
				fire()
				continue
			case 0x00FF: // WM_INPUT
				if h.rawKey(m.LParam) {
					fire()
				}
			case hkSet:
				pUnregisterHotKey.Call(0, 1)
				h.setRaw(false)
				ok := true
				if m.WParam != 0 {
					h.mods, h.key = int(m.WParam&7), int(m.LParam)
					r, _, _ := pRegisterHotKey.Call(0, 1, m.WParam, m.LParam)
					ok = r != 0
					h.setRaw(true)
				}
				h.res <- ok
				continue
			}
			if m.HWnd != 0 {
				pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
			}
		}
	}()
	<-ready
	return h
}

func makeSinkWindow() uintptr {
	hinst, _, _ := pGetModuleHandle.Call(0)
	name, _ := syscall.UTF16PtrFromString(hkSinkClass)
	wc := wndClassEx{WndProc: pDefWindowProc.Addr(), Instance: hinst, ClassName: name}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0,
		^uintptr(2), 0, hinst, 0) // HWND_MESSAGE : fenêtre de messages seulement
	return hwnd
}

// setRaw active ou coupe la réception de l'entrée brute du clavier.
func (h *hotkeyThread) setRaw(on bool) {
	if on == h.raw || h.sink == 0 {
		return
	}
	d := rawInputDevice{UsagePage: 1, Usage: 6} // clavier
	if on {
		d.Flags, d.Target = 0x100, h.sink // RIDEV_INPUTSINK : même quand le jeu est au premier plan
	} else {
		d.Flags = 0x1 // RIDEV_REMOVE
	}
	r, _, _ := pRegisterRawInputDevices.Call(uintptr(unsafe.Pointer(&d)), 1, unsafe.Sizeof(d))
	if r != 0 {
		h.raw = on
	}
	if !on {
		h.down = map[uint16]bool{}
	}
}

// gameInFront : le jeu est-il la fenêtre active ? (le PID du jeu est gardé quelques secondes)
func (h *hotkeyThread) gameInFront() bool {
	fg, _, _ := pGetForegroundWindow.Call()
	if fg == 0 {
		return false
	}
	var pid uint32
	pGetWindowThreadProcessId.Call(fg, uintptr(unsafe.Pointer(&pid)))
	if time.Since(h.game.at) > 5*time.Second {
		_, h.game.pid, _ = gameProc()
		h.game.at = time.Now()
	}
	return pid != 0 && pid == h.game.pid
}

// rawKey lit un message WM_INPUT : vrai si c'est l'appui sur le raccourci, jeu au premier plan.
func (h *hotkeyThread) rawKey(lp uintptr) bool {
	var buf [64]byte
	sz := uint32(len(buf))
	const hdr = 8 + 2*unsafe.Sizeof(uintptr(0))                                                                           // RAWINPUTHEADER (24 octets en 64 bits)
	r, _, _ := pGetRawInputData.Call(lp, 0x10000003, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&sz)), hdr) // RID_INPUT
	if int32(r) <= 0 || *(*uint32)(unsafe.Pointer(&buf[0])) != 1 {                                                        // RIM_TYPEKEYBOARD
		return false
	}
	vk := *(*uint16)(unsafe.Pointer(&buf[hdr+6]))
	msg := *(*uint32)(unsafe.Pointer(&buf[hdr+8]))
	switch vk {
	case 0xA0, 0xA1:
		vk = 0x10 // Maj gauche / droite
	case 0xA2, 0xA3:
		vk = 0x11 // Ctrl
	case 0xA4, 0xA5:
		vk = 0x12 // Alt
	}
	isDown := msg == 0x100 || msg == 0x104 // WM_KEYDOWN / WM_SYSKEYDOWN
	was := h.down[vk]
	h.down[vk] = isDown
	if !isDown || was || int(vk) != h.key {
		return false // relâchement, répétition automatique ou autre touche
	}
	mods := 0
	if h.down[0x12] {
		mods |= 1
	}
	if h.down[0x11] {
		mods |= 2
	}
	if h.down[0x10] {
		mods |= 4
	}
	return mods == h.mods && h.gameInFront()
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
	life               time.Duration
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
func (n *notifier) add(pngB64 string, lifeMs int) {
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
	life := notifLife
	if lifeMs >= 3000 && lifeMs <= 300000 {
		life = time.Duration(lifeMs) * time.Millisecond
	}
	b := &bubble{hwnd: hwnd, dc: dc, bmp: bmp, old: old, w: w, h: h, alpha: 255, born: now, life: life}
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
		if b.fadeAt.IsZero() && now.Sub(b.born) >= b.life {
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
