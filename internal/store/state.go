package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"svoi-igra/internal/game"
)

// Ключи таблицы settings.
const (
	keyHostToken    = "host_token"
	keyCurrentGame  = "current_game"
	keyUndoGame     = "undo_game"
	keyPlayerTokens = "player_tokens"
)

// HostToken возвращает сохранённый токен ведущего или пустую строку.
func (s *Store) HostToken(ctx context.Context) (string, error) {
	return s.setting(ctx, keyHostToken)
}

// SaveHostToken сохраняет токен ведущего.
func (s *Store) SaveHostToken(ctx context.Context, token string) error {
	return s.setSetting(ctx, keyHostToken, token)
}

// LoadPlayerTokens возвращает сохранённые токены игроков (токен → id игрока).
// Если токенов ещё нет, возвращается пустая карта.
func (s *Store) LoadPlayerTokens(ctx context.Context) (map[string]string, error) {
	raw, err := s.setting(ctx, keyPlayerTokens)
	if err != nil {
		return nil, err
	}
	tokens := make(map[string]string)
	if raw == "" {
		return tokens, nil
	}
	if err := json.Unmarshal([]byte(raw), &tokens); err != nil {
		return nil, fmt.Errorf("разобрать токены игроков: %w", err)
	}
	if tokens == nil {
		tokens = make(map[string]string)
	}
	return tokens, nil
}

// SavePlayerTokens сохраняет токены игроков; пустая карта удаляет сохранение.
func (s *Store) SavePlayerTokens(ctx context.Context, tokens map[string]string) error {
	if len(tokens) == 0 {
		return s.deleteSetting(ctx, keyPlayerTokens)
	}
	data, err := json.Marshal(tokens)
	if err != nil {
		return fmt.Errorf("сериализовать токены игроков: %w", err)
	}
	return s.setSetting(ctx, keyPlayerTokens, string(data))
}

// LoadGame возвращает текущую игру или nil, если игры нет.
func (s *Store) LoadGame(ctx context.Context) (*game.Game, error) {
	return s.loadGame(ctx, keyCurrentGame)
}

// SaveGame сохраняет текущую игру.
func (s *Store) SaveGame(ctx context.Context, g *game.Game) error {
	return s.saveGame(ctx, keyCurrentGame, g)
}

// ClearGame удаляет текущую игру.
func (s *Store) ClearGame(ctx context.Context) error {
	return s.deleteSetting(ctx, keyCurrentGame)
}

// LoadUndo возвращает снимок игры для отмены последнего действия или nil.
func (s *Store) LoadUndo(ctx context.Context) (*game.Game, error) {
	return s.loadGame(ctx, keyUndoGame)
}

// SaveUndo сохраняет снимок игры для отмены последнего действия.
func (s *Store) SaveUndo(ctx context.Context, g *game.Game) error {
	return s.saveGame(ctx, keyUndoGame, g)
}

// ClearUndo удаляет снимок для отмены.
func (s *Store) ClearUndo(ctx context.Context) error {
	return s.deleteSetting(ctx, keyUndoGame)
}

// setting читает значение из таблицы settings; отсутствие ключа — не ошибка.
func (s *Store) setting(ctx context.Context, key string) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("прочитать настройку %q: %w", key, err)
	}
	return value, nil
}

// setSetting создаёт или обновляет значение в таблице settings.
func (s *Store) setSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value)
	if err != nil {
		return fmt.Errorf("сохранить настройку %q: %w", key, err)
	}
	return nil
}

// deleteSetting удаляет ключ из таблицы settings; отсутствие ключа — не ошибка.
func (s *Store) deleteSetting(ctx context.Context, key string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, key); err != nil {
		return fmt.Errorf("удалить настройку %q: %w", key, err)
	}
	return nil
}

// loadGame читает игру, сохранённую в JSON под ключом key.
func (s *Store) loadGame(ctx context.Context, key string) (*game.Game, error) {
	value, err := s.setting(ctx, key)
	if err != nil || value == "" {
		return nil, err
	}
	var g game.Game
	if err := json.Unmarshal([]byte(value), &g); err != nil {
		return nil, fmt.Errorf("разобрать сохранённую игру %q: %w", key, err)
	}
	return &g, nil
}

// saveGame сериализует игру в JSON и сохраняет под ключом key.
func (s *Store) saveGame(ctx context.Context, key string, g *game.Game) error {
	if g == nil {
		return s.deleteSetting(ctx, key)
	}
	data, err := json.Marshal(g)
	if err != nil {
		return fmt.Errorf("сериализовать игру %q: %w", key, err)
	}
	return s.setSetting(ctx, key, string(data))
}
