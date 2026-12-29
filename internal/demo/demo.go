// Package demo содержит демонстрационные пакеты вопросов, встроенные в бинарник.
// Когда сервер впервые запускается в папке без packs/, эти файлы записываются
// туда как примеры — игру можно начать сразу после скачивания, не сочиняя пакет.
//
// Копии тех же пакетов лежат в корне репозитория в папке packs/ (для запуска
// из исходников); тест demo_test.go следит, чтобы копии не разошлись.
package demo

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

//go:embed packs/*.json
var packs embed.FS

// WritePacks записывает встроенные демо-пакеты в каталог dir.
// Существующие файлы не перезаписываются. Возвращает имена записанных файлов.
func WritePacks(dir string) ([]string, error) {
	entries, err := fs.ReadDir(packs, "packs")
	if err != nil {
		return nil, fmt.Errorf("прочитать встроенные пакеты: %w", err)
	}

	var written []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := packs.ReadFile(path.Join("packs", entry.Name()))
		if err != nil {
			return written, fmt.Errorf("прочитать встроенный пакет %q: %w", entry.Name(), err)
		}
		target := filepath.Join(dir, entry.Name())
		if _, err := os.Stat(target); err == nil {
			continue // файл уже на месте — не трогаем
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return written, fmt.Errorf("записать демо-пакет %q: %w", target, err)
		}
		written = append(written, entry.Name())
	}
	return written, nil
}
