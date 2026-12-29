package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"

	"svoi-igra/internal/game"
)

type joinPlayerRequest struct {
	PlayerID string `json:"playerId"`
}

type joinPlayerResponse struct {
	PlayerID string `json:"playerId"`
	Token    string `json:"token"`
}

type playerResponse struct {
	PlayerID string `json:"playerId"`
}

// handleJoinPlayer — POST /api/players/join: телефон выбирает своего игрока
// и получает токен для нажатия кнопки. Токен не даёт доступа к пульту ведущего.
// Повторное подключение того же игрока заменяет старый токен.
func (s *Server) handleJoinPlayer(w http.ResponseWriter, r *http.Request) {
	var req joinPlayerRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if req.PlayerID == "" {
		s.writeError(w, http.StatusBadRequest, "invalid_action", "для подключения игрока нужно поле playerId")
		return
	}

	token, err := generatePlayerToken()
	if err != nil {
		s.writeInternalError(w, err)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == nil || !playerExists(s.state, req.PlayerID) {
		s.writeError(w, http.StatusConflict, "conflict", "игра ещё не начата или такой игрок не участвует")
		return
	}

	next := make(map[string]string, len(s.playerTokens)+1)
	for existingToken, playerID := range s.playerTokens {
		if playerID != req.PlayerID {
			next[existingToken] = playerID
		}
	}
	next[token] = req.PlayerID
	if err := s.store.SavePlayerTokens(r.Context(), next); err != nil {
		s.writeInternalError(w, err)
		return
	}
	s.playerTokens = next
	s.writeJSON(w, http.StatusOK, joinPlayerResponse{PlayerID: req.PlayerID, Token: token})
}

// handlePlayerMe — GET /api/players/me: проверяет, что токен игрока ещё
// действует, и возвращает id игрока. Нужен странице /play после перезагрузки.
func (s *Server) handlePlayerMe(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	s.mu.RLock()
	playerID, playerOK := s.playerTokens[token]
	valid := token != "" && playerOK && s.state != nil && playerExists(s.state, playerID)
	s.mu.RUnlock()
	if !valid {
		s.writeError(w, http.StatusUnauthorized, "unauthorized", "нужен верный токен игрока")
		return
	}
	s.writeJSON(w, http.StatusOK, playerResponse{PlayerID: playerID})
}

// handleBuzz — POST /api/play/buzz: игрок нажимает кнопку. Порядок прихода
// запросов под мьютексом определяет, кто нажал первым. Нажатие не создаёт
// снимок отмены ведущего, но сразу сохраняется в базу и рассылается по SSE.
func (s *Server) handleBuzz(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	s.mu.Lock()
	defer s.mu.Unlock()

	playerID, ok := s.playerTokens[token]
	if token == "" || !ok || s.state == nil || !playerExists(s.state, playerID) {
		s.writeError(w, http.StatusUnauthorized, "unauthorized", "нужен верный токен игрока")
		return
	}

	next := s.state.Clone()
	if err := next.Buzz(playerID); err != nil {
		s.writeActionError(w, err)
		return
	}
	if err := s.store.SaveGame(r.Context(), next); err != nil {
		s.writeInternalError(w, err)
		return
	}
	s.state = next
	s.hub.notify()
	s.writeJSON(w, http.StatusOK, game.BuildView(s.state, false))
}

// clearPlayerTokensLocked сбрасывает подключения телефонов при старте новой
// игры или сбросе партии. Вызывается под s.mu.Lock.
func (s *Server) clearPlayerTokensLocked(ctx context.Context) error {
	if err := s.store.SavePlayerTokens(ctx, nil); err != nil {
		return fmt.Errorf("очистить токены игроков: %w", err)
	}
	s.playerTokens = make(map[string]string)
	return nil
}

// playerExists сообщает, участвует ли игрок с таким id в игре.
func playerExists(g *game.Game, playerID string) bool {
	for _, player := range g.Players {
		if player.ID == playerID {
			return true
		}
	}
	return false
}

// generatePlayerToken возвращает случайный токен игрока из 32 шестнадцатеричных символов.
func generatePlayerToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("сгенерировать токен игрока: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
