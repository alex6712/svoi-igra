package demo

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWritePacks(t *testing.T) {
	dir := t.TempDir()

	written, err := WritePacks(dir)
	if err != nil {
		t.Fatalf("WritePacks: %v", err)
	}
	if len(written) < 2 {
		t.Fatalf("записано %d пакетов, ожидалось не меньше двух: %v", len(written), written)
	}
	for _, name := range written {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("файл %q не появился: %v", name, err)
		}
	}

	// Уже существующий файл не перезаписывается и не попадает в список записанных.
	const existing = "demo-razminka.json"
	if err := os.WriteFile(filepath.Join(dir, existing), []byte("изменено"), 0o644); err != nil {
		t.Fatalf("испортить файл: %v", err)
	}
	written, err = WritePacks(dir)
	if err != nil {
		t.Fatalf("повторный WritePacks: %v", err)
	}
	for _, name := range written {
		if name == existing {
			t.Errorf("существующий файл %q попал в список записанных", name)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, existing))
	if err != nil {
		t.Fatalf("прочитать файл: %v", err)
	}
	if string(data) != "изменено" {
		t.Errorf("существующий файл перезаписан: %q", data)
	}
}

// TestExamplesInSync проверяет, что копии демо-пакетов в корневой папке packs/
// совпадают со встроенными: иначе примеры в репозитории и в бинарнике разойдутся.
func TestExamplesInSync(t *testing.T) {
	repoPacks := filepath.Join("..", "..", "packs")
	entries, err := os.ReadDir(repoPacks)
	if err != nil {
		t.Skipf("папка packs/ недоступна: %v", err)
	}

	embedded := make(map[string]bool)
	embeddedEntries, err := packs.ReadDir("packs")
	if err != nil {
		t.Fatalf("прочитать встроенные пакеты: %v", err)
	}
	for _, entry := range embeddedEntries {
		embedded[entry.Name()] = true
	}

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		if !embedded[entry.Name()] {
			t.Errorf("пакет %q есть в packs/, но не встроен в internal/demo/packs", entry.Name())
			continue
		}
		repoData, err := os.ReadFile(filepath.Join(repoPacks, entry.Name()))
		if err != nil {
			t.Fatalf("прочитать %s: %v", entry.Name(), err)
		}
		demoData, err := packs.ReadFile(filepath.Join("packs", entry.Name()))
		if err != nil {
			t.Fatalf("прочитать встроенный %s: %v", entry.Name(), err)
		}
		if string(repoData) != string(demoData) {
			t.Errorf("содержимое packs/%s и internal/demo/packs/%s различается", entry.Name(), entry.Name())
		}
	}
}
