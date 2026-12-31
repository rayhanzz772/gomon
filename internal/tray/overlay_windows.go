//go:build windows

package tray

import (
	"context"
	"fmt"
	"log"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Overlay taskbar: window popup transparan (color key) yang menempel di kiri
// area tray dan menampilkan "CPU 24% | RAM 68% | SSD 42%".

const (
	wmCreate         = 0x0001
	wmDestroy        = 0x0002
	wmPaint          = 0x000F
	wmClose          = 0x0010
	wmEraseBkgnd     = 0x0014
	wmSettingChange  = 0x001A
	wmDisplayChange  = 0x007E
	wmNCHitTest      = 0x0084
	wmTimer          = 0x0113
	wsPopup          = 0x80000000
	wsExTopmost      = 0x00000008
	wsExTransparent  = 0x00000020
	wsExToolWindow   = 0x00000080
	wsExLayered      = 0x00080000
	wsExNoActivate   = 0x08000000
	lwaColorKey      = 0x00000001
	swpNoActivate    = 0x0010
	swpShowWindow    = 0x0040
	dtCenter         = 0x00000001
	dtVCenter        = 0x00000004
	dtSingleLine     = 0x00000020
	dtNoPrefix       = 0x00000800
	timerID          = 1
	overlayHeight    = 28
	overlayPadding   = 24
	overlayClassName = "GomonTaskbarOverlay"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	pGetModuleHandleW       = kernel32.NewProc("GetModuleHandleW")
	pRegisterClassExW       = user32.NewProc("RegisterClassExW")
	pCreateWindowExW        = user32.NewProc("CreateWindowExW")
	pDefWindowProcW         = user32.NewProc("DefWindowProcW")
	pGetMessageW            = user32.NewProc("GetMessageW")
	pTranslateMessage       = user32.NewProc("TranslateMessage")
	pDispatchMessageW       = user32.NewProc("DispatchMessageW")
	pPostQuitMessage        = user32.NewProc("PostQuitMessage")
	pPostMessageW           = user32.NewProc("PostMessageW")
	pDestroyWindow          = user32.NewProc("DestroyWindow")
	pInvalidateRect         = user32.NewProc("InvalidateRect")
	pFindWindowW            = user32.NewProc("FindWindowW")
	pFindWindowExW          = user32.NewProc("FindWindowExW")
	pGetWindowRect          = user32.NewProc("GetWindowRect")
	pSetWindowPos           = user32.NewProc("SetWindowPos")
	pSetLayeredWindowAttrs  = user32.NewProc("SetLayeredWindowAttributes")
	pBeginPaint             = user32.NewProc("BeginPaint")
	pEndPaint               = user32.NewProc("EndPaint")
	pGetClientRect          = user32.NewProc("GetClientRect")
	pGetDC                  = user32.NewProc("GetDC")
	pReleaseDC              = user32.NewProc("ReleaseDC")
	pSetTimer               = user32.NewProc("SetTimer")
	pLoadCursorW            = user32.NewProc("LoadCursorW")
	pRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	pDrawTextW              = user32.NewProc("DrawTextW")
	pCreateFontW            = gdi32.NewProc("CreateFontW")
	pCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pSetBkMode              = gdi32.NewProc("SetBkMode")
	pSetTextColor           = gdi32.NewProc("SetTextColor")
	pFillRect               = user32.NewProc("FillRect")
	pGetTextExtentPoint32W  = gdi32.NewProc("GetTextExtentPoint32W")
)

type winPoint struct {
	X, Y int32
}

type winMsg struct {
	Hwnd     windows.Handle
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       winPoint
	LPrivate uint32
}

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     windows.Handle
	HIcon         windows.Handle
	HCursor       windows.Handle
	HbrBackground windows.Handle
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       windows.Handle
}

type paintStruct struct {
	Hdc         windows.Handle
	FErase      int32
	RcPaint     windows.Rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type winSize struct {
	Cx, Cy int32
}

type overlayState struct {
	metrics           MetricsProvider
	interval          time.Duration
	hwnd              windows.Handle
	font              uintptr
	keyBrush          uintptr
	keyColor          uint32
	textColor         uint32
	text              string
	taskbarCreatedMsg uint32
}

var overlay = &overlayState{}

var overlayWndProc = windows.NewCallback(func(hwnd windows.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	return overlay.handleMessage(hwnd, msg, wParam, lParam)
})

// RunOverlay menjalankan overlay taskbar di thread OS sendiri sampai ctx dibatalkan.
func RunOverlay(ctx context.Context, metrics MetricsProvider, interval time.Duration) {
	if interval <= 0 {
		interval = 3 * time.Second
	}
	overlay.metrics = metrics
	overlay.interval = interval

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := overlay.init(); err != nil {
		log.Printf("taskbar overlay: %v", err)
		return
	}
	defer overlay.cleanup()

	hwnd, err := overlay.createWindow()
	if err != nil {
		log.Printf("taskbar overlay: %v", err)
		return
	}
	overlay.hwnd = hwnd

	go func() {
		<-ctx.Done()
		pPostMessageW.Call(uintptr(hwnd), wmClose, 0, 0)
	}()

	var m winMsg
	for {
		ret, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (o *overlayState) init() error {
	o.keyColor = rgb(0, 0, 0)
	o.keyBrush, _, _ = pCreateSolidBrush.Call(uintptr(o.keyColor))
	if o.keyBrush == 0 {
		return fmt.Errorf("CreateSolidBrush gagal")
	}
	fontName, _ := windows.UTF16PtrFromString("Consolas")
	height := int32(-14)
	o.font, _, _ = pCreateFontW.Call(
		uintptr(height), 0, 0, 0, uintptr(600), 0, 0, 0,
		1, 0, 0, 5, 0, uintptr(unsafe.Pointer(fontName)),
	)
	if o.font == 0 {
		return fmt.Errorf("CreateFontW gagal")
	}
	return nil
}

func (o *overlayState) cleanup() {
	if o.font != 0 {
		pDeleteObject.Call(o.font)
		o.font = 0
	}
	if o.keyBrush != 0 {
		pDeleteObject.Call(o.keyBrush)
		o.keyBrush = 0
	}
	o.hwnd = 0
}

func (o *overlayState) createWindow() (windows.Handle, error) {
	hInst, _, _ := pGetModuleHandleW.Call(0)
	className, _ := windows.UTF16PtrFromString(overlayClassName)
	cursor, _, _ := pLoadCursorW.Call(0, 32512)
	wc := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		Style:         0x0003,
		LpfnWndProc:   overlayWndProc,
		HInstance:     windows.Handle(hInst),
		HCursor:       windows.Handle(cursor),
		HbrBackground: windows.Handle(o.keyBrush),
		LpszClassName: className,
	}
	atom, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return 0, fmt.Errorf("RegisterClassExW: %v", err)
	}

	taskbarCreated, _ := windows.UTF16PtrFromString("TaskbarCreated")
	msg, _, _ := pRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(taskbarCreated)))
	o.taskbarCreatedMsg = uint32(msg)

	exStyle := uintptr(wsExTopmost | wsExTransparent | wsExToolWindow | wsExLayered | wsExNoActivate)
	hwnd, _, err := pCreateWindowExW.Call(
		exStyle, uintptr(unsafe.Pointer(className)), 0, uintptr(wsPopup),
		0, 0, 240, overlayHeight, 0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return 0, fmt.Errorf("CreateWindowExW: %v", err)
	}
	pSetLayeredWindowAttrs.Call(hwnd, uintptr(o.keyColor), 255, lwaColorKey)
	return windows.Handle(hwnd), nil
}

func (o *overlayState) handleMessage(hwnd windows.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmCreate:
		pSetTimer.Call(uintptr(hwnd), timerID, uintptr(o.interval.Milliseconds()), 0)
		o.update()
		return 0
	case wmTimer:
		o.update()
		return 0
	case wmPaint:
		o.paint(hwnd)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmNCHitTest:
		return ^uintptr(0) // HTTRANSPARENT: klik tembus ke taskbar
	case wmSettingChange, wmDisplayChange:
		o.update()
		pInvalidateRect.Call(uintptr(hwnd), 0, 1)
		return 0
	case wmClose:
		pDestroyWindow.Call(uintptr(hwnd))
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	if o.taskbarCreatedMsg != 0 && msg == o.taskbarCreatedMsg {
		o.update()
		pInvalidateRect.Call(uintptr(hwnd), 0, 1)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func (o *overlayState) update() {
	if o.hwnd == 0 || o.metrics == nil {
		return
	}
	o.text = TaskbarText(o.metrics.Snapshot())
	o.textColor = taskbarTextColor()
	w := o.measure(o.text)
	x, y, ok := o.position(w, overlayHeight)
	if !ok {
		return
	}
	pSetWindowPos.Call(
		uintptr(o.hwnd), ^uintptr(0),
		uintptr(x), uintptr(y), uintptr(w), uintptr(overlayHeight),
		swpNoActivate|swpShowWindow,
	)
	pInvalidateRect.Call(uintptr(o.hwnd), 0, 1)
}

func (o *overlayState) measure(text string) int {
	u16, _ := windows.UTF16FromString(text)
	hdc, _, _ := pGetDC.Call(0)
	if hdc == 0 {
		return len(u16)*8 + overlayPadding
	}
	old, _, _ := pSelectObject.Call(hdc, o.font)
	var sz winSize
	pGetTextExtentPoint32W.Call(
		hdc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&sz)),
	)
	pSelectObject.Call(hdc, old)
	pReleaseDC.Call(0, hdc)
	w := int(sz.Cx) + overlayPadding
	if w < 120 {
		w = 120
	}
	return w
}

func (o *overlayState) position(w, h int) (int, int, bool) {
	trayClass, _ := windows.UTF16PtrFromString("Shell_TrayWnd")
	tray, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(trayClass)), 0)
	if tray == 0 {
		return 0, 0, false
	}
	var tb windows.Rect
	pGetWindowRect.Call(tray, uintptr(unsafe.Pointer(&tb)))
	tbW, tbH := int(tb.Right-tb.Left), int(tb.Bottom-tb.Top)
	if tbW <= 0 || tbH <= 0 || tbH > tbW {
		return 0, 0, false
	}

	right := int(tb.Right) - 8
	notifyClass, _ := windows.UTF16PtrFromString("TrayNotifyWnd")
	notify, _, _ := pFindWindowExW.Call(tray, 0, uintptr(unsafe.Pointer(notifyClass)), 0)
	if notify != 0 {
		var nr windows.Rect
		pGetWindowRect.Call(notify, uintptr(unsafe.Pointer(&nr)))
		if nr.Left > tb.Left && nr.Left < tb.Right {
			right = int(nr.Left) - 8
		}
	}
	x := right - w
	if x < int(tb.Left)+4 {
		x = int(tb.Left) + 4
	}
	y := int(tb.Top) + (tbH-h)/2
	if y < int(tb.Top) {
		y = int(tb.Top)
	}
	return x, y, true
}

func (o *overlayState) paint(hwnd windows.Handle) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	var rc windows.Rect
	pGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), o.keyBrush)
	if o.text != "" {
		u16, _ := windows.UTF16FromString(o.text)
		old, _, _ := pSelectObject.Call(hdc, o.font)
		pSetBkMode.Call(hdc, 1)
		pSetTextColor.Call(hdc, uintptr(o.textColor))
		pDrawTextW.Call(
			hdc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1),
			uintptr(unsafe.Pointer(&rc)),
			dtCenter|dtVCenter|dtSingleLine|dtNoPrefix,
		)
		pSelectObject.Call(hdc, old)
	}
	pEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
}

func taskbarTextColor() uint32 {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err == nil {
		defer k.Close()
		if v, _, err := k.GetIntegerValue("SystemUsesLightTheme"); err == nil && v == 1 {
			return rgb(20, 20, 20)
		}
	}
	return rgb(255, 255, 255)
}

func rgb(r, g, b uint32) uint32 {
	return r | g<<8 | b<<16
}
