package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"svoi-igra/internal/game"
	"svoi-igra/internal/store"
)

// handleState — GET /api/state: публичное состояние игры для табло.
func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, http.StatusOK, s.view(false))
}

// handleHostState — GET /api/host/state: состояние игры с ответами для пульта ведущего.
func (s *Server) handleHostState(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, http.StatusOK, s.view(true))
}

// handleAction — POST /api/game/actions: единственный способ изменить игру.
// В ответе возвращается новое состояние для ведущего, а табло получает его по SSE.
func (s *Server) handleAction(w http.ResponseWriter, r *http.Request) {
	var action game.Action
	if err := decodeJSON(w, r, &action); err != nil {
		s.writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := s.applyAction(r.Context(), action); err != nil {
		s.writeActionError(w, err)
		return
	}
	s.hub.notify()
	s.writeJSON(w, http.StatusOK, s.view(true))
}

// writeActionError переводит ошибку применения действия в HTTP-статус:
// 400 — некорректное действие, 409 — конфликт с правилами, 500 — всё остальное.
func (s *Server) writeActionError(w http.ResponseWriter, err error) {
	var conflict *game.ConflictError
	switch {
	case errors.Is(err, game.ErrInvalidAction):
		s.writeError(w, http.StatusBadRequest, "invalid_action", err.Error())
	case errors.As(err, &conflict):
		s.writeError(w, http.StatusConflict, "conflict", conflict.Message)
	default:
		s.writeInternalError(w, err)
	}
}

// applyAction выполняет действие над игрой и сохраняет результат в базу.
// Действия сериализуются мьютексом, поэтому одновременные запросы не могут
// потерять изменения друг друга.
func (s *Server) applyAction(ctx context.Context, action game.Action) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch action.Type {
	case game.ActionStartGame:
		return s.startGameLocked(ctx, action)
	case game.ActionResetGame:
		return s.resetGameLocked(ctx)
	case game.ActionUndo:
		return s.undoLocked(ctx)
	}

	// Опечатка в типе действия — ошибка запроса (400), а не конфликт с состоянием игры.
	if !game.IsGameAction(action.Type) {
		return fmt.Errorf("%w: неизвестный тип действия %q", game.ErrInvalidAction, action.Type)
	}
	if s.state == nil {
		return &game.ConflictError{Message: "игра не запущена: сначала выполните start_game"}
	}

	// Действие применяется к копии: если правила его отклонили,
	// текущая игра останется нетронутой.
	next := s.state.Clone()
	if err := next.Apply(action); err != nil {
		return err
	}

	// Снимок предыдущего состояния даёт возможность отменить действие,
	// даже если сервер перезапустится между действиями.
	previous := s.state
	if err := s.store.SaveUndo(ctx, previous); err != nil {
		return fmt.Errorf("сохранить снимок для отмены: %w", err)
	}
	if err := s.store.SaveGame(ctx, next); err != nil {
		return fmt.Errorf("сохранить игру: %w", err)
	}
	s.state = next
	s.undo = previous
	return nil
}

// startGameLocked начинает новую игру по пакету packId с указанными игроками.
// Новая игра заменяет завершённую; недоигранную партию нужно сначала сбросить.
func (s *Server) startGameLocked(ctx context.Context, action game.Action) error {
	if s.state != nil && s.state.Phase != game.PhaseFinished {
		return &game.ConflictError{
			Message: "нельзя начать новую игру, пока текущая не завершена: завершите или сбросьте её",
		}
	}
	if action.PackID == "" {
		return fmt.Errorf("%w: для start_game нужно поле packId", game.ErrInvalidAction)
	}

	record, err := s.store.FindPack(ctx, action.PackID)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("%w: пакет вопросов %q не найден", game.ErrInvalidAction, action.PackID)
	}
	if err != nil {
		return fmt.Errorf("найти пакет %q: %w", action.PackID, err)
	}

	next, err := game.New(record.Pack, action.Players)
	if err != nil {
		return err
	}
	if err := s.store.ClearUndo(ctx); err != nil {
		return fmt.Errorf("очистить снимок отмены: %w", err)
	}
	if err := s.store.SaveGame(ctx, next); err != nil {
		return fmt.Errorf("сохранить игру: %w", err)
	}
	if err := s.clearPlayerTokensLocked(ctx); err != nil {
		return err
	}
	s.state = next
	s.undo = nil
	return nil
}

// resetGameLocked сбрасывает игру любого статуса (в том числе завершённую)
// и возвращает сервер в фазу idle. Повторный сброс пустой игры — не ошибка.
func (s *Server) resetGameLocked(ctx context.Context) error {
	if err := s.store.ClearGame(ctx); err != nil {
		return fmt.Errorf("удалить текущую игру: %w", err)
	}
	if err := s.store.ClearUndo(ctx); err != nil {
		return fmt.Errorf("очистить снимок отмены: %w", err)
	}
	if err := s.clearPlayerTokensLocked(ctx); err != nil {
		return err
	}
	s.state = nil
	s.undo = nil
	return nil
}

// undoLocked возвращает игру к состоянию перед последним действием.
// Отменить можно только одно действие: после отмены снимок стирается.
func (s *Server) undoLocked(ctx context.Context) error {
	if s.undo == nil {
		return &game.ConflictError{Message: "отменять нечего: предыдущего действия нет"}
	}
	next := s.undo
	if err := s.store.ClearUndo(ctx); err != nil {
		return fmt.Errorf("очистить снимок отмены: %w", err)
	}
	if err := s.store.SaveGame(ctx, next); err != nil {
		return fmt.Errorf("сохранить игру после отмены: %w", err)
	}
	s.state = next
	s.undo = nil
	return nil
}
