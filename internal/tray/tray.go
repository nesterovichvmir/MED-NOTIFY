package tray

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
)

type Tray struct {
	app     fyne.App
	window  fyne.Window
	counter int
}

func New(a fyne.App, w fyne.Window, onReset func(), onQuit func()) (*Tray, error) {
	if a == nil || w == nil {
		return nil, fmt.Errorf("не удалось создать системный трей")
	}

	desktopApp, ok := a.(desktop.App)
	if !ok {
		return nil, fmt.Errorf("системный трей не поддерживается этой платформой")
	}

	t := &Tray{
		app:    a,
		window: w,
	}

	openItem := fyne.NewMenuItem("Открыть", func() {
		t.window.Show()
		t.window.RequestFocus()
	})

	resetItem := fyne.NewMenuItem("Сбросить регистрацию компьютера", onReset)

	quitItem := fyne.NewMenuItem("Выход", onQuit)
	quitItem.IsQuit = true

	menu := fyne.NewMenu(
		"Уведомления",
		openItem,
		fyne.NewMenuItemSeparator(),
		resetItem,
		fyne.NewMenuItemSeparator(),
		quitItem,
	)

	desktopApp.SetSystemTrayMenu(menu)
	desktopApp.SetSystemTrayWindow(w)

	if err := t.UpdateCounter(0); err != nil {
		return nil, err
	}

	return t, nil
}

// SetWindow переключает окно, открываемое из системного трея.
func (t *Tray) SetWindow(w fyne.Window) error {
	if t == nil || w == nil {
		return fmt.Errorf("не удалось переключить окно системного трея")
	}

	desktopApp, ok := t.app.(desktop.App)
	if !ok {
		return fmt.Errorf("системный трей недоступен")
	}

	t.window = w
	desktopApp.SetSystemTrayWindow(w)

	return nil
}

func (t *Tray) UpdateCounter(count int) error {
	if count < 0 {
		return fmt.Errorf("счётчик не может быть отрицательным")
	}

	t.counter = count

	desktopApp, ok := t.app.(desktop.App)
	if !ok {
		return fmt.Errorf("системный трей недоступен")
	}

	icon, err := createCounterIcon(count)
	if err != nil {
		return err
	}

	desktopApp.SetSystemTrayIcon(icon)
	return nil
}

func createCounterIcon(count int) (fyne.Resource, error) {
	const size = 64

	img := image.NewRGBA(image.Rect(0, 0, size, size))

	draw.Draw(
		img,
		img.Bounds(),
		&image.Uniform{C: color.RGBA{R: 35, G: 110, B: 190, A: 255}},
		image.Point{},
		draw.Src,
	)

	label := fmt.Sprintf("%d", count)
	if count > 99 {
		label = "99+"
	}

	drawCounterText(img, label)

	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		return nil, err
	}

	return fyne.NewStaticResource("counter.png", buffer.Bytes()), nil
}

func drawCounterText(img *image.RGBA, text string) {
	font := map[rune][]string{
		'0': {"111", "101", "101", "101", "111"},
		'1': {"010", "110", "010", "010", "111"},
		'2': {"111", "001", "111", "100", "111"},
		'3': {"111", "001", "111", "001", "111"},
		'4': {"101", "101", "111", "001", "001"},
		'5': {"111", "100", "111", "001", "111"},
		'6': {"111", "100", "111", "101", "111"},
		'7': {"111", "001", "010", "010", "010"},
		'8': {"111", "101", "111", "101", "111"},
		'9': {"111", "101", "111", "001", "111"},
		'+': {"000", "010", "111", "010", "000"},
	}

	const scale = 8
	const charWidth = 3
	const spacing = 1

	width := len([]rune(text))*(charWidth+spacing)*scale - spacing*scale
	startX := (img.Bounds().Dx() - width) / 2
	startY := (img.Bounds().Dy() - 5*scale) / 2

	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}

	for index, char := range []rune(text) {
		pattern, exists := font[char]
		if !exists {
			continue
		}

		for y, row := range pattern {
			for x, pixel := range row {
				if pixel != '1' {
					continue
				}

				rect := image.Rect(
					startX+(index*(charWidth+spacing)+x)*scale,
					startY+y*scale,
					startX+(index*(charWidth+spacing)+x+1)*scale,
					startY+(y+1)*scale,
				)

				draw.Draw(
					img,
					rect,
					&image.Uniform{C: white},
					image.Point{},
					draw.Src,
				)
			}
		}
	}
}
