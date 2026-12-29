// Package packimport загружает пакеты вопросов из внешних источников:
// из папки с JSON-файлами на диске и по http(s)-ссылке.
package packimport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"svoi-igra/internal/game"
	"svoi-igra/internal/store"
)

const (
	// MaxPackSize — максимальный размер JSON-пакета: файла или ответа по ссылке.
	MaxPackSize = 1 << 20 // 1 МиБ

	// originFilePrefix — префикс поля Origin у пакетов, прочитанных из папки.
	originFilePrefix = "file:"
)

// Store — операции хранилища, которые нужны синхронизации папки.
// Интерфейс объявлен здесь, у потребителя, поэтому пакет не зависит от *store.Store целиком.
type Store interface {
	ListPacks(ctx context.Context) ([]store.PackRecord, error)
	SavePack(ctx context.Context, record store.PackRecord) error
	DeletePack(ctx context.Context, id string) error
}

// FolderResult — итог синхронизации папки с пакетами.
type FolderResult struct {
	Added     int
	Updated   int
	Removed   int
	Unchanged int
	// Problems содержит описания файлов, которые не удалось прочитать или разобрать.
	// Такие файлы пропускаются, остальные обрабатываются как обычно.
	Problems []string
}

// SyncFolder приводит содержимое базы в соответствие с JSON-файлами из папки dir:
// новые файлы добавляются, изменённые обновляются (с тем же ID), а пакеты,
// чьи файлы исчезли, удаляются. Пакеты из других источников не затрагиваются.
//
// Если файл перестал разбираться, ранее импортированная версия пакета остаётся
// в базе, а проблема попадает в FolderResult.Problems.
func SyncFolder(ctx context.Context, st Store, dir string) (FolderResult, error) {
	var result FolderResult

	entries, err := os.ReadDir(dir)
	if err != nil {
		return result, fmt.Errorf("прочитать папку пакетов %q: %w", dir, err)
	}
	records, err := st.ListPacks(ctx)
	if err != nil {
		return result, fmt.Errorf("получить пакеты из базы: %w", err)
	}

	// existing — ранее импортированные из папки пакеты по их Origin.
	existing := make(map[string]store.PackRecord)
	for _, record := range records {
		if strings.HasPrefix(record.Origin, originFilePrefix) {
			existing[record.Origin] = record
		}
	}

	now := time.Now().UTC()
	seen := make(map[string]bool)

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		name := entry.Name()
		origin := originFilePrefix + name
		// Файл существует: даже если он сломан, не удаляем его прежнюю версию из базы.
		seen[origin] = true

		pack, err := parseFile(filepath.Join(dir, name))
		if err != nil {
			result.Problems = append(result.Problems, fmt.Sprintf("%s: %v", name, err))
			continue
		}

		record, exists := existing[origin]
		if exists && reflect.DeepEqual(record.Pack, *pack) {
			result.Unchanged++
			continue
		}
		if exists {
			result.Updated++
		} else {
			record = store.PackRecord{ID: store.NewID(), Origin: origin, CreatedAt: now}
			result.Added++
		}
		record.Pack = *pack
		record.UpdatedAt = now
		if err := st.SavePack(ctx, record); err != nil {
			return result, fmt.Errorf("сохранить пакет из файла %q: %w", name, err)
		}
	}

	for origin, record := range existing {
		if seen[origin] {
			continue
		}
		if err := st.DeletePack(ctx, record.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
			return result, fmt.Errorf("удалить пакет из исчезнувшего файла %q: %w",
				strings.TrimPrefix(origin, originFilePrefix), err)
		}
		result.Removed++
	}

	return result, nil
}

// parseFile читает JSON-пакет из файла и проверяет его.
func parseFile(path string) (*game.Pack, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("открыть файл: %w", err)
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, MaxPackSize+1))
	if err != nil {
		return nil, fmt.Errorf("прочитать файл: %w", err)
	}
	if len(data) > MaxPackSize {
		return nil, fmt.Errorf("файл больше %d байт", MaxPackSize)
	}
	return game.ParsePack(data)
}
