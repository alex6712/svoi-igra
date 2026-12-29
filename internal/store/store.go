// Package store хранит пакеты вопросов и состояние игры в локальной базе SQLite.
// Используется чисто Go-драйвер modernc.org/sqlite, поэтому бинарник не требует cgo.
package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // регистрирует драйвер "sqlite" для database/sql
)

// ErrNotFound возвращается, когда запись с указанным идентификатором отсутствует.
var ErrNotFound = errors.New("запись не найдена")

// schema создаёт таблицы при первом запуске. Миграции для учебного проекта
// избыточны: схема маленькая и стабильная.
const schema = `
CREATE TABLE IF NOT EXISTS packs (
	id          TEXT PRIMARY KEY,
	title       TEXT NOT NULL,
	author      TEXT NOT NULL,
	description TEXT NOT NULL,
	origin      TEXT UNIQUE,
	data        TEXT NOT NULL,
	created_at  TEXT NOT NULL,
	updated_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
`

// Store — доступ к базе данных. Безопасен для одновременного использования.
type Store struct {
	db *sql.DB
}

// Open открывает базу по пути path (или создаёт её) и готовит схему.
// Для базы в памяти можно передать ":memory:".
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("открыть базу %q: %w", path, err)
	}
	// SQLite допускает только одного писателя, поэтому держим одно соединение:
	// так запросы выполняются по очереди и не конфликтуют друг с другом.
	db.SetMaxOpenConns(1)

	for _, pragma := range []string{
		"PRAGMA journal_mode = WAL",
		"PRAGMA busy_timeout = 5000",
		"PRAGMA foreign_keys = ON",
	} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("выполнить %q: %w", pragma, err)
		}
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("создать схему базы: %w", err)
	}
	return &Store{db: db}, nil
}

// Close закрывает соединение с базой.
func (s *Store) Close() error {
	return s.db.Close()
}

// NewID возвращает случайный идентификатор из 16 шестнадцатеричных символов.
func NewID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		// crypto/rand.Read не подводит на поддерживаемых платформах;
		// если это всё же случилось, продолжать работу без случайных ID нельзя.
		panic(fmt.Sprintf("store: crypto/rand: %v", err))
	}
	return hex.EncodeToString(buf[:])
}

// formatTime переводит время в строку RFC3339 в UTC — так оно хранится в базе.
func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

// parseTime разбирает время, сохранённое функцией formatTime.
func parseTime(value string) (time.Time, error) {
	return time.Parse(time.RFC3339, value)
}
