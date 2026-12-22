package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
	_ "github.com/microsoft/go-mssqldb"
	"med-notify-client/internal/notification"
	"med-notify-client/internal/securestore"
	"med-notify-client/internal/traycounter"
)

const pollInterval = 5 * time.Minute

type Config struct {
	ServerIP          string `json:"server_ip"`
	Login             string `json:"login"`
	Password          string `json:"-"`
	ProtectedPassword string `json:"password_protected,omitempty"`
	LegacyPassword    string `json:"password,omitempty"`
	FIO               string `json:"fio"`
}

type Client struct {
	app      fyne.App
	window   fyne.Window
	status   *widget.Label
	mu       sync.Mutex
	cfg      Config
	cancel   context.CancelFunc
	shownIDs map[int64]bool
	trayApp  desktop.App
}

func main() {
	a := app.NewWithID("ru.cardio32.mednotify.conference")
	c := &Client{app: a, shownIDs: make(map[int64]bool)}
	c.window = a.NewWindow("MED-NOTIFY — консилиумы")
	c.window.Resize(fyne.NewSize(500, 260))
	c.status = widget.NewLabel("Ожидание настройки подключения")

	if trayApp, ok := a.(desktop.App); ok {
		c.trayApp = trayApp
		if icon, err := traycounter.NewIcon(0); err == nil {
			trayApp.SetSystemTrayIcon(icon)
		} else {
			c.status.SetText("Не удалось создать значок счётчика: " + err.Error())
		}
		settingsItem := fyne.NewMenuItem("Настройки", c.showSettings)
		quitItem := fyne.NewMenuItem("Выход", func() { a.Quit() })
		quitItem.IsQuit = true
		trayApp.SetSystemTrayMenu(fyne.NewMenu("MED-NOTIFY", settingsItem, fyne.NewMenuItemSeparator(), quitItem))
		trayApp.SetSystemTrayWindow(c.window)
	}

	c.window.SetCloseIntercept(func() { c.window.Hide() })
	c.window.SetContent(container.NewVBox(
		widget.NewLabelWithStyle("Уведомления о консилиумах", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
		widget.NewSeparator(),
		c.status,
		widget.NewLabel("Подключение шифруется; сертификат SQL Server не проверяется (режим совместимости)."),
		widget.NewButton("Настройки подключения", c.showSettings),
	))

	cfg, err := loadConfig()
	if err != nil {
		dialog.ShowError(err, c.window)
		c.window.Show()
	} else if cfg != nil {
		c.applyConfig(*cfg)
	} else {
		c.showSettings()
	}
	a.Run()
}

func (c *Client) showSettings() {
	c.window.Show()
	cfg := c.currentConfig()
	ip := widget.NewEntry()
	ip.SetPlaceHolder("IP-адрес SQL Server")
	ip.SetText(cfg.ServerIP)
	login := widget.NewEntry()
	login.SetPlaceHolder("Логин SQL")
	login.SetText(cfg.Login)
	password := widget.NewEntry()
	password.Password = true
	password.ActionItem = canvas.NewRectangle(color.Transparent)
	password.SetPlaceHolder("Пароль SQL")
	password.SetText(cfg.Password)
	fio := widget.NewEntry()
	fio.SetPlaceHolder("Фамилия И.О.")
	fio.SetText(cfg.FIO)

	form := dialog.NewForm("Настройки подключения к МИС", "Сохранить", "Отмена", []*widget.FormItem{
		widget.NewFormItem("Имя сервера БД", ip),
		widget.NewFormItem("Логин", login),
		widget.NewFormItem("Пароль", password),
		widget.NewFormItem("ФИО врача", fio),
	}, func(ok bool) {
		if !ok {
			c.window.Hide()
			return
		}
		next := Config{
			ServerIP: strings.TrimSpace(ip.Text),
			Login:    strings.TrimSpace(login.Text),
			Password: password.Text,
			FIO:      strings.TrimSpace(fio.Text),
		}
		if next.ServerIP == "" || next.Login == "" || next.Password == "" || next.FIO == "" {
			dialog.ShowInformation("Не заполнены настройки", "Заполните IP, логин, пароль и ФИО врача.", c.window)
			c.showSettings()
			return
		}
		if err := saveConfig(next); err != nil {
			dialog.ShowError(err, c.window)
			c.showSettings()
			return
		}
		c.applyConfig(next)
	}, c.window)
	form.Resize(fyne.NewSize(560, 420))
	form.Show()
}

func (c *Client) currentConfig() Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}

func (c *Client) applyConfig(cfg Config) {
	c.mu.Lock()
	c.cfg = cfg
	c.mu.Unlock()
	if c.cancel != nil {
		c.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.status.SetText("Настройки сохранены. Опрос БД выполняется каждые 5 минут.")
	c.window.Hide()
	if err := enableAutostart(); err != nil {
		c.status.SetText("Автозапуск не настроен: " + err.Error())
	}
	go c.pollLoop(ctx, cfg)
}

func (c *Client) pollLoop(ctx context.Context, cfg Config) {
	for {
		if err := c.pollOnce(ctx, cfg); err != nil && !errors.Is(err, context.Canceled) {
			fyne.Do(func() { c.status.SetText("Ошибка подключения/запроса: " + err.Error()) })
		}
		timer := time.NewTimer(pollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (c *Client) pollOnce(ctx context.Context, cfg Config) error {
	query, err := loadQuery()
	if err != nil {
		return err
	}
	u := &url.URL{Scheme: "sqlserver", Host: net.JoinHostPort(cfg.ServerIP, "1433"), User: url.UserPassword(cfg.Login, cfg.Password)}
	q := u.Query()
	q.Set("encrypt", "true")
	// The SQL Server certificate in the target environment does not contain
	// the server IP/name in SAN. Keep transport encryption enabled, but skip
	// certificate identity/CA validation so installation requires no server changes.
	q.Set("TrustServerCertificate", "true")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlserver", u.String())
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetConnMaxLifetime(2 * time.Minute)
	db.SetMaxOpenConns(1)
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, query, sql.Named("fio", cfg.FIO))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var protocolDate sql.NullTime
		var conferenceReason sql.NullString
		if err := rows.Scan(&id, &protocolDate, &conferenceReason); err != nil {
			return err
		}
		c.mu.Lock()
		alreadyShown := c.shownIDs[id]
		if !alreadyShown {
			c.shownIDs[id] = true
		}
		c.mu.Unlock()
		if alreadyShown {
			continue
		}

		dateText := "не указана"
		if protocolDate.Valid {
			dateText = protocolDate.Time.Format("02.01.2006 15:04")
		}
		reasonText := strings.TrimSpace(conferenceReason.String)
		if reasonText == "" {
			reasonText = "не указан"
		}
		if runes := []rune(reasonText); len(runes) > 360 {
			reasonText = string(runes[:360]) + "…"
		}

		message := fmt.Sprintf("Дата: %s\nПовод: %s", dateText, reasonText)
		fyne.Do(func() {
			if err := notification.Show(c.app, "Вам назначен новый протокол консилиума", message); err != nil {
				c.status.SetText("Не удалось показать уведомление: " + err.Error())
			}
		})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	// Load the second query only after processing consiliums, so a missing
	// counter SQL file cannot interrupt existing consilium notifications.
	unsignedSEMDQuery, err := loadUnsignedSEMDQuery()
	if err != nil {
		return err
	}

	var unsignedCount int64
	if err := db.QueryRowContext(ctx, unsignedSEMDQuery, sql.Named("fio", cfg.FIO)).Scan(&unsignedCount); err != nil {
		return fmt.Errorf("не удалось получить количество неподписанных СЭМД: %w", err)
	}
	c.updateTrayCounter(unsignedCount)
	return nil
}

func (c *Client) updateTrayCounter(count int64) {
	if c.trayApp == nil {
		return
	}
	icon, err := traycounter.NewIcon(count)
	if err != nil {
		fyne.Do(func() { c.status.SetText("Не удалось обновить счётчик СЭМД: " + err.Error()) })
		return
	}
	fyne.Do(func() { c.trayApp.SetSystemTrayIcon(icon) })
}

func loadUnsignedSEMDQuery() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "unsigned_semd.sql"))
	if err != nil {
		return "", fmt.Errorf("не удалось прочитать unsigned_semd.sql рядом с программой: %w", err)
	}
	return string(data), nil
}

func loadQuery() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "conference.sql"))
	if err != nil {
		return "", fmt.Errorf("не удалось прочитать conference.sql рядом с программой: %w", err)
	}
	return string(data), nil
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "med-notify-conference")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func saveConfig(cfg Config) error {
	path, err := configPath()
	if err != nil {
		return err
	}

	protectedPassword := ""
	if cfg.Password != "" {
		keyPath := filepath.Join(filepath.Dir(path), "password.key")
		protectedPassword, err = securestore.Encrypt(cfg.Password, keyPath)
		if err != nil {
			return fmt.Errorf("не удалось защитить пароль: %w", err)
		}
	}

	stored := struct {
		ServerIP          string `json:"server_ip"`
		Login             string `json:"login"`
		ProtectedPassword string `json:"password_protected,omitempty"`
		FIO               string `json:"fio"`
	}{
		ServerIP:          cfg.ServerIP,
		Login:             cfg.Login,
		ProtectedPassword: protectedPassword,
		FIO:               cfg.FIO,
	}
	data, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return err
	}
	return os.Chmod(path, 0600)
}

func loadConfig() (*Config, error) {
	path, err := configPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	keyPath := filepath.Join(filepath.Dir(path), "password.key")
	if cfg.ProtectedPassword != "" {
		cfg.Password, err = securestore.Decrypt(cfg.ProtectedPassword, keyPath)
		if err != nil {
			return nil, fmt.Errorf("не удалось прочитать сохранённый пароль: %w", err)
		}
		if cfg.LegacyPassword != "" {
			cfg.LegacyPassword = ""
			if err := saveConfig(cfg); err != nil {
				return nil, fmt.Errorf("пароль расшифрован, но не удалось удалить старое поле из конфигурации: %w", err)
			}
		}
		return &cfg, nil
	}

	// Migrate the previous plaintext password field once, then rewrite config.json
	// without the password. The in-memory Config keeps the decrypted value for SQL.
	if cfg.LegacyPassword != "" {
		cfg.Password = cfg.LegacyPassword
		cfg.LegacyPassword = ""
		if err := saveConfig(cfg); err != nil {
			return nil, fmt.Errorf("не удалось перенести пароль в защищённое хранилище: %w", err)
		}
	}
	return &cfg, nil
}
