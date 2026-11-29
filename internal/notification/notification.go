//go:build !windows

package notification

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
)

// Show отображает системное уведомление Windows.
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

	a.SendNotification(&fyne.Notification{
		Title:   title,
		Content: message,
	})

	return nil
}
