package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// keepaliveInterval — как часто SSE-поток шлёт комментарий-пульс, чтобы
// соединение не считалось простаивающим.
const keepaliveInterval = 25 * time.Second

// hub рассылает SSE-подписчикам сигнал «состояние изменилось».
type hub struct {
	mu          sync.Mutex
	subscribers map[chan struct{}]struct{}
}

func newHub() *hub {
	return &hub{subscribers: make(map[chan struct{}]struct{})}
}

// subscribe создаёт канал уведомлений для одного SSE-клиента.
func (h *hub) subscribe() chan struct{} {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	h.subscribers[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

// unsubscribe убирает канал из рассылки (клиент отключился).
func (h *hub) unsubscribe(ch chan struct{}) {
	h.mu.Lock()
	delete(h.subscribers, ch)
	h.mu.Unlock()
}

// notify будит всех подписчиков. Если клиент ещё не обработал предыдущий
// сигнал, новый ему не нужен: проснувшись, он всё равно прочитает актуальное состояние.
func (h *hub) notify() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subscribers {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// handleEvents — GET /api/events: поток Server-Sent Events с состоянием игры.
//
// Без параметра token отдаётся публичное представление для табло, с верным
// токеном (?token=…) — представление для ведущего. Каждое событие имеет имя
// state и содержит JSON-представление состояния в строке data. Сразу после
// подключения сервер отправляет текущее состояние, чтобы клиент не делал
// отдельный запрос и мог переподключиться в любой момент.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	host := false
	if token := r.URL.Query().Get("token"); token != "" {
		if !s.isHostToken(token) {
			s.writeError(w, http.StatusUnauthorized, "unauthorized", "неверный токен ведущего")
			return
		}
		host = true
	}

	ch := s.hub.subscribe()
	defer s.hub.unsubscribe(ch)

	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	header.Set("Connection", "keep-alive")
	header.Set("X-Accel-Buffering", "no") // запрещает буферизацию, если перед сервером стоит прокси
	w.WriteHeader(http.StatusOK)

	controller := http.NewResponseController(w)

	// send записывает текущее состояние и сбрасывает буфер. false означает,
	// что соединение с клиентом потеряно и обработчик должен завершиться.
	send := func() bool {
		data, err := json.Marshal(s.view(host))
		if err != nil {
			s.logger.Error("не удалось сериализовать состояние игры", "err", err)
			return false
		}
		if _, err := fmt.Fprintf(w, "event: state\ndata: %s\n\n", data); err != nil {
			return false
		}
		return controller.Flush() == nil
	}

	if !send() {
		return
	}

	ticker := time.NewTicker(keepaliveInterval)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			if !send() {
				return
			}
		case <-ticker.C:
			// Строка, начинающаяся с двоеточия, — комментарий SSE: клиент её игнорирует.
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
			if err := controller.Flush(); err != nil {
				return
			}
		}
	}
}
