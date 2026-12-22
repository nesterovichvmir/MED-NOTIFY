package traycounter

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"fyne.io/fyne/v2"
)

// NewIcon creates a tray icon with the current unsigned-document count.
func NewIcon(count int64) (fyne.Resource, error) {
	if count < 0 {
		return nil, fmt.Errorf("счётчик не может быть отрицательным")
	}

	label := fmt.Sprintf("%d", count)
	if count > 99 {
		label = "99+"
	}

	const size = 64
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(
		img,
		img.Bounds(),
		&image.Uniform{C: color.RGBA{R: 35, G: 110, B: 190, A: 255}},
		image.Point{},
		draw.Src,
	)
	drawCounterText(img, label)

	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		return nil, err
	}
	return fyne.NewStaticResource("unsigned-semd-counter.png", buffer.Bytes()), nil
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

	const scale = 5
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
				draw.Draw(img, rect, &image.Uniform{C: white}, image.Point{}, draw.Src)
			}
		}
	}
}
