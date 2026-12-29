package store

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"svoi-igra/internal/game"
)

func openTestStore(t *testing.T, path string) *Store {
	t.Helper()
	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open(%q): %v", path, err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return st
}

func testPack(title string) game.Pack {
	return game.Pack{
		Title: title,
		Themes: []game.Theme{{
			Name: "Тема",
			Questions: []game.Question{{
				Value: 100, Type: game.QuestionNormal, Text: "Вопрос", Answer: "Ответ",
			}},
		}},
	}
}

func TestPackCRUD(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t, filepath.Join(t.TempDir(), "test.db"))

	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	records := []PackRecord{
		{ID: "p-berry", Pack: testPack("Яблоко"), Origin: "file:apple.json", CreatedAt: created, UpdatedAt: created},
		{ID: "p-watermelon", Pack: testPack("арбуз"), CreatedAt: created, UpdatedAt: created},
		{ID: "p-bukva", Pack: testPack("Буква"), CreatedAt: created, UpdatedAt: created},
	}
	for _, record := range records {
		if err := st.SavePack(ctx, record); err != nil {
			t.Fatalf("SavePack(%q): %v", record.ID, err)
		}
	}

	// Список отсортирован по названию без учёта регистра, в том числе для кириллицы.
	list, err := st.ListPacks(ctx)
	if err != nil {
		t.Fatalf("ListPacks: %v", err)
	}
	var titles []string
	for _, record := range list {
		titles = append(titles, record.Pack.Title)
	}
	wantTitles := []string{"арбуз", "Буква", "Яблоко"}
	if !reflect.DeepEqual(titles, wantTitles) {
		t.Errorf("порядок пакетов = %v, ожидался %v", titles, wantTitles)
	}

	found, err := st.FindPack(ctx, "p-berry")
	if err != nil {
		t.Fatalf("FindPack: %v", err)
	}
	if found.Origin != "file:apple.json" || found.Pack.Title != "Яблоко" || !found.CreatedAt.Equal(created) {
		t.Errorf("FindPack вернул %+v", found)
	}
	if !reflect.DeepEqual(found.Pack, records[0].Pack) {
		t.Errorf("пакет после чтения из базы = %+v, ожидался %+v", found.Pack, records[0].Pack)
	}

	// Обновление с тем же ID меняет данные, но сохраняет дату создания.
	later := created.Add(time.Hour)
	updated := PackRecord{ID: "p-berry", Pack: testPack("Яблоко новое"), Origin: "file:apple.json", CreatedAt: later, UpdatedAt: later}
	if err := st.SavePack(ctx, updated); err != nil {
		t.Fatalf("SavePack (обновление): %v", err)
	}
	found, err = st.FindPack(ctx, "p-berry")
	if err != nil {
		t.Fatalf("FindPack после обновления: %v", err)
	}
	if found.Pack.Title != "Яблоко новое" || !found.CreatedAt.Equal(created) || !found.UpdatedAt.Equal(later) {
		t.Errorf("после обновления получено %+v", found)
	}

	// Один и тот же Origin нельзя занять дважды.
	duplicate := PackRecord{ID: "p-other", Pack: testPack("Дубль"), Origin: "file:apple.json", CreatedAt: created, UpdatedAt: created}
	if err := st.SavePack(ctx, duplicate); err == nil {
		t.Error("SavePack позволил двум пакетам иметь одинаковый Origin")
	}

	if err := st.DeletePack(ctx, "p-berry"); err != nil {
		t.Fatalf("DeletePack: %v", err)
	}
	if err := st.DeletePack(ctx, "p-berry"); !errors.Is(err, ErrNotFound) {
		t.Errorf("повторное удаление: %v, ожидалась ErrNotFound", err)
	}
	if _, err := st.FindPack(ctx, "p-berry"); !errors.Is(err, ErrNotFound) {
		t.Errorf("FindPack удалённого пакета: %v, ожидалась ErrNotFound", err)
	}
}

func TestSettingsAndGameSurviveReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	st := openTestStore(t, path)

	if token, err := st.HostToken(ctx); err != nil || token != "" {
		t.Fatalf("HostToken до сохранения = %q, %v; ожидались пустая строка и nil", token, err)
	}
	if err := st.SaveHostToken(ctx, "secret-token"); err != nil {
		t.Fatalf("SaveHostToken: %v", err)
	}

	if g, err := st.LoadGame(ctx); err != nil || g != nil {
		t.Fatalf("LoadGame до сохранения = %v, %v; ожидались nil и nil", g, err)
	}

	g, err := game.New(testPack("Тематический пакет"), []string{"Аня", "Боря"})
	if err != nil {
		t.Fatalf("game.New: %v", err)
	}
	if err := g.OpenQuestion(0); err != nil {
		t.Fatalf("OpenQuestion: %v", err)
	}
	if err := g.AwardAnswer("p1"); err != nil {
		t.Fatalf("AwardAnswer: %v", err)
	}
	if err := st.SaveGame(ctx, g); err != nil {
		t.Fatalf("SaveGame: %v", err)
	}

	undo := g.Clone()
	if err := undo.NextQuestion(); err != nil {
		t.Fatalf("NextQuestion: %v", err)
	}
	if err := st.SaveUndo(ctx, undo); err != nil {
		t.Fatalf("SaveUndo: %v", err)
	}

	// Закрываем и заново открываем базу: данные должны сохраниться.
	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	st2, err := Open(path)
	if err != nil {
		t.Fatalf("повторный Open: %v", err)
	}
	defer st2.Close()

	if token, err := st2.HostToken(ctx); err != nil || token != "secret-token" {
		t.Errorf("HostToken после перезапуска = %q, %v", token, err)
	}
	loaded, err := st2.LoadGame(ctx)
	if err != nil {
		t.Fatalf("LoadGame: %v", err)
	}
	if !reflect.DeepEqual(loaded, g) {
		t.Errorf("загруженная игра отличается от сохранённой:\nполучено: %+v\nожидалось: %+v", loaded, g)
	}
	loadedUndo, err := st2.LoadUndo(ctx)
	if err != nil {
		t.Fatalf("LoadUndo: %v", err)
	}
	if !reflect.DeepEqual(loadedUndo, undo) {
		t.Errorf("загруженный снимок отмены отличается от сохранённого")
	}

	if err := st2.ClearUndo(ctx); err != nil {
		t.Fatalf("ClearUndo: %v", err)
	}
	if loadedUndo, err = st2.LoadUndo(ctx); err != nil || loadedUndo != nil {
		t.Errorf("LoadUndo после ClearUndo = %v, %v; ожидались nil и nil", loadedUndo, err)
	}
	if err := st2.ClearGame(ctx); err != nil {
		t.Fatalf("ClearGame: %v", err)
	}
	if loaded, err = st2.LoadGame(ctx); err != nil || loaded != nil {
		t.Errorf("LoadGame после ClearGame = %v, %v; ожидались nil и nil", loaded, err)
	}
}

func TestNewID(t *testing.T) {
	seen := make(map[string]bool)
	for range 200 {
		id := NewID()
		if len(id) != 16 {
			t.Fatalf("длина ID = %d, ожидалось 16 (%q)", len(id), id)
		}
		if strings.Trim(id, "0123456789abcdef") != "" {
			t.Fatalf("ID содержит не шестнадцатеричные символы: %q", id)
		}
		if seen[id] {
			t.Fatalf("ID повторился: %q", id)
		}
		seen[id] = true
	}
}
