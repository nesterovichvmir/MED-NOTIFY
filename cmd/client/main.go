package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"med-notify-client/internal/autostart"
	"med-notify-client/internal/certificate"
	"med-notify-client/internal/connection"
	"med-notify-client/internal/instance"
	"med-notify-client/internal/notification"
	"med-notify-client/internal/storage"
	"med-notify-client/internal/tray"
	"med-notify-client/internal/ui"
)

type appController struct {
	app             fyne.App
	systemTray      *tray.Tray
	setupWindow     fyne.Window
	mainWindow      fyne.Window
	cancel          context.CancelFunc
	cfg             *storage.Config
	resetInProgress bool
}

func main() {
	acquired, err := instance.Acquire()
	if err != nil || !acquired {
		return
	}
	defer instance.Release()

	a := app.NewWithID("ru.cardio32.mednotify")
	controller := &appController{app: a}

	installed, err := certificate.IsInstalled()

	if err == nil && installed {
		cfg, loadErr := storage.Load()

		if loadErr != nil {
			showErrorWindow(a, loadErr.Error())
		} else if cfg != nil {
			controller.startRegisteredApp(cfg)
		} else {
			controller.showSetupWindow()
		}
	} else {
		showCertificateWindow(a, err, controller.showSetupWindow)
	}

	a.Run()
}

func (c *appController) ensureTray(w fyne.Window) error {
	if c.systemTray == nil {
		systemTray, err := tray.New(
			c.app,
			w,
			c.resetRegistration,
			c.quit,
		)
		if err != nil {
			return err
		}
		c.systemTray = systemTray
		return nil
	}

	return c.systemTray.SetWindow(w)
}

func (c *appController) showSetupWindow() {
	if c.setupWindow == nil {
		c.setupWindow = ui.NewSetupWindow(c.app, c.onRegistered)
	}

	if err := c.ensureTray(c.setupWindow); err != nil {
		dialog.ShowError(err, c.setupWindow)
	}

	c.setupWindow.Show()
	c.setupWindow.RequestFocus()
}

func (c *appController) onRegistered() {
	cfg, err := storage.Load()
	if err != nil {
		dialog.ShowError(err, c.setupWindow)
		return
	}

	if cfg == nil {
		dialog.ShowError(
			errors.New("настройки регистрации не найдены"),
			c.setupWindow,
		)
		return
	}

	c.setupWindow.Hide()
	c.startRegisteredApp(cfg)
}

func (c *appController) startRegisteredApp(cfg *storage.Config) {
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}

	w := c.app.NewWindow("Уведомления")
	w.Resize(fyne.NewSize(420, 200))

	title := widget.NewLabelWithStyle(
		"Компьютер зарегистрирован",
		fyne.TextAlignCenter,
		fyne.TextStyle{Bold: true},
	)

	employee := widget.NewLabel("Сотрудник: " + cfg.FIO)
	status := widget.NewLabel("Подключение к серверу...")

	w.SetContent(container.NewVBox(
		title,
		widget.NewSeparator(),
		employee,
		status,
	))

	if err := c.ensureTray(w); err != nil {
		w.SetContent(container.NewVBox(
			widget.NewLabel("Не удалось запустить системный трей."),
			widget.NewLabel(err.Error()),
			widget.NewButton("Выход", c.quit),
		))
		w.Show()
		return
	}

	c.mainWindow = w
	c.cfg = cfg

	if err := autostart.Enable(); err != nil {
		status.SetText("Не удалось включить автозапуск: " + err.Error())
	}

	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel

	go runConnectionLoop(ctx, c.app, status, c.systemTray, cfg)
}

func (c *appController) resetRegistration() {
	if c.cfg == nil || c.mainWindow == nil || c.resetInProgress {
		return
	}

	dialog.ShowConfirm(
		"Сброс регистрации",
		"Сбросить регистрацию этого компьютера на сервере? После сброса потребуется повторная регистрация.",
		func(confirmed bool) {
			if !confirmed {
				return
			}

			c.resetInProgress = true
			cfg := c.cfg
			window := c.mainWindow

			go func() {
				resetErr := connection.ResetRegistration(
					cfg.ServerURL,
					cfg.ClientKey,
				)

				if resetErr == nil {
					resetErr = storage.Delete()
					if resetErr != nil {
						resetErr = fmt.Errorf(
							"сервер сбросил регистрацию, но локальный файл настроек удалить не удалось: %w",
							resetErr,
						)
					}
				}

				fyne.Do(func() {
					c.resetInProgress = false

					if resetErr != nil {
						dialog.ShowError(resetErr, window)
						return
					}

					if c.cancel != nil {
						c.cancel()
						c.cancel = nil
					}

					c.cfg = nil
					c.mainWindow = nil
					window.Hide()

					c.showSetupWindow()
				})
			}()
		},
		c.mainWindow,
	)
}

func (c *appController) quit() {
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}

	c.app.Quit()
}

func showCertificateWindow(
	a fyne.App,
	checkErr error,
	onInstalled func(),
) {
	w := a.NewWindow("Уведомления")
	w.Resize(fyne.NewSize(440, 220))

	title := widget.NewLabelWithStyle(
		"Первоначальная настройка",
		fyne.TextAlignCenter,
		fyne.TextStyle{Bold: true},
	)

	status := widget.NewLabel(
		"Для защищённого подключения необходимо установить корневой сертификат.",
	)

	if checkErr != nil {
		status.SetText("Не удалось проверить сертификат: " + checkErr.Error())
	}

	installButton := widget.NewButton("Установить сертификат", nil)

	if checkErr != nil {
		installButton.Disable()
	}

	installButton.OnTapped = func() {
		installButton.Disable()
		installButton.SetText("Установка...")

		go func() {
			installErr := certificate.Install()

			fyne.Do(func() {
				if installErr != nil {
					status.SetText("Не удалось установить сертификат.")
					installButton.SetText("Повторить установку")
					installButton.Enable()
					return
				}

				w.Close()
				onInstalled()
			})
		}()
	}

	w.SetContent(container.NewVBox(
		title,
		widget.NewSeparator(),
		status,
		widget.NewLabel(
			"Windows запросит подтверждение администратора только для установки сертификата.",
		),
		installButton,
	))

	w.Show()
}

func showErrorWindow(a fyne.App, message string) {
	w := a.NewWindow("Уведомления")
	w.Resize(fyne.NewSize(420, 180))

	w.SetContent(container.NewVBox(
		widget.NewLabel("Не удалось загрузить настройки."),
		widget.NewLabel(message),
		widget.NewButton("Закрыть", func() {
			a.Quit()
		}),
	))

	w.Show()
}

func runConnectionLoop(
	ctx context.Context,
	a fyne.App,
	status *widget.Label,
	systemTray *tray.Tray,
	cfg *storage.Config,
) {
	for {
		if ctx.Err() != nil {
			return
		}

		fyne.Do(func() {
			status.SetText("Подключение к серверу...")
		})

		err := connection.RunWebSocketWithCounter(
			ctx,
			cfg.ServerURL,
			cfg.ClientKey,
			func(n connection.NotificationMessage) error {
				return showNotificationOnUI(a, n)
			},
			func(count int) {
				fyne.Do(func() {
					if updateErr := systemTray.UpdateCounter(count); updateErr != nil {
						status.SetText("Не удалось обновить счётчик: " + updateErr.Error())
					}
				})
			},
			func() {
				fyne.Do(func() {
					status.SetText("Подключено к серверу")
				})
			},
		)

		if ctx.Err() != nil {
			return
		}

		fyne.Do(func() {
			status.SetText(
				"Нет связи с сервером. Повторное подключение через 5 секунд.",
			)
		})

		_ = err

		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func showNotificationOnUI(
	a fyne.App,
	n connection.NotificationMessage,
) error {
	result := make(chan error, 1)

	fyne.Do(func() {
		result <- notification.Show(a, n.Title, n.Message)
	})

	return <-result
}
