//go:build linux

package notification

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

const (
	windowWidth  = 420
	windowHeight = 180
	windowGap    = 10
	windowMargin = 12
	bottomMargin = 82
)

type notificationWindow struct {
	window fyne.Window
}

var (
	windowsMu sync.Mutex
	windows   []*notificationWindow
	windowID  uint64
	xrandrRE  = regexp.MustCompile(`current\s+(\d+)\s+x\s+(\d+)`)
	xdpyRE    = regexp.MustCompile(`dimensions:\s*(\d+)x(\d+)`)
)

func screenSize() (int, int, error) {
	if output, err := exec.Command("xrandr", "--current").Output(); err == nil {
		if match := xrandrRE.FindStringSubmatch(string(output)); len(match) == 3 {
			width, _ := strconv.Atoi(match[1])
			height, _ := strconv.Atoi(match[2])
			if width > 0 && height > 0 {
				return width, height, nil
			}
		}
	}

	if output, err := exec.Command("xdpyinfo").Output(); err == nil {
		if match := xdpyRE.FindStringSubmatch(string(output)); len(match) == 3 {
			width, _ := strconv.Atoi(match[1])
			height, _ := strconv.Atoi(match[2])
			if width > 0 && height > 0 {
				return width, height, nil
			}
		}
	}

	return 0, 0, fmt.Errorf("не удалось определить размер экрана: установите xrandr или xdpyinfo и проверьте графическую сессию X11")
}

func repositionWindows() {
	width, height, err := screenSize()
	if err != nil {
		return
	}

	for i, item := range windows {
		x := width - windowWidth - windowMargin
		y := height - bottomMargin - windowHeight - i*(windowHeight+windowGap)
		if y < 0 {
			y = 0
		}
		item.window.Move(fyne.NewPos(float32(x), float32(y)))
	}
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

	window := a.NewWindow(title + strings.Repeat("\u200B", int(id)))
	window.SetFixedSize(true)
	window.Resize(fyne.NewSize(windowWidth, windowHeight))
	window.SetPadded(true)

	titleLabel := widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	messageLabel := widget.NewLabel(message)
	messageLabel.Wrapping = fyne.TextWrapWord

	closeButton := widget.NewButton("Закрыть", func() {
		window.Close()
	})

	window.SetContent(container.NewPadded(container.NewVBox(
		titleLabel,
		widget.NewSeparator(),
		messageLabel,
		closeButton,
	)))

	item := &notificationWindow{window: window}
	window.SetOnClosed(func() {
		windowsMu.Lock()
		for i, current := range windows {
			if current == item {
				windows = append(windows[:i], windows[i+1:]...)
				break
			}
		}
		repositionWindows()
		windowsMu.Unlock()
	})

	window.Show()
	windowsMu.Lock()
	windows = append(windows, item)
	repositionWindows()
	windowsMu.Unlock()
	return nil
}
