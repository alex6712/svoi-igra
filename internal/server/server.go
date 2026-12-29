// Package server предоставляет HTTP API, поток событий SSE и веб-интерфейс
// «Своей игры». Сервер хранит текущую игру в памяти, а каждое изменение
// сразу сохраняет в базу, поэтому перезапуск не теряет ход партии.
package server

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"svoi-igra/internal/game"
	"svoi-igra/internal/store"
)

// Config — параметры, необходимые серверу при создании.
type Config struct {
	Store    *store.Store
	Token    string // токен ведущего; пустой токен недопустим
	PacksDir string // папка с JSON-пакетами для POST /api/packs/reload
	Assets   fs.FS  // собранный фронтенд: index.html, assets/…
	Logger   *slog.Logger
}

// Server — HTTP-сервер игры. Создаётся через New, дальше используется только Handler.
type Server struct {
	store    *store.Store
	token    string
	packsDir string
	assets   fs.FS
	logger   *slog.Logger
	hub      *hub

	// mu защищает state и undo. Действия выполняются под mu.Lock,
	// чтение состояния для представлений и SSE — под mu.RLock.
	mu           sync.RWMutex
	state        *game.Game
	undo         *game.Game
	playerTokens map[string]string // токен игрока → id игрока текущей игры

	handler http.Handler
}

// New создаёт сервер и восстанавливает текущую игру и снимок отмены из базы.
func New(cfg Config) (*Server, error) {
	if cfg.Store == nil {
		return nil, errors.New("server: не задано хранилище")
	}
	if cfg.Token == "" {
		return nil, errors.New("server: не задан токен ведущего")
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	ctx := context.Background()
	state, err := cfg.Store.LoadGame(ctx)
	if err != nil {
		return nil, fmt.Errorf("загрузить текущую игру: %w", err)
	}
	undo, err := cfg.Store.LoadUndo(ctx)
	if err != nil {
		return nil, fmt.Errorf("загрузить снимок отмены: %w", err)
	}
	playerTokens, err := cfg.Store.LoadPlayerTokens(ctx)
	if err != nil {
		return nil, fmt.Errorf("загрузить токены игроков: %w", err)
	}

	s := &Server{
		store:        cfg.Store,
		token:        cfg.Token,
		packsDir:     cfg.PacksDir,
		assets:       cfg.Assets,
		logger:       logger,
		hub:          newHub(),
		state:        state,
		undo:         undo,
		playerTokens: playerTokens,
	}
	s.handler = s.routes()
	return s, nil
}

// Handler возвращает HTTP-обработчик сервера: API, SSE и статику фронтенда.
func (s *Server) Handler() http.Handler {
	return s.handler
}

// routes регистрирует все маршруты. Шаблоны с методом и {id} поддерживаются
// стандартным http.ServeMux начиная с Go 1.22, поэтому сторонний роутер не нужен.
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()

	// Публичные методы: доступны табло и любому клиенту в сети.
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/events", s.handleEvents)
	mux.HandleFunc("GET /api/packs", s.handleListPacks)

	// Подключение телефонов игроков: токен игрока выдаётся сервером при выборе
	// своего имени и не даёт доступа к действиям ведущего.
	mux.HandleFunc("POST /api/players/join", s.handleJoinPlayer)
	mux.HandleFunc("GET /api/players/me", s.handlePlayerMe)
	mux.HandleFunc("POST /api/play/buzz", s.handleBuzz)

	// Методы ведущего: требуют заголовок Authorization: Bearer <токен>.
	mux.Handle("GET /api/host/state", s.requireHost(s.handleHostState))
	mux.Handle("POST /api/game/actions", s.requireHost(s.handleAction))
	mux.Handle("GET /api/packs/{id}", s.requireHost(s.handleGetPack))
	mux.Handle("POST /api/packs", s.requireHost(s.handleCreatePack))
	mux.Handle("POST /api/packs/import", s.requireHost(s.handleImportPack))
	mux.Handle("POST /api/packs/import-url", s.requireHost(s.handleImportPackURL))
	mux.Handle("POST /api/packs/reload", s.requireHost(s.handleReloadPacks))
	mux.Handle("DELETE /api/packs/{id}", s.requireHost(s.handleDeletePack))

	// Всё остальное — статика фронтенда и SPA-маршруты / и /host.
	mux.Handle("/", s.spaHandler())

	return s.logRequests(s.recoverPanics(mux))
}

// view собирает представление текущего состояния игры для табло или ведущего.
func (s *Server) view(host bool) game.View {
	s.mu.RLock()
	defer s.mu.RUnlock()
	view := game.BuildView(s.state, host)
	view.CanUndo = s.undo != nil
	return view
}

// recoverPanics превращает панику в обработчике в ответ 500 и запись в лог,
// чтобы одна ошибка не роняла сервер во время игры.
func (s *Server) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			if recovered == http.ErrAbortHandler {
				// Так net/http сообщает об обрыве соединения; обрабатывать нечего.
				panic(recovered)
			}
			s.logger.Error("паника в обработчике",
				"method", r.Method,
				"path", r.URL.Path,
				"panic", recovered,
				"stack", string(debug.Stack()),
			)
			s.writeError(w, http.StatusInternalServerError, "internal", "внутренняя ошибка сервера")
		}()
		next.ServeHTTP(w, r)
	})
}

// statusRecorder запоминает код ответа для журнала запросов.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Unwrap позволяет http.NewResponseController (нужен для SSE) добраться
// до исходного ResponseWriter и его метода Flush.
func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

// logRequests пишет в лог вызовы API (кроме долгоживущего потока событий).
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)

		if strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/events" {
			s.logger.Info("запрос",
				"method", r.Method,
				"path", r.URL.Path,
				"status", recorder.status,
				"duration", time.Since(started).Round(time.Millisecond),
			)
		}
	})
}
