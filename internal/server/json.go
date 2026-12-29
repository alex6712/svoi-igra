package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// maxJSONBody — максимальный размер JSON-тела запроса к API.
const maxJSONBody = 1 << 20 // 1 МиБ

// errorResponse — единый формат ошибок API: {"error": {"code": "...", "message": "..."}}.
type errorResponse struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// writeJSON отправляет value в формате JSON с указанным статусом.
func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		// Заголовки уже отправлены, поэтому клиенту помочь нельзя — только записать в лог.
		s.logger.Warn("не удалось записать JSON-ответ", "err", err)
	}
}

// writeError отправляет ошибку в едином формате.
func (s *Server) writeError(w http.ResponseWriter, status int, code, message string) {
	s.writeJSON(w, status, errorResponse{Error: apiError{Code: code, Message: message}})
}

// writeInternalError записывает подробности в лог, а клиенту отдаёт 500 без деталей.
func (s *Server) writeInternalError(w http.ResponseWriter, err error) {
	s.logger.Error("внутренняя ошибка сервера", "err", err)
	s.writeError(w, http.StatusInternalServerError, "internal", "внутренняя ошибка сервера")
}

// decodeJSON читает тело запроса в dst. Тело ограничено maxJSONBody,
// неизвестные поля и данные после JSON-объекта считаются ошибкой.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return fmt.Errorf("тело запроса больше %d байт", maxJSONBody)
		}
		return fmt.Errorf("не удалось разобрать JSON: %v", err)
	}
	if err := dec.Decode(new(struct{})); !errors.Is(err, io.EOF) {
		return errors.New("после JSON-объекта есть лишние данные")
	}
	return nil
}

// readBodyLimited читает тело запроса целиком, но не больше limit байт.
func readBodyLimited(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return nil, fmt.Errorf("данные больше %d байт", limit)
		}
		return nil, fmt.Errorf("прочитать тело запроса: %w", err)
	}
	return data, nil
}
