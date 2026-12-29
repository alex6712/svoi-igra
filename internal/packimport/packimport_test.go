package packimport

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"svoi-igra/internal/game"
	"svoi-igra/internal/store"
)

func packJSON(title, question string) string {
	return `{
		"title": "` + title + `",
		"themes": [{"name": "Тема", "questions": [{"value": 100, "text": "` + question + `", "answer": "Ответ"}]}]
	}`
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("записать %s: %v", name, err)
	}
}

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func listPacks(t *testing.T, st *store.Store) []store.PackRecord {
	t.Helper()
	records, err := st.ListPacks(context.Background())
	if err != nil {
		t.Fatalf("ListPacks: %v", err)
	}
	return records
}

func TestSyncFolder(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	dir := t.TempDir()

	writeFile(t, dir, "a.json", packJSON("Пакет А", "Вопрос А"))
	writeFile(t, dir, "b.JSON", packJSON("Пакет Б", "Вопрос Б"))
	writeFile(t, dir, "readme.txt", "не пакет")
	if err := os.Mkdir(filepath.Join(dir, "sub.json"), 0o755); err != nil {
		t.Fatalf("создать папку: %v", err)
	}

	result, err := SyncFolder(ctx, st, dir)
	if err != nil {
		t.Fatalf("SyncFolder: %v", err)
	}
	if result.Added != 2 || result.Updated != 0 || result.Removed != 0 || result.Unchanged != 0 || len(result.Problems) != 0 {
		t.Errorf("первая синхронизация: %+v, ожидалось Added=2", result)
	}
	records := listPacks(t, st)
	if len(records) != 2 {
		t.Fatalf("в базе %d пакетов, ожидалось 2", len(records))
	}
	origins := map[string]store.PackRecord{}
	for _, record := range records {
		origins[record.Origin] = record
	}
	a, ok := origins["file:a.json"]
	if !ok {
		t.Fatalf("нет пакета с Origin file:a.json: %+v", records)
	}
	if _, ok := origins["file:b.JSON"]; !ok {
		t.Errorf("нет пакета с Origin file:b.JSON: %+v", records)
	}
	if a.CreatedAt.IsZero() || a.UpdatedAt.IsZero() {
		t.Errorf("у пакета не заполнены даты: %+v", a)
	}

	// Повторная синхронизация без изменений ничего не делает.
	result, err = SyncFolder(ctx, st, dir)
	if err != nil {
		t.Fatalf("повторная SyncFolder: %v", err)
	}
	if result.Added != 0 || result.Updated != 0 || result.Removed != 0 || result.Unchanged != 2 {
		t.Errorf("повторная синхронизация: %+v, ожидалось Unchanged=2", result)
	}

	// Изменённый файл обновляет пакет, сохраняя ID.
	writeFile(t, dir, "a.json", packJSON("Пакет А (ред. 2)", "Новый вопрос"))
	result, err = SyncFolder(ctx, st, dir)
	if err != nil {
		t.Fatalf("SyncFolder после изменения: %v", err)
	}
	if result.Updated != 1 || result.Unchanged != 1 || result.Added != 0 || result.Removed != 0 {
		t.Errorf("синхронизация после изменения: %+v, ожидалось Updated=1, Unchanged=1", result)
	}
	for _, record := range listPacks(t, st) {
		if record.Origin == "file:a.json" {
			if record.ID != a.ID {
				t.Errorf("ID пакета изменился: было %q, стало %q", a.ID, record.ID)
			}
			if record.Pack.Title != "Пакет А (ред. 2)" {
				t.Errorf("название не обновилось: %q", record.Pack.Title)
			}
			if record.Pack.Themes[0].Questions[0].Text != "Новый вопрос" {
				t.Errorf("текст вопроса не обновился: %q", record.Pack.Themes[0].Questions[0].Text)
			}
		}
	}

	// Сломанный файл не удаляет прежнюю версию пакета и попадает в Problems.
	writeFile(t, dir, "a.json", `{"title": "сломано"`)
	writeFile(t, dir, "broken.json", `{"title": "нет тем", "themes": []}`)
	result, err = SyncFolder(ctx, st, dir)
	if err != nil {
		t.Fatalf("SyncFolder со сломанными файлами: %v", err)
	}
	if len(result.Problems) != 2 {
		t.Errorf("Problems = %v, ожидалось 2 проблемы", result.Problems)
	}
	if result.Removed != 0 {
		t.Errorf("Removed = %d, ожидалось 0: сломанный файл не должен удалять пакет", result.Removed)
	}
	if len(listPacks(t, st)) != 2 {
		t.Errorf("после сломанных файлов в базе %d пакетов, ожидалось 2", len(listPacks(t, st)))
	}

	// Исчезнувшие файлы удаляют свои пакеты.
	if err := os.Remove(filepath.Join(dir, "a.json")); err != nil {
		t.Fatalf("удалить a.json: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, "b.JSON")); err != nil {
		t.Fatalf("удалить b.JSON: %v", err)
	}
	result, err = SyncFolder(ctx, st, dir)
	if err != nil {
		t.Fatalf("SyncFolder после удаления файлов: %v", err)
	}
	if result.Removed != 2 || len(result.Problems) != 1 {
		t.Errorf("синхронизация после удаления: %+v, ожидалось Removed=2 и одна проблема (broken.json)", result)
	}
	if len(listPacks(t, st)) != 0 {
		t.Errorf("после удаления файлов в базе остались пакеты: %+v", listPacks(t, st))
	}
}

func TestSyncFolderDoesNotTouchOtherPacks(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	dir := t.TempDir()

	manual := store.PackRecord{ID: "manual", Pack: game.Pack{Title: "Загружен вручную"}, Origin: "url:https://example.com/pack.json"}
	if err := st.SavePack(ctx, manual); err != nil {
		t.Fatalf("SavePack: %v", err)
	}

	if _, err := SyncFolder(ctx, st, dir); err != nil {
		t.Fatalf("SyncFolder: %v", err)
	}
	records := listPacks(t, st)
	if len(records) != 1 || records[0].ID != "manual" {
		t.Errorf("синхронизация затронула пакет из другого источника: %+v", records)
	}
}

func TestSyncFolderMissingDir(t *testing.T) {
	if _, err := SyncFolder(context.Background(), openTestStore(t), filepath.Join(t.TempDir(), "нет-такой-папки")); err == nil {
		t.Error("SyncFolder не вернул ошибку для отсутствующей папки")
	}
}

func TestFetchURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(packJSON("Из сети", "Сетевой вопрос")))
		case "/broken":
			_, _ = w.Write([]byte(`{"title": "Плохой пакет", "themes": []}`))
		case "/huge":
			_, _ = w.Write([]byte(strings.Repeat("x", MaxPackSize+10)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	ctx := context.Background()

	pack, err := FetchURL(ctx, server.URL+"/ok")
	if err != nil {
		t.Fatalf("FetchURL(/ok): %v", err)
	}
	if pack.Title != "Из сети" || pack.Themes[0].Questions[0].Text != "Сетевой вопрос" {
		t.Errorf("FetchURL вернул неожиданный пакет: %+v", pack)
	}

	if _, err := FetchURL(ctx, server.URL+"/broken"); !errors.Is(err, game.ErrInvalidPack) {
		t.Errorf("FetchURL(/broken): %v, ожидалась ErrInvalidPack", err)
	}
	if _, err := FetchURL(ctx, server.URL+"/missing"); err == nil {
		t.Error("FetchURL(/missing): ожидалась ошибка статуса 404")
	}
	if _, err := FetchURL(ctx, server.URL+"/huge"); err == nil || !strings.Contains(err.Error(), "больше") {
		t.Errorf("FetchURL(/huge): %v, ожидалась ошибка размера", err)
	}

	for _, bad := range []string{"", "not a url", "ftp://example.com/pack.json", "file:///etc/passwd", "/relative/path.json"} {
		if _, err := FetchURL(ctx, bad); !errors.Is(err, ErrBadURL) {
			t.Errorf("FetchURL(%q): %v, ожидалась ErrBadURL", bad, err)
		}
	}
}
