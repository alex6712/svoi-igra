package store

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPlayerTokensSurviveReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	st := openTestStore(t, path)

	tokens, err := st.LoadPlayerTokens(ctx)
	if err != nil || len(tokens) != 0 {
		t.Fatalf("LoadPlayerTokens до сохранения = %v, %v; ожидалась пустая карта", tokens, err)
	}

	want := map[string]string{"token-a": "p1", "token-b": "p2"}
	if err := st.SavePlayerTokens(ctx, want); err != nil {
		t.Fatalf("SavePlayerTokens: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	st2, err := Open(path)
	if err != nil {
		t.Fatalf("повторный Open: %v", err)
	}
	defer st2.Close()
	loaded, err := st2.LoadPlayerTokens(ctx)
	if err != nil {
		t.Fatalf("LoadPlayerTokens после перезапуска: %v", err)
	}
	if !reflect.DeepEqual(loaded, want) {
		t.Errorf("токены после перезапуска = %v, ожидались %v", loaded, want)
	}

	if err := st2.SavePlayerTokens(ctx, nil); err != nil {
		t.Fatalf("SavePlayerTokens(nil): %v", err)
	}
	loaded, err = st2.LoadPlayerTokens(ctx)
	if err != nil || len(loaded) != 0 {
		t.Errorf("LoadPlayerTokens после очистки = %v, %v", loaded, err)
	}
}
