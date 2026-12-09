//go:build windows

package notification

import (
	"fmt"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

const (
	windowWidth   = 420
	windowHeight  = 180
	windowGap     = 10
	windowMargin  = 12
	bottomMargin  = 82
)

type notificationWindow struct {
	window fyne.Window
	hwnd   uintptr
}

var (
	windowsMu sync.Mutex
	windows   []*notificationWindow
	windowID  uint64

	user32 = syscall.NewLazyDLL("user32.dll")

	procFindWindowW           = user32.NewProc("FindWindowW")
	procSetWindowPos          = user32.NewProc("SetWindowPos")
	procSystemParametersInfoW = user32.NewProc("SystemParametersInfoW")
	procGetDpiForWindow       = user32.NewProc("GetDpiForWindow")
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

func findWindow(title string) uintptr {
	ptr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return 0
	}
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(ptr)))
	return hwnd
}

func moveWindow(hwnd uintptr, x, y int32) {
	if hwnd == 0 {
		return
	}
	procSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), 0, 0, 0x0001|0x0004|0x0010)
}

func repositionWindows() {
	var rect winRect
	result, _, _ := procSystemParametersInfoW.Call(
		0x0030, 0, uintptr(unsafe.Pointer(&rect)), 0,
	)
	if result == 0 {
		return
	}

	for i, item := range windows {
		if item.hwnd == 0 {
			continue
		}
		dpi := uintptr(96)
		if value, _, _ := procGetDpiForWindow.Call(item.hwnd); value != 0 {
			dpi = value
		}
		scale := float64(dpi) / 96.0
		width := int32(float64(windowWidth+windowMargin) * scale)
		height := int32(float64(windowHeight+windowGap) * scale)
		bottom := int32(float64(bottomMargin) * scale)
		x := rect.Right - width
		y := rect.Bottom - height - bottom - int32(i)*height
		if y < rect.Top {
			y = rect.Top
		}
		moveWindow(item.hwnd, x, y)
	}
}

func removeWindow(target *notificationWindow) {
	windowsMu.Lock()
	defer windowsMu.Unlock()
	for i, item := range windows {
		if item == target {
			windows = append(windows[:i], windows[i+1:]...)
			break
		}
	}
	repositionWindows()
}

// Show displays a persistent notification window stacked above earlier notifications.
func Show(a fyne.App, title, message string) error {
	if a == nil {
		return fmt.Errorf("приложение не инициализировано")
	}
	title = strings.TrimSpace(title)
	message = strings.TrimSpace(message)
	if title == "" {
		title = "Новое уведомление"
	}
	if message == "" {
		return fmt.Errorf("текст уведомления отсутствует")
	}

	windowsMu.Lock()
	windowID++
	id := windowID
	windowsMu.Unlock()

	nativeTitle := title + strings.Repeat("\u200B", int(id))
	window := a.NewWindow(nativeTitle)
	window.SetTitle(nativeTitle)
	window.SetFixedSize(true)
	window.Resize(fyne.NewSize(windowWidth, windowHeight))
	window.SetPadded(true)

	titleLabel := widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	messageLabel := widget.NewLabel(message)
	messageLabel.Wrapping = fyne.TextWrapWord
	closeButton := widget.NewButton("Закрыть", func() { window.Close() })

	window.SetContent(container.NewPadded(container.NewVBox(
		titleLabel,
		widget.NewSeparator(),
		messageLabel,
		closeButton,
	)))

	item := &notificationWindow{window: window}
	window.SetOnClosed(func() { removeWindow(item) })
	window.Show()
	item.hwnd = findWindow(nativeTitle)

	windowsMu.Lock()
	windows = append(windows, item)
	repositionWindows()
	windowsMu.Unlock()
	return nil
}
