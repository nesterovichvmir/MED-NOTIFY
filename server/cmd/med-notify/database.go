package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"modernc.org/sqlite"
)

const databasePath = "/opt/med-notify/data/notifications.db"

var ErrDuplicateFIO = errors.New("ФИО уже зарегистрировано")

const sqliteConstraintUnique = 2067

type CounterUpdate struct {
	ComputerID int64 `json:"computer_id"`
	Count      int   `json:"count"`
}

func openDatabase(ctx context.Context) (*sql.DB, error) {
	db, err := sql.Open("sqlite", databasePath)
	if err != nil {
		return nil, fmt.Errorf("ошибка открытия SQLite: %w", err)
	}

	db.SetMaxOpenConns(1)

	if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		db.Close()
		return nil, fmt.Errorf("ошибка настройки SQLite: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("база SQLite недоступна: %w", err)
	}

	return db, nil
}

// InitDatabaseSchema создаёт базовые таблицы сервера при первой установке.
// IF NOT EXISTS сохраняет существующие данные при повторном запуске.
func InitDatabaseSchema(ctx context.Context, db *sql.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS computers (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			fio TEXT NOT NULL,
			hostname TEXT NOT NULL,
			os_name TEXT NOT NULL,
			client_version TEXT,
			registered_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
			last_seen_at TEXT,
			is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1))
		)`,
		`CREATE TABLE IF NOT EXISTS client_keys (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			computer_id INTEGER NOT NULL,
			key_hash TEXT NOT NULL UNIQUE,
			created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
			is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
			FOREIGN KEY (computer_id) REFERENCES computers(id) ON DELETE CASCADE
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_computers_active_fio
			ON computers(fio) WHERE is_active = 1`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_client_keys_active_computer
			ON client_keys(computer_id) WHERE is_active = 1`,
	}

	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("ошибка инициализации схемы SQLite: %w", err)
		}
	}
	return nil
}

// InitCounterStorage создаёт хранилище счётчиков, если его ещё нет.
func InitCounterStorage(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS computer_counters (
			computer_id INTEGER PRIMARY KEY,
			count INTEGER NOT NULL CHECK (count >= 0),
			updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (computer_id)
				REFERENCES computers(id)
				ON DELETE CASCADE
		)
	`)
	if err != nil {
		return fmt.Errorf("ошибка создания хранилища счётчиков: %w", err)
	}
	return nil
}

// GetCounter возвращает последнее успешно сохранённое значение.
// Если значения ещё нет, возвращает 0.
func GetCounter(
	ctx context.Context,
	db *sql.DB,
	computerID int64,
) (int, error) {
	var count int

	err := db.QueryRowContext(ctx, `
		SELECT count
		FROM computer_counters
		WHERE computer_id = ?
	`, computerID).Scan(&count)

	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("ошибка получения счётчика: %w", err)
	}

	return count, nil
}

// UpdateCounter сохраняет значение одного компьютера.
func UpdateCounter(
	ctx context.Context,
	db *sql.DB,
	computerID int64,
	count int,
) error {
	if computerID <= 0 {
		return errors.New("некорректный ID компьютера")
	}
	if count < 0 {
		return errors.New("значение счётчика не может быть отрицательным")
	}

	result, err := db.ExecContext(ctx, `
		INSERT INTO computer_counters (computer_id, count, updated_at)
		SELECT id, ?, CURRENT_TIMESTAMP
		FROM computers
		WHERE id = ? AND is_active = 1
		ON CONFLICT(computer_id) DO UPDATE SET
			count = excluded.count,
			updated_at = CURRENT_TIMESTAMP
	`, count, computerID)

	if err != nil {
		return fmt.Errorf("ошибка сохранения счётчика: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("ошибка проверки сохранения счётчика: %w", err)
	}
	if rows == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// UpdateCountersBatch сохраняет пакет счётчиков одной транзакцией.
// При любой ошибке все изменения отменяются.
func UpdateCountersBatch(
	ctx context.Context,
	db *sql.DB,
	updates []CounterUpdate,
) error {
	if len(updates) == 0 {
		return errors.New("пакет счётчиков пуст")
	}

	seen := make(map[int64]bool, len(updates))

	for _, update := range updates {
		if update.ComputerID <= 0 {
			return errors.New("некорректный ID компьютера в пакете")
		}
		if update.Count < 0 {
			return fmt.Errorf(
				"отрицательное значение счётчика компьютера %d",
				update.ComputerID,
			)
		}
		if seen[update.ComputerID] {
			return fmt.Errorf(
				"повторный ID компьютера %d в пакете",
				update.ComputerID,
			)
		}
		seen[update.ComputerID] = true
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("ошибка начала транзакции счётчиков: %w", err)
	}
	defer tx.Rollback()

	for _, update := range updates {
		result, err := tx.ExecContext(ctx, `
			INSERT INTO computer_counters (computer_id, count, updated_at)
			SELECT id, ?, CURRENT_TIMESTAMP
			FROM computers
			WHERE id = ? AND is_active = 1
			ON CONFLICT(computer_id) DO UPDATE SET
				count = excluded.count,
				updated_at = CURRENT_TIMESTAMP
		`, update.Count, update.ComputerID)

		if err != nil {
			return fmt.Errorf(
				"ошибка сохранения счётчика компьютера %d: %w",
				update.ComputerID,
				err,
			)
		}

		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("ошибка проверки сохранения: %w", err)
		}
		if rows == 0 {
			return fmt.Errorf(
				"компьютер %d не найден или неактивен",
				update.ComputerID,
			)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("ошибка фиксации пакета счётчиков: %w", err)
	}

	return nil
}

// RegisterComputer сохраняет совместимость со старыми вызовами.
func RegisterComputer(
	ctx context.Context,
	db *sql.DB,
	fio string,
	hostname string,
	osName string,
	clientVersion string,
) (string, error) {
	clientKey, _, err := RegisterComputerWithID(
		ctx, db, fio, hostname, osName, clientVersion,
	)
	return clientKey, err
}

// RegisterComputerWithID регистрирует компьютер и возвращает его ID и ключ.
func RegisterComputerWithID(
	ctx context.Context,
	db *sql.DB,
	fio string,
	hostname string,
	osName string,
	clientVersion string,
) (string, int64, error) {
	if fio == "" || hostname == "" || osName == "" {
		return "", 0, errors.New("ФИО, имя компьютера и ОС обязательны")
	}

	keyBytes := make([]byte, 32)
	if _, err := rand.Read(keyBytes); err != nil {
		return "", 0, fmt.Errorf("ошибка генерации ключа: %w", err)
	}

	clientKey := hex.EncodeToString(keyBytes)
	keyHash := sha256.Sum256([]byte(clientKey))
	keyHashString := hex.EncodeToString(keyHash[:])

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", 0, fmt.Errorf("ошибка начала транзакции: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO computers
		(fio, hostname, os_name, client_version)
		VALUES (?, ?, ?, ?)
	`, fio, hostname, osName, clientVersion)

	if err != nil {
		var sqliteErr *sqlite.Error
		if errors.As(err, &sqliteErr) && sqliteErr.Code() == sqliteConstraintUnique {
			return "", 0, fmt.Errorf("%w: %s", ErrDuplicateFIO, fio)
		}
		return "", 0, fmt.Errorf("не удалось зарегистрировать компьютер: %w", err)
	}

	computerID, err := result.LastInsertId()
	if err != nil {
		return "", 0, fmt.Errorf("не удалось получить ID компьютера: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO client_keys (computer_id, key_hash)
		VALUES (?, ?)
	`, computerID, keyHashString)

	if err != nil {
		return "", 0, fmt.Errorf("не удалось сохранить ключ: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return "", 0, fmt.Errorf("ошибка сохранения регистрации: %w", err)
	}

	return clientKey, computerID, nil
}

// ValidateClientKey проверяет индивидуальный ключ компьютера.
func ValidateClientKey(
	ctx context.Context,
	db *sql.DB,
	clientKey string,
) (int64, bool, error) {
	if clientKey == "" {
		return 0, false, nil
	}

	keyHash := sha256.Sum256([]byte(clientKey))
	keyHashString := hex.EncodeToString(keyHash[:])

	var computerID int64

	err := db.QueryRowContext(ctx, `
		SELECT computers.id
		FROM computers
		INNER JOIN client_keys
			ON client_keys.computer_id = computers.id
		WHERE client_keys.key_hash = ?
			AND client_keys.is_active = 1
			AND computers.is_active = 1
	`, keyHashString).Scan(&computerID)

	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}

	if err != nil {
		return 0, false, fmt.Errorf("ошибка проверки ключа: %w", err)
	}

	return computerID, true, nil
}

// DeleteComputer удаляет компьютер и связанные с ним записи.
func DeleteComputer(
	ctx context.Context,
	db *sql.DB,
	computerID int64,
) error {
	result, err := db.ExecContext(ctx, `
		DELETE FROM computers WHERE id = ?
	`, computerID)

	if err != nil {
		return fmt.Errorf("ошибка удаления компьютера: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("ошибка проверки удаления: %w", err)
	}

	if rowsAffected == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// UpdateLastSeen обновляет время последнего подключения компьютера.
func UpdateLastSeen(
	ctx context.Context,
	db *sql.DB,
	computerID int64,
) error {
	result, err := db.ExecContext(ctx, `
		UPDATE computers
		SET last_seen_at = CURRENT_TIMESTAMP
		WHERE id = ? AND is_active = 1
	`, computerID)

	if err != nil {
		return fmt.Errorf("ошибка обновления времени подключения: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("ошибка проверки обновления: %w", err)
	}

	if rowsAffected == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// GetActiveComputerIDByFIO возвращает ID активной регистрации сотрудника.
func GetActiveComputerIDByFIO(
	ctx context.Context,
	db *sql.DB,
	fio string,
) (int64, error) {
	var computerID int64

	err := db.QueryRowContext(ctx, `
                SELECT id
                FROM computers
                WHERE fio = ? AND is_active = 1
        `, fio).Scan(&computerID)

	if err != nil {
		return 0, err
	}

	return computerID, nil
}
