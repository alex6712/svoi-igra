package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"svoi-igra/internal/store"
)

const testToken = "test-secret-token"

// serverTestPackJSON после сортировки вопросов по номиналу:
// cell 0 — Тема А / 100 / cat_in_bag, cell 1 — Тема А / 300 / normal,
// cell 2 — Тема Б / 200 / normal.
const serverTestPackJSON = `{
  "title": "Серверный пакет",
  "themes": [
    {"name": "Тема А", "questions": [
      {"value": 300, "text": "Вопрос 300", "answer": "Ответ 300"},
      {"value": 100, "type": "cat_in_bag", "text": "Вопрос 100", "answer": "Ответ 100"}
    ]},
    {"name": "Тема Б", "questions": [
      {"value": 200, "text": "Вопрос Б", "answer": "Ответ Б"}
    ]}
  ],
  "final": {"theme": "Финал", "text": "Финальный вопрос", "answer": "Финальный ответ"}
}`

type testEnv struct {
	t        *testing.T
	store    *store.Store
	packsDir string
	httpURL  string
	server   *Server
	client   *http.Client
}

func newTestEnv(t *testing.T, assets fs.FS) *testEnv {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	if assets == nil {
		assets = fstest.MapFS{
			"index.html":    &fstest.MapFile{Data: []byte("<!doctype html><title>Своя игра</title>")},
			"assets/app.js": &fstest.MapFile{Data: []byte("console.log('app')")},
		}
	}
	packsDir := filepath.Join(dir, "packs")
	if err := os.MkdirAll(packsDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	srv, err := New(Config{
		Store:    st,
		Token:    testToken,
		PacksDir: packsDir,
		Assets:   assets,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	httpServer := httptest.NewServer(srv.Handler())
	t.Cleanup(httpServer.Close)

	return &testEnv{
		t:        t,
		store:    st,
		packsDir: packsDir,
		httpURL:  httpServer.URL,
		server:   srv,
		client:   httpServer.Client(),
	}
}

type apiResult struct {
	Status int
	Body   []byte
	Header http.Header
}

func (r apiResult) json(t *testing.T) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(r.Body, &value); err != nil {
		t.Fatalf("ответ не является JSON-объектом (статус %d): %s", r.Status, r.Body)
	}
	return value
}

func (e *testEnv) request(method, path string, body []byte, headers map[string]string) apiResult {
	e.t.Helper()
	req, err := http.NewRequest(method, e.httpURL+path, bytes.NewReader(body))
	if err != nil {
		e.t.Fatalf("http.NewRequest: %v", err)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("прочитать ответ %s %s: %v", method, path, err)
	}
	return apiResult{Status: resp.StatusCode, Body: data, Header: resp.Header}
}

// requestJSON отправляет payload в JSON и при непустом token добавляет заголовок Authorization.
func (e *testEnv) requestJSON(method, path string, payload any, token string) apiResult {
	e.t.Helper()
	var body []byte
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			e.t.Fatalf("json.Marshal: %v", err)
		}
	}
	headers := map[string]string{}
	if payload != nil {
		headers["Content-Type"] = "application/json"
	}
	if token != "" {
		headers["Authorization"] = "Bearer " + token
	}
	return e.request(method, path, body, headers)
}

func (e *testEnv) hostJSON(method, path string, payload any) apiResult {
	e.t.Helper()
	return e.requestJSON(method, path, payload, testToken)
}

// action отправляет действие ведущего и требует успешного ответа 200.
func (e *testEnv) action(payload map[string]any) map[string]any {
	e.t.Helper()
	res := e.hostJSON(http.MethodPost, "/api/game/actions", payload)
	if res.Status != http.StatusOK {
		e.t.Fatalf("действие %v отклонено: статус %d, тело %s", payload, res.Status, res.Body)
	}
	return res.json(e.t)
}

func (e *testEnv) createPack() string {
	e.t.Helper()
	res := e.hostJSON(http.MethodPost, "/api/packs", json.RawMessage(serverTestPackJSON))
	if res.Status != http.StatusCreated {
		e.t.Fatalf("создание пакета: статус %d, тело %s", res.Status, res.Body)
	}
	return res.json(e.t)["id"].(string)
}

func requireStatus(t *testing.T, res apiResult, want int) {
	t.Helper()
	if res.Status != want {
		t.Fatalf("статус = %d, ожидался %d; тело: %s", res.Status, want, res.Body)
	}
}

func requireErrorCode(t *testing.T, res apiResult, wantStatus int, wantCode string) {
	t.Helper()
	requireStatus(t, res, wantStatus)
	errorObject, ok := res.json(t)["error"].(map[string]any)
	if !ok {
		t.Fatalf("в ответе нет объекта error: %s", res.Body)
	}
	if errorObject["code"] != wantCode {
		t.Errorf("код ошибки = %v, ожидался %q; тело: %s", errorObject["code"], wantCode, res.Body)
	}
	if message, _ := errorObject["message"].(string); message == "" {
		t.Errorf("в ошибке нет сообщения: %s", res.Body)
	}
}

func scoreOf(t *testing.T, view map[string]any, playerID string) int {
	t.Helper()
	players, ok := view["players"].([]any)
	if !ok {
		t.Fatalf("в представлении нет игроков: %v", view)
	}
	for _, item := range players {
		player := item.(map[string]any)
		if player["id"] == playerID {
			return int(player["score"].(float64))
		}
	}
	t.Fatalf("игрок %q не найден в представлении", playerID)
	return 0
}

func TestHostEndpointsRequireToken(t *testing.T) {
	e := newTestEnv(t, nil)
	packID := e.createPack()

	endpoints := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/host/state", nil},
		{http.MethodPost, "/api/game/actions", map[string]any{"type": "reset_game"}},
		{http.MethodGet, "/api/packs/" + packID, nil},
		{http.MethodPost, "/api/packs", json.RawMessage(serverTestPackJSON)},
		{http.MethodPost, "/api/packs/import", json.RawMessage(serverTestPackJSON)},
		{http.MethodPost, "/api/packs/import-url", map[string]any{"url": "https://example.com/pack.json"}},
		{http.MethodPost, "/api/packs/reload", nil},
		{http.MethodDelete, "/api/packs/" + packID, nil},
	}
	for _, endpoint := range endpoints {
		for _, token := range []string{"", "wrong-token"} {
			res := e.requestJSON(endpoint.method, endpoint.path, endpoint.body, token)
			requireErrorCode(t, res, http.StatusUnauthorized, "unauthorized")
		}
	}

	// Публичные методы работают без токена.
	for _, path := range []string{"/api/state", "/api/packs"} {
		res := e.requestJSON(http.MethodGet, path, nil, "")
		requireStatus(t, res, http.StatusOK)
	}
}

func TestStaticAndSPA(t *testing.T) {
	e := newTestEnv(t, nil)

	for _, path := range []string{"/", "/board", "/board/", "/host", "/host/", "/play", "/play/"} {
		res := e.request(http.MethodGet, path, nil, nil)
		requireStatus(t, res, http.StatusOK)
		if !strings.Contains(string(res.Body), "<title>Своя игра</title>") {
			t.Errorf("GET %s вернул не index.html: %s", path, res.Body)
		}
		if got := res.Header.Get("Cache-Control"); got != "no-cache" {
			t.Errorf("GET %s: Cache-Control = %q, ожидалось no-cache", path, got)
		}
	}

	res := e.request(http.MethodGet, "/assets/app.js", nil, nil)
	requireStatus(t, res, http.StatusOK)
	if got := res.Header.Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Errorf("GET /assets/app.js: Cache-Control = %q, ожидалось immutable-кеширование", got)
	}

	res = e.request(http.MethodGet, "/missing.js", nil, nil)
	requireStatus(t, res, http.StatusNotFound)

	res = e.request(http.MethodGet, "/api/unknown", nil, nil)
	requireErrorCode(t, res, http.StatusNotFound, "not_found")

	res = e.request(http.MethodPost, "/", []byte("x"), nil)
	requireStatus(t, res, http.StatusMethodNotAllowed)

	// Если фронтенд не встроен, сервер честно сообщает об этом.
	empty := newTestEnv(t, fstest.MapFS{})
	res = empty.request(http.MethodGet, "/", nil, nil)
	requireStatus(t, res, http.StatusServiceUnavailable)
	res = empty.request(http.MethodGet, "/api/unknown", nil, nil)
	requireErrorCode(t, res, http.StatusNotFound, "not_found")
}

func TestGameFlowViaHTTP(t *testing.T) {
	e := newTestEnv(t, nil)
	packID := e.createPack()

	// Список пакетов публичный и не содержит ответов.
	res := e.requestJSON(http.MethodGet, "/api/packs", nil, "")
	requireStatus(t, res, http.StatusOK)
	if strings.Contains(string(res.Body), "Ответ 300") {
		t.Errorf("список пакетов раскрывает ответы: %s", res.Body)
	}
	var packs []map[string]any
	if err := json.Unmarshal(res.Body, &packs); err != nil {
		t.Fatalf("разобрать список пакетов: %v", err)
	}
	if len(packs) != 1 {
		t.Fatalf("в списке %d пакетов, ожидался 1", len(packs))
	}
	summary := packs[0]
	if summary["title"] != "Серверный пакет" || summary["themeCount"] != float64(2) ||
		summary["questionCount"] != float64(3) || summary["catInBagCount"] != float64(1) ||
		summary["hasFinal"] != true || summary["id"] != packID {
		t.Errorf("краткие сведения о пакете = %v", summary)
	}

	// Полный пакет с ответами доступен ведущему.
	res = e.hostJSON(http.MethodGet, "/api/packs/"+packID, nil)
	requireStatus(t, res, http.StatusOK)
	if !strings.Contains(string(res.Body), "Ответ 300") || res.json(t)["id"] != packID {
		t.Errorf("GET /api/packs/{id} вернул неожиданный ответ: %s", res.Body)
	}

	// Начинаем игру.
	view := e.action(map[string]any{
		"type":    "start_game",
		"packId":  packID,
		"players": []string{"Аня", "Боря"},
	})
	if view["phase"] != "board" {
		t.Fatalf("фаза после start_game = %v, ожидалась board", view["phase"])
	}
	if scoreOf(t, view, "p1") != 0 || scoreOf(t, view, "p2") != 0 {
		t.Errorf("начальные счета должны быть нулевыми: %v", view["players"])
	}
	if view["canUndo"] == true {
		t.Error("после старта игры отменять нечего, canUndo должен быть false")
	}

	// Публичное состояние не раскрывает ответы и типы вопросов.
	res = e.requestJSON(http.MethodGet, "/api/state", nil, "")
	requireStatus(t, res, http.StatusOK)
	for _, secret := range []string{"Ответ 300", "Ответ 100", "cat_in_bag", "Финальный вопрос", "Финальный ответ"} {
		if strings.Contains(string(res.Body), secret) {
			t.Errorf("публичное состояние раскрывает %q: %s", secret, res.Body)
		}
	}

	// Открываем обычный вопрос cell=1.
	view = e.action(map[string]any{"type": "open_question", "cell": 1})
	if view["phase"] != "question" || view["canUndo"] != true {
		t.Fatalf("после open_question фаза = %v, canUndo = %v", view["phase"], view["canUndo"])
	}
	hostBody, _ := json.Marshal(view)
	if !strings.Contains(string(hostBody), "Ответ 300") {
		t.Errorf("ведущий должен видеть ответ: %s", hostBody)
	}
	res = e.requestJSON(http.MethodGet, "/api/state", nil, "")
	if strings.Contains(string(res.Body), "Ответ 300") {
		t.Errorf("табло не должно видеть ответ до вскрытия: %s", res.Body)
	}

	// Повторное открытие вопроса — конфликт 409.
	res = e.hostJSON(http.MethodPost, "/api/game/actions", map[string]any{"type": "open_question", "cell": 2})
	requireErrorCode(t, res, http.StatusConflict, "conflict")

	// Отмена возвращает к табло и стирает саму возможность отмены.
	view = e.action(map[string]any{"type": "undo"})
	if view["phase"] != "board" || view["canUndo"] == true {
		t.Fatalf("после undo фаза = %v, canUndo = %v", view["phase"], view["canUndo"])
	}

	// Снова открываем вопрос и присуждаем очки Боре.
	e.action(map[string]any{"type": "open_question", "cell": 1})
	view = e.action(map[string]any{"type": "award_answer", "playerId": "p2"})
	if view["phase"] != "result" || scoreOf(t, view, "p2") != 300 {
		t.Fatalf("после award_answer фаза = %v, счёт Бори = %d", view["phase"], scoreOf(t, view, "p2"))
	}
	res = e.requestJSON(http.MethodGet, "/api/state", nil, "")
	if !strings.Contains(string(res.Body), "Ответ 300") {
		t.Errorf("после вскрытия ответ должен быть виден на табло: %s", res.Body)
	}
	view = e.action(map[string]any{"type": "next_question"})
	if view["phase"] != "board" || view["result"] != nil {
		t.Fatalf("после next_question фаза = %v, result = %v", view["phase"], view["result"])
	}

	// «Кот в мешке»: cell=0.
	view = e.action(map[string]any{"type": "open_question", "cell": 0})
	if view["phase"] != "cat_in_bag" {
		t.Fatalf("фаза = %v, ожидалась cat_in_bag", view["phase"])
	}
	current := view["currentQuestion"].(map[string]any)
	if current["type"] != "cat_in_bag" || current["text"] != nil || current["minStake"] != float64(100) || current["maxStake"] != float64(300) {
		t.Errorf("currentQuestion в фазе cat_in_bag = %v", current)
	}
	res = e.requestJSON(http.MethodGet, "/api/state", nil, "")
	if strings.Contains(string(res.Body), "Вопрос 100") {
		t.Errorf("табло не должно видеть текст кота в мешке до назначения: %s", res.Body)
	}
	view = e.action(map[string]any{"type": "assign_cat", "playerId": "p1", "stake": 100})
	if view["phase"] != "question" {
		t.Fatalf("фаза после assign_cat = %v", view["phase"])
	}
	view = e.action(map[string]any{"type": "judge_cat", "correct": true})
	if scoreOf(t, view, "p1") != 100 {
		t.Errorf("счёт Ани = %d, ожидалось 100", scoreOf(t, view, "p1"))
	}
	e.action(map[string]any{"type": "next_question"})

	// Финал.
	view = e.action(map[string]any{"type": "start_final"})
	if view["phase"] != "final_wager" {
		t.Fatalf("фаза после start_final = %v", view["phase"])
	}
	res = e.requestJSON(http.MethodGet, "/api/state", nil, "")
	if strings.Contains(string(res.Body), "Финальный вопрос") || strings.Contains(string(res.Body), "Финальный ответ") {
		t.Errorf("табло в фазе ставок раскрывает финал: %s", res.Body)
	}
	e.action(map[string]any{"type": "set_final_wagers", "wagers": map[string]int{"p1": 100, "p2": 0}})
	view = e.action(map[string]any{"type": "reveal_final_question"})
	if view["phase"] != "final_question" {
		t.Fatalf("фаза = %v, ожидалась final_question", view["phase"])
	}
	res = e.requestJSON(http.MethodGet, "/api/state", nil, "")
	if !strings.Contains(string(res.Body), "Финальный вопрос") {
		t.Errorf("табло должно показывать финальный вопрос: %s", res.Body)
	}
	if strings.Contains(string(res.Body), "Финальный ответ") {
		t.Errorf("табло не должно показывать ответ до показа: %s", res.Body)
	}
	e.action(map[string]any{"type": "reveal_final_answer"})
	e.action(map[string]any{"type": "judge_final", "playerId": "p1", "verdict": "correct"})
	e.action(map[string]any{"type": "judge_final", "playerId": "p2", "verdict": "skipped"})
	view = e.action(map[string]any{"type": "finish_game"})
	if view["phase"] != "finished" || scoreOf(t, view, "p1") != 200 {
		t.Fatalf("после finish_game фаза = %v, счёт Ани = %d", view["phase"], scoreOf(t, view, "p1"))
	}
	res = e.requestJSON(http.MethodGet, "/api/state", nil, "")
	if !strings.Contains(string(res.Body), "Финальный ответ") {
		t.Errorf("после финала табло должно показывать ответ: %s", res.Body)
	}

	// Сброс возвращает в idle.
	view = e.action(map[string]any{"type": "reset_game"})
	if view["phase"] != "idle" {
		t.Fatalf("фаза после reset_game = %v", view["phase"])
	}
	if _, ok := view["players"]; ok {
		t.Errorf("в фазе idle не должно быть игроков: %v", view)
	}
}

func TestActionErrors(t *testing.T) {
	e := newTestEnv(t, nil)

	res := e.hostJSON(http.MethodPost, "/api/game/actions", map[string]any{"type": "fly_to_the_moon"})
	requireErrorCode(t, res, http.StatusBadRequest, "invalid_action")

	// Действие до начала игры — конфликт.
	res = e.hostJSON(http.MethodPost, "/api/game/actions", map[string]any{"type": "open_question", "cell": 0})
	requireErrorCode(t, res, http.StatusConflict, "conflict")

	// Неизвестное поле в JSON.
	res = e.hostJSON(http.MethodPost, "/api/game/actions", map[string]any{"type": "reset_game", "extra": true})
	requireErrorCode(t, res, http.StatusBadRequest, "bad_request")

	// Битый JSON.
	res = e.request(http.MethodPost, "/api/game/actions", []byte("{not json"), map[string]string{
		"Authorization": "Bearer " + testToken,
		"Content-Type":  "application/json",
	})
	requireErrorCode(t, res, http.StatusBadRequest, "bad_request")

	// Сброс без игры идемпотентен.
	res = e.hostJSON(http.MethodPost, "/api/game/actions", map[string]any{"type": "reset_game"})
	requireStatus(t, res, http.StatusOK)

	// Отменять нечего.
	res = e.hostJSON(http.MethodPost, "/api/game/actions", map[string]any{"type": "undo"})
	requireErrorCode(t, res, http.StatusConflict, "conflict")

	// Ошибки старта игры.
	res = e.hostJSON(http.MethodPost, "/api/game/actions", map[string]any{
		"type": "start_game", "packId": "nope", "players": []string{"Аня", "Боря"},
	})
	requireErrorCode(t, res, http.StatusBadRequest, "invalid_action")

	packID := e.createPack()
	res = e.hostJSON(http.MethodPost, "/api/game/actions", map[string]any{
		"type": "start_game", "packId": packID, "players": []string{"Один"},
	})
	requireErrorCode(t, res, http.StatusBadRequest, "invalid_action")

	// Игра запущена: проверяем отсутствие обязательных полей действия.
	e.action(map[string]any{"type": "start_game", "packId": packID, "players": []string{"Аня", "Боря"}})
	res = e.hostJSON(http.MethodPost, "/api/game/actions", map[string]any{"type": "open_question"})
	requireErrorCode(t, res, http.StatusBadRequest, "invalid_action")

	// Вторую игру поверх идущей начать нельзя.
	res = e.hostJSON(http.MethodPost, "/api/game/actions", map[string]any{
		"type": "start_game", "packId": packID, "players": []string{"Аня", "Боря"},
	})
	requireErrorCode(t, res, http.StatusConflict, "conflict")

	// Неизвестный идентификатор вопроса.
	res = e.hostJSON(http.MethodPost, "/api/game/actions", map[string]any{"type": "open_question", "cell": 99})
	requireErrorCode(t, res, http.StatusBadRequest, "invalid_action")
}

func TestRestartPreservesGameAndUndo(t *testing.T) {
	e := newTestEnv(t, nil)
	packID := e.createPack()
	e.action(map[string]any{"type": "start_game", "packId": packID, "players": []string{"Аня", "Боря"}})
	e.action(map[string]any{"type": "open_question", "cell": 1}) // фаза question, отмена вернёт к board

	// Новый экземпляр сервера на той же базе имитирует перезапуск процесса.
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	restarted, err := New(Config{Store: e.store, Token: testToken, PacksDir: e.packsDir, Assets: fstest.MapFS{}, Logger: logger})
	if err != nil {
		t.Fatalf("server.New после перезапуска: %v", err)
	}
	httpServer := httptest.NewServer(restarted.Handler())
	t.Cleanup(httpServer.Close)
	e2 := &testEnv{t: t, store: e.store, packsDir: e.packsDir, httpURL: httpServer.URL, server: restarted, client: httpServer.Client()}

	res := e2.hostJSON(http.MethodGet, "/api/host/state", nil)
	requireStatus(t, res, http.StatusOK)
	if body := res.json(t); body["phase"] != "question" || body["canUndo"] != true {
		t.Fatalf("после перезапуска фаза = %v, canUndo = %v; ожидались question и true", body["phase"], body["canUndo"])
	}

	view := e2.action(map[string]any{"type": "undo"})
	if view["phase"] != "board" || view["canUndo"] == true {
		t.Fatalf("после undo фаза = %v, canUndo = %v; ожидались board и false", view["phase"], view["canUndo"])
	}
}

func TestPackImportEndpoints(t *testing.T) {
	e := newTestEnv(t, nil)
	authHeaders := map[string]string{"Authorization": "Bearer " + testToken}

	// 1. Загрузка файла через multipart.
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", "my-pack.json")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := part.Write([]byte(serverTestPackJSON)); err != nil {
		t.Fatalf("записать часть: %v", err)
	}
	writer.Close()
	res := e.request(http.MethodPost, "/api/packs/import", buf.Bytes(), map[string]string{
		"Content-Type":  writer.FormDataContentType(),
		"Authorization": authHeaders["Authorization"],
	})
	requireStatus(t, res, http.StatusCreated)
	if uploaded := res.json(t); uploaded["title"] != "Серверный пакет" || uploaded["origin"] != nil {
		t.Errorf("ответ на загрузку файла = %v", uploaded)
	}

	// 2. Битый файл.
	buf.Reset()
	writer = multipart.NewWriter(&buf)
	part, _ = writer.CreateFormFile("file", "bad.json")
	_, _ = part.Write([]byte(`{"title": "Плохой", "themes": []}`))
	writer.Close()
	res = e.request(http.MethodPost, "/api/packs/import", buf.Bytes(), map[string]string{
		"Content-Type":  writer.FormDataContentType(),
		"Authorization": authHeaders["Authorization"],
	})
	requireErrorCode(t, res, http.StatusBadRequest, "invalid_pack")

	// 3. Форма без файла.
	buf.Reset()
	writer = multipart.NewWriter(&buf)
	_ = writer.WriteField("other", "x")
	writer.Close()
	res = e.request(http.MethodPost, "/api/packs/import", buf.Bytes(), map[string]string{
		"Content-Type":  writer.FormDataContentType(),
		"Authorization": authHeaders["Authorization"],
	})
	requireErrorCode(t, res, http.StatusBadRequest, "bad_request")

	// 4. Импорт JSON-телом.
	res = e.hostJSON(http.MethodPost, "/api/packs", json.RawMessage(serverTestPackJSON))
	requireStatus(t, res, http.StatusCreated)
	jsonPackID := res.json(t)["id"].(string)
	res = e.hostJSON(http.MethodPost, "/api/packs", json.RawMessage(`{"title": "Нет тем", "themes": []}`))
	requireErrorCode(t, res, http.StatusBadRequest, "invalid_pack")

	// 5. Импорт по ссылке.
	packServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pack.json" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(strings.Replace(serverTestPackJSON, "Серверный пакет", "Пакет из сети", 1)))
	}))
	defer packServer.Close()

	networkURL := packServer.URL + "/pack.json"
	res = e.hostJSON(http.MethodPost, "/api/packs/import-url", map[string]any{"url": networkURL})
	requireStatus(t, res, http.StatusCreated)
	networkPack := res.json(t)
	if networkPack["title"] != "Пакет из сети" || networkPack["origin"] != "url:"+networkURL {
		t.Errorf("ответ на импорт по ссылке = %v", networkPack)
	}
	// Повторный импорт той же ссылки обновляет тот же пакет.
	res = e.hostJSON(http.MethodPost, "/api/packs/import-url", map[string]any{"url": networkURL})
	requireStatus(t, res, http.StatusOK)
	if res.json(t)["id"] != networkPack["id"] {
		t.Errorf("повторный импорт создал новый пакет: %v", res.json(t)["id"])
	}

	res = e.hostJSON(http.MethodPost, "/api/packs/import-url", map[string]any{"url": "ftp://example.com/p.json"})
	requireErrorCode(t, res, http.StatusBadRequest, "bad_request")
	res = e.hostJSON(http.MethodPost, "/api/packs/import-url", map[string]any{"url": packServer.URL + "/missing.json"})
	requireErrorCode(t, res, http.StatusBadGateway, "bad_gateway")
	res = e.hostJSON(http.MethodPost, "/api/packs/import-url", map[string]any{"url": "  "})
	requireErrorCode(t, res, http.StatusBadRequest, "bad_request")

	// 6. Синхронизация папки.
	diskPack := strings.Replace(serverTestPackJSON, "Серверный пакет", "Пакет из папки", 1)
	if err := os.WriteFile(filepath.Join(e.packsDir, "disk.json"), []byte(diskPack), 0o644); err != nil {
		t.Fatalf("записать disk.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(e.packsDir, "broken.json"), []byte(`{"title": "сломано"`), 0o644); err != nil {
		t.Fatalf("записать broken.json: %v", err)
	}
	res = e.hostJSON(http.MethodPost, "/api/packs/reload", nil)
	requireStatus(t, res, http.StatusOK)
	reload := res.json(t)
	if reload["added"] != float64(1) {
		t.Errorf("reload.added = %v, ожидалось 1; ответ: %s", reload["added"], res.Body)
	}
	problems, _ := reload["problems"].([]any)
	if len(problems) != 1 || !strings.Contains(problems[0].(string), "broken.json") {
		t.Errorf("reload.problems = %v, ожидалась одна проблема с broken.json", reload["problems"])
	}
	foundDisk := false
	for _, item := range reload["packs"].([]any) {
		pack := item.(map[string]any)
		if pack["title"] == "Пакет из папки" {
			foundDisk = true
			if pack["origin"] != "file:disk.json" {
				t.Errorf("origin пакета из папки = %v", pack["origin"])
			}
		}
	}
	if !foundDisk {
		t.Errorf("в ответе reload нет пакета из папки: %s", res.Body)
	}

	// 7. Итоговый публичный список: файл, JSON, ссылка и папка.
	res = e.requestJSON(http.MethodGet, "/api/packs", nil, "")
	requireStatus(t, res, http.StatusOK)
	var list []map[string]any
	if err := json.Unmarshal(res.Body, &list); err != nil {
		t.Fatalf("разобрать список пакетов: %v", err)
	}
	if len(list) != 4 {
		t.Errorf("в списке %d пакетов, ожидалось 4", len(list))
	}

	// 8. Удаление пакета.
	res = e.hostJSON(http.MethodDelete, "/api/packs/"+jsonPackID, nil)
	requireStatus(t, res, http.StatusNoContent)
	res = e.hostJSON(http.MethodDelete, "/api/packs/"+jsonPackID, nil)
	requireErrorCode(t, res, http.StatusNotFound, "not_found")
	res = e.hostJSON(http.MethodGet, "/api/packs/"+jsonPackID, nil)
	requireErrorCode(t, res, http.StatusNotFound, "not_found")
}

type sseEvent struct {
	Name string
	Data string
}

// readEvents разбирает поток SSE на события и отправляет их в канал out.
// Канал закрывается, когда поток заканчивается.
func readEvents(body io.Reader, out chan<- sseEvent) {
	defer close(out)
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)

	var name string
	var data []string
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "":
			if name != "" || len(data) > 0 {
				out <- sseEvent{Name: name, Data: strings.Join(data, "\n")}
			}
			name, data = "", nil
		case strings.HasPrefix(line, ":"):
			// Комментарий-пульс (keepalive) — пропускаем.
		case strings.HasPrefix(line, "event: "):
			name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data = append(data, strings.TrimPrefix(line, "data: "))
		}
	}
}

func waitEvent(t *testing.T, events <-chan sseEvent) sseEvent {
	t.Helper()
	select {
	case event, ok := <-events:
		if !ok {
			t.Fatal("поток SSE закрылся раньше времени")
		}
		return event
	case <-time.After(3 * time.Second):
		t.Fatal("не дождались события SSE за 3 секунды")
		return sseEvent{}
	}
}

func TestEventsStream(t *testing.T) {
	e := newTestEnv(t, nil)
	packID := e.createPack()
	e.action(map[string]any{"type": "start_game", "packId": packID, "players": []string{"Аня", "Боря"}})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Публичный поток для табло.
	publicReq, err := http.NewRequestWithContext(ctx, http.MethodGet, e.httpURL+"/api/events", nil)
	if err != nil {
		t.Fatalf("http.NewRequest: %v", err)
	}
	publicResp, err := e.client.Do(publicReq)
	if err != nil {
		t.Fatalf("подключение к /api/events: %v", err)
	}
	defer publicResp.Body.Close()
	if publicResp.StatusCode != http.StatusOK {
		t.Fatalf("статус публичного потока = %d, ожидался 200", publicResp.StatusCode)
	}
	if got := publicResp.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type потока = %q, ожидался text/event-stream", got)
	}
	publicEvents := make(chan sseEvent, 32)
	go readEvents(publicResp.Body, publicEvents)

	event := waitEvent(t, publicEvents)
	if event.Name != "state" || !strings.Contains(event.Data, `"phase":"board"`) {
		t.Fatalf("первое публичное событие = %+v, ожидалось состояние board", event)
	}
	if strings.Contains(event.Data, "Ответ 300") {
		t.Errorf("публичный поток SSE раскрывает ответ: %s", event.Data)
	}

	// Поток ведущего с токеном.
	hostReq, err := http.NewRequestWithContext(ctx, http.MethodGet, e.httpURL+"/api/events?token="+testToken, nil)
	if err != nil {
		t.Fatalf("http.NewRequest: %v", err)
	}
	hostResp, err := e.client.Do(hostReq)
	if err != nil {
		t.Fatalf("подключение к /api/events с токеном: %v", err)
	}
	defer hostResp.Body.Close()
	if hostResp.StatusCode != http.StatusOK {
		t.Fatalf("статус потока ведущего = %d", hostResp.StatusCode)
	}
	hostEvents := make(chan sseEvent, 32)
	go readEvents(hostResp.Body, hostEvents)

	if event = waitEvent(t, hostEvents); !strings.Contains(event.Data, `"phase":"board"`) {
		t.Fatalf("первое событие ведущего = %+v", event)
	}

	// Действие ведущего приходит обоим подписчикам; ответ попадает только в поток ведущего.
	e.action(map[string]any{"type": "open_question", "cell": 1})

	event = waitEvent(t, publicEvents)
	if !strings.Contains(event.Data, `"phase":"question"`) {
		t.Errorf("публичное событие после open_question = %s", event.Data)
	}
	if strings.Contains(event.Data, "Ответ 300") {
		t.Errorf("публичный поток SSE раскрывает ответ: %s", event.Data)
	}
	event = waitEvent(t, hostEvents)
	if !strings.Contains(event.Data, `"phase":"question"`) || !strings.Contains(event.Data, "Ответ 300") {
		t.Errorf("событие ведущего после open_question = %s", event.Data)
	}

	// Неверный токен в SSE отклоняется.
	res := e.requestJSON(http.MethodGet, "/api/events?token=wrong", nil, "")
	requireErrorCode(t, res, http.StatusUnauthorized, "unauthorized")
}

func TestConcurrentOpenQuestion(t *testing.T) {
	e := newTestEnv(t, nil)
	packID := e.createPack()
	e.action(map[string]any{"type": "start_game", "packId": packID, "players": []string{"Аня", "Боря"}})

	const workers = 12
	statuses := make(chan int, workers)
	errs := make(chan error, workers)
	body := []byte(`{"type":"open_question","cell":1}`)

	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, err := http.NewRequest(http.MethodPost, e.httpURL+"/api/game/actions", bytes.NewReader(body))
			if err != nil {
				errs <- err
				return
			}
			req.Header.Set("Authorization", "Bearer "+testToken)
			req.Header.Set("Content-Type", "application/json")
			resp, err := e.client.Do(req)
			if err != nil {
				errs <- err
				return
			}
			defer resp.Body.Close()
			_, _ = io.Copy(io.Discard, resp.Body)
			statuses <- resp.StatusCode
		}()
	}
	wg.Wait()
	close(statuses)
	close(errs)

	for err := range errs {
		t.Fatalf("параллельный запрос завершился ошибкой: %v", err)
	}
	counts := make(map[int]int)
	for status := range statuses {
		counts[status]++
	}
	if counts[http.StatusOK] != 1 || counts[http.StatusConflict] != workers-1 {
		t.Errorf("статусы параллельных запросов = %v, ожидались один 200 и %d конфликтов", counts, workers-1)
	}

	res := e.requestJSON(http.MethodGet, "/api/state", nil, "")
	requireStatus(t, res, http.StatusOK)
	if phase := res.json(t)["phase"]; phase != "question" {
		t.Errorf("фаза после параллельных запросов = %v, ожидалась question", phase)
	}
}
