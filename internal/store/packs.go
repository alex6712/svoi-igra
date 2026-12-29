package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"svoi-igra/internal/game"
)

// PackRecord — пакет вопросов, сохранённый в базе, вместе со служебными полями.
type PackRecord struct {
	ID   string
	Pack game.Pack
	// Origin указывает, откуда пакет появился: "file:<имя файла>" для папки packs,
	// "url:<адрес>" для импорта по ссылке, "" для загрузки файлом или через API.
	// По Origin папка packs обновляет свои пакеты, не создавая дублей.
	Origin    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// rowScanner объединяет *sql.Row и *sql.Rows: оба умеют Scan.
type rowScanner interface {
	Scan(dest ...any) error
}

// ListPacks возвращает все пакеты, отсортированные по названию.
func (s *Store) ListPacks(ctx context.Context) ([]PackRecord, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, origin, data, created_at, updated_at FROM packs`)
	if err != nil {
		return nil, fmt.Errorf("получить список пакетов: %w", err)
	}
	defer rows.Close()

	var records []PackRecord
	for rows.Next() {
		record, err := scanPack(rows)
		if err != nil {
			return nil, fmt.Errorf("прочитать список пакетов: %w", err)
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("прочитать список пакетов: %w", err)
	}
	// Сортируем в Go: встроенный COLLATE NOCASE в SQLite не знает регистра кириллицы.
	sort.SliceStable(records, func(i, j int) bool {
		a := strings.ToLower(records[i].Pack.Title)
		b := strings.ToLower(records[j].Pack.Title)
		if a != b {
			return a < b
		}
		return records[i].ID < records[j].ID
	})
	return records, nil
}

// FindPack возвращает пакет по идентификатору или ErrNotFound.
func (s *Store) FindPack(ctx context.Context, id string) (PackRecord, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, origin, data, created_at, updated_at FROM packs WHERE id = ?`, id)
	record, err := scanPack(row)
	if errors.Is(err, sql.ErrNoRows) {
		return PackRecord{}, ErrNotFound
	}
	if err != nil {
		return PackRecord{}, fmt.Errorf("найти пакет %q: %w", id, err)
	}
	return record, nil
}

// SavePack создаёт новый пакет или полностью обновляет существующий с тем же ID.
// Поле CreatedAt при обновлении не меняется, UpdatedAt берётся из record.
func (s *Store) SavePack(ctx context.Context, record PackRecord) error {
	data, err := json.Marshal(record.Pack)
	if err != nil {
		return fmt.Errorf("сериализовать пакет %q: %w", record.ID, err)
	}
	origin := sql.NullString{String: record.Origin, Valid: record.Origin != ""}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO packs (id, title, author, description, origin, data, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			title       = excluded.title,
			author      = excluded.author,
			description = excluded.description,
			origin      = excluded.origin,
			data        = excluded.data,
			updated_at  = excluded.updated_at`,
		record.ID,
		record.Pack.Title,
		record.Pack.Author,
		record.Pack.Description,
		origin,
		string(data),
		formatTime(record.CreatedAt),
		formatTime(record.UpdatedAt),
	)
	if err != nil {
		return fmt.Errorf("сохранить пакет %q: %w", record.ID, err)
	}
	return nil
}

// DeletePack удаляет пакет по идентификатору или возвращает ErrNotFound.
func (s *Store) DeletePack(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM packs WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("удалить пакет %q: %w", id, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("удалить пакет %q: %w", id, err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// scanPack читает одну строку таблицы packs.
func scanPack(row rowScanner) (PackRecord, error) {
	var (
		record    PackRecord
		origin    sql.NullString
		data      string
		createdAt string
		updatedAt string
	)
	if err := row.Scan(&record.ID, &origin, &data, &createdAt, &updatedAt); err != nil {
		return PackRecord{}, err
	}
	if err := json.Unmarshal([]byte(data), &record.Pack); err != nil {
		return PackRecord{}, fmt.Errorf("разобрать JSON пакета %q: %w", record.ID, err)
	}
	record.Origin = origin.String

	var err error
	if record.CreatedAt, err = parseTime(createdAt); err != nil {
		return PackRecord{}, fmt.Errorf("разобрать created_at пакета %q: %w", record.ID, err)
	}
	if record.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return PackRecord{}, fmt.Errorf("разобрать updated_at пакета %q: %w", record.ID, err)
	}
	return record, nil
}
