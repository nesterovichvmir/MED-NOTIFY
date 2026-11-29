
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

func main() {
	acquired, err := instance.Acquire()
	if err != nil {
		return
	}
	if !acquired {
		return
	}
	defer instance.Release()

	a := app.NewWithID("ru.cardio32.mednotify")

	installed, err := certificate.IsInstalled()

	if err == nil && installed {
		cfg, loadErr := storage.Load()

		if loadErr != nil {
			showErrorWindow(a, loadErr.Error())
			a.Run()
			return
		}

		if cfg != nil {
			startRegisteredApp(a, cfg)
			a.Run()
			return
		}

		showSetupWindow(a)
		a.Run()
		return
	}

	showCertificateWindow(a, err)
	a.Run()
}

func showCertificateWindow(a fyne.App, checkErr error) {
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
				showSetupWindow(a)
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

func showSetupWindow(a fyne.App) {
	var setupWindow fyne.Window

	setupWindow = ui.NewSetupWindow(a, func() {
		cfg, err := storage.Load()
		if err != nil {
			dialog.ShowError(err, setupWindow)
			return
		}

		if cfg == nil {
			dialog.ShowError(
				errors.New("настройки регистрации не найдены"),
				setupWindow,
			)
			return
		}

		setupWindow.Close()
		startRegisteredApp(a, cfg)
	})

	setupWindow.Show()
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

func startRegisteredApp(a fyne.App, cfg *storage.Config) {
	w := a.NewWindow("Уведомления")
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

	ctx, cancel := context.WithCancel(context.Background())

	resetInProgress := false

	systemTray, trayErr := tray.New(
		a,
		w,
		func() {
			if resetInProgress {
				return
			}

			dialog.ShowConfirm(
				"Сброс регистрации",
				"Сбросить регистрацию этого компьютера на сервере? После сброса потребуется повторная регистрация.",
				func(confirmed bool) {
					if !confirmed {
						return
					}

					resetInProgress = true

					go func() {
						resetErr := connection.ResetRegistration(
							cfg.ServerURL,
							cfg.ClientKey,
						)

						if resetErr == nil {
							resetErr = storage.Delete()
							if resetErr != nil {
								resetErr = fmt.Errorf(
									"сервер уже сбросил регистрацию, но локальный файл настроек удалить не удалось: %w. Файл находится в %%APPDATA%%\\Уведомления\\config.json",
									resetErr,
								)
							}
						}

						fyne.Do(func() {
							if resetErr != nil {
								resetInProgress = false
								dialog.ShowError(resetErr, w)
								return
							}

							cancel()
							a.Quit()
						})
					}()
				},
				w,
			)
		},
		func() {
			cancel()
			a.Quit()
		},
	)

	if trayErr != nil {
		cancel()

		w.SetContent(container.NewVBox(
			widget.NewLabel("Не удалось запустить системный трей."),
			widget.NewLabel(trayErr.Error()),
			widget.NewButton("Выход", func() {
				a.Quit()
			}),
		))

		w.Show()
		return
	}

	if err := autostart.Enable(); err != nil {
		status.SetText("Не удалось включить автозапуск: " + err.Error())
	}

	w.SetCloseIntercept(func() {
		w.Hide()
	})

	go runConnectionLoop(ctx, a, status, systemTray, cfg)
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
