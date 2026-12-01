package ui

import (
	"errors"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"med-notify-client/internal/connection"
	"med-notify-client/internal/storage"
)

func NewSetupWindow(a fyne.App, onRegistered func()) fyne.Window {
	w := a.NewWindow("Уведомления")
	w.Resize(fyne.NewSize(460, 340))

	title := widget.NewLabelWithStyle(
		"Первоначальная настройка",
		fyne.TextAlignCenter,
		fyne.TextStyle{Bold: true},
	)

	description := widget.NewLabel(
		"Введите данные для регистрации компьютера.",
	)

	fio := widget.NewEntry()
	fio.SetPlaceHolder("Фамилия И.О.")

	server := widget.NewEntry()
	server.SetPlaceHolder("https://server.example.ru:8765")

	registerButton := widget.NewButton(
		"Зарегистрировать компьютер",
		nil,
	)

	registerButton.OnTapped = func() {
		fioValue := strings.TrimSpace(fio.Text)
		serverValue := strings.TrimSpace(server.Text)

		if fioValue == "" {
			dialog.ShowInformation(
				"Не указано ФИО",
				"Введите ФИО сотрудника.",
				w,
			)
			return
		}

		if serverValue == "" {
			dialog.ShowInformation(
				"Не указан сервер",
				"Введите адрес сервера.",
				w,
			)
			return
		}

		registerButton.Disable()
		registerButton.SetText("Регистрация...")

		go func() {
			result, err := connection.Register(serverValue, fioValue)

			if errors.Is(err, connection.ErrAlreadyRegistered) {
				fyne.Do(func() {
					dialog.ShowConfirm(
						"Сотрудник уже зарегистрирован",
						"Сотрудник уже зарегистрирован на другом компьютере. Перерегистрировать на этом компьютере?",
						func(confirmed bool) {
							if !confirmed {
								registerButton.Enable()
								registerButton.SetText("Зарегистрировать компьютер")
								return
							}

							registerButton.Disable()
							registerButton.SetText("Перенос регистрации...")

							go func() {
								result, err := connection.RegisterReplacing(
									serverValue,
									fioValue,
								)

								if err == nil {
									err = storage.Save(storage.Config{
										FIO:       fioValue,
										ServerURL: serverValue,
										ClientKey: result.ClientKey,
									})
								}

								fyne.Do(func() {
									if err != nil {
										registerButton.Enable()
										registerButton.SetText("Зарегистрировать компьютер")
										dialog.ShowError(err, w)
										return
									}

									if onRegistered != nil {
										onRegistered()
									}
								})
							}()
						},
						w,
					)
				})
				return
			}

			if err == nil {
				err = storage.Save(storage.Config{
					FIO:       fioValue,
					ServerURL: serverValue,
					ClientKey: result.ClientKey,
				})
			}

			fyne.Do(func() {
				if err != nil {
					registerButton.Enable()
					registerButton.SetText("Зарегистрировать компьютер")
					dialog.ShowError(err, w)
					return
				}

				if onRegistered != nil {
					onRegistered()
				}
			})
		}()
	}

	w.SetContent(container.NewVBox(
		title,
		widget.NewSeparator(),
		description,
		widget.NewLabel("ФИО сотрудника:"),
		fio,
		widget.NewLabel("Адрес сервера:"),
		server,
		registerButton,
	))

	return w
}
