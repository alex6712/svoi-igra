package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/fstest"
)

func (e *testEnv) joinPlayer(playerID string) string {
	e.t.Helper()
	res := e.requestJSON(http.MethodPost, "/api/players/join", map[string]any{"playerId": playerID}, "")
	requireStatus(e.t, res, http.StatusOK)
	body := res.json(e.t)
	if body["playerId"] != playerID {
		e.t.Fatalf("join вернул playerId = %v, ожидался %q", body["playerId"], playerID)
	}
	token, _ := body["token"].(string)
	if token == "" {
		e.t.Fatalf("join не вернул токен: %s", res.Body)
	}
	return token
}

func (e *testEnv) buzz(token string) apiResult {
	e.t.Helper()
	return e.requestJSON(http.MethodPost, "/api/play/buzz", map[string]any{}, token)
}

func TestPlayerJoinAndBuzz(t *testing.T) {
	e := newTestEnv(t, nil)
	packID := e.createPack()

	// До старта игры подключиться нельзя.
	res := e.requestJSON(http.MethodPost, "/api/players/join", map[string]any{"playerId": "p1"}, "")
	requireErrorCode(t, res, http.StatusConflict, "conflict")

	e.action(map[string]any{"type": "start_game", "packId": packID, "players": []string{"Аня", "Боря"}})

	// Проверка полей подключения.
	res = e.requestJSON(http.MethodPost, "/api/players/join", map[string]any{}, "")
	requireErrorCode(t, res, http.StatusBadRequest, "invalid_action")
	res = e.requestJSON(http.MethodPost, "/api/players/join", map[string]any{"playerId": "p99"}, "")
	requireErrorCode(t, res, http.StatusConflict, "conflict")

	annaToken := e.joinPlayer("p1")
	borisToken := e.joinPlayer("p2")
	if annaToken == borisToken {
		t.Fatal("разные игроки получили одинаковый токен")
	}

	// /api/players/me подтверждает токен и не принимает чужой/ведущий токен.
	res = e.requestJSON(http.MethodGet, "/api/players/me", nil, annaToken)
	requireStatus(t, res, http.StatusOK)
	if res.json(t)["playerId"] != "p1" {
		t.Errorf("players/me вернул %s", res.Body)
	}
	for _, badToken := range []string{"", "wrong-token", testToken} {
		res = e.requestJSON(http.MethodGet, "/api/players/me", nil, badToken)
		requireErrorCode(t, res, http.StatusUnauthorized, "unauthorized")
	}

	// Повторное подключение того же игрока инвалидирует прежний токен.
	newAnnaToken := e.joinPlayer("p1")
	res = e.requestJSON(http.MethodGet, "/api/players/me", nil, annaToken)
	requireErrorCode(t, res, http.StatusUnauthorized, "unauthorized")
	res = e.requestJSON(http.MethodGet, "/api/players/me", nil, newAnnaToken)
	requireStatus(t, res, http.StatusOK)
	annaToken = newAnnaToken

	// До открытия вопроса кнопка не работает.
	res = e.buzz(annaToken)
	requireErrorCode(t, res, http.StatusConflict, "conflict")

	e.action(map[string]any{"type": "open_question", "cell": 1})

	// Кнопка без токена и с токеном ведущего отклоняется.
	for _, badToken := range []string{"", "wrong-token", testToken} {
		res = e.buzz(badToken)
		requireErrorCode(t, res, http.StatusUnauthorized, "unauthorized")
	}

	// Первое нажатие Ани становится первым, повторное — конфликт.
	res = e.buzz(annaToken)
	requireStatus(t, res, http.StatusOK)
	question := res.json(t)["currentQuestion"].(map[string]any)
	buzzes := question["buzzes"].([]any)
	if len(buzzes) != 1 || buzzes[0] != "p1" {
		t.Fatalf("buzzes после нажатия Ани = %v", buzzes)
	}
	res = e.buzz(annaToken)
	requireErrorCode(t, res, http.StatusConflict, "conflict")

	// Второе нажатие добавляется следующим в очередь.
	res = e.buzz(borisToken)
	requireStatus(t, res, http.StatusOK)
	buzzes = res.json(t)["currentQuestion"].(map[string]any)["buzzes"].([]any)
	if len(buzzes) != 2 || buzzes[0] != "p1" || buzzes[1] != "p2" {
		t.Fatalf("buzzes после нажатия Бори = %v", buzzes)
	}

	// Публичное состояние (табло и телефоны) тоже показывает порядок нажатий.
	res = e.requestJSON(http.MethodGet, "/api/state", nil, "")
	requireStatus(t, res, http.StatusOK)
	publicBuz, _ := json.Marshal(res.json(t)["currentQuestion"])
	if !bytes.Contains(publicBuz, []byte(`"buzzes":["p1","p2"]`)) {
		t.Errorf("публичное состояние не содержит buzzes: %s", publicBuz)
	}

	// Ведущий сбрасывает нажатия; отмена возвращает их обратно.
	view := e.action(map[string]any{"type": "reset_buzzes"})
	if question, ok := view["currentQuestion"].(map[string]any); !ok || question["buzzes"] != nil {
		t.Errorf("после reset_buzzes currentQuestion = %v", view["currentQuestion"])
	}
	// Действие нажатия не перезаписало снимок отмены ведущего: отменяется reset_buzzes.
	view = e.action(map[string]any{"type": "undo"})
	buzzes = view["currentQuestion"].(map[string]any)["buzzes"].([]any)
	if len(buzzes) != 2 {
		t.Errorf("после undo buzzes = %v, ожидалось 2 нажатия", buzzes)
	}

	// После закрытия вопроса кнопка снова не работает.
	e.action(map[string]any{"type": "award_answer", "playerId": "p1"})
	res = e.buzz(borisToken)
	requireErrorCode(t, res, http.StatusConflict, "conflict")

	// Новая игра очищает подключения телефонов.
	e.action(map[string]any{"type": "next_question"})
	e.action(map[string]any{"type": "finish_game"})
	e.action(map[string]any{"type": "start_game", "packId": packID, "players": []string{"Аня", "Боря"}})
	res = e.requestJSON(http.MethodGet, "/api/players/me", nil, annaToken)
	requireErrorCode(t, res, http.StatusUnauthorized, "unauthorized")
	res = e.requestJSON(http.MethodPost, "/api/players/join", map[string]any{"playerId": "p1"}, "")
	// Новая игра уже начата, подключение снова доступно.
	requireStatus(t, res, http.StatusOK)
}

func TestConcurrentBuzzSamePlayer(t *testing.T) {
	e := newTestEnv(t, nil)
	packID := e.createPack()
	e.action(map[string]any{"type": "start_game", "packId": packID, "players": []string{"Аня", "Боря"}})
	token := e.joinPlayer("p1")
	e.action(map[string]any{"type": "open_question", "cell": 1})

	const workers = 10
	statuses := make(chan int, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, err := http.NewRequest(http.MethodPost, e.httpURL+"/api/play/buzz", bytes.NewReader([]byte(`{}`)))
			if err != nil {
				statuses <- 0
				return
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := e.client.Do(req)
			if err != nil {
				statuses <- 0
				return
			}
			defer resp.Body.Close()
			_, _ = io.Copy(io.Discard, resp.Body)
			statuses <- resp.StatusCode
		}()
	}
	wg.Wait()
	close(statuses)

	counts := make(map[int]int)
	for status := range statuses {
		counts[status]++
	}
	if counts[http.StatusOK] != 1 || counts[http.StatusConflict] != workers-1 {
		t.Errorf("статусы параллельных нажатий = %v, ожидались один 200 и %d конфликтов", counts, workers-1)
	}
}

func TestRestartPreservesPlayerTokens(t *testing.T) {
	e := newTestEnv(t, nil)
	packID := e.createPack()
	e.action(map[string]any{"type": "start_game", "packId": packID, "players": []string{"Аня", "Боря"}})
	token := e.joinPlayer("p2")
	e.action(map[string]any{"type": "open_question", "cell": 1})

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	restarted, err := New(Config{Store: e.store, Token: testToken, PacksDir: e.packsDir, Assets: fstest.MapFS{}, Logger: logger})
	if err != nil {
		t.Fatalf("server.New после перезапуска: %v", err)
	}
	httpServer := httptest.NewServer(restarted.Handler())
	t.Cleanup(httpServer.Close)
	e2 := &testEnv{t: t, store: e.store, packsDir: e.packsDir, httpURL: httpServer.URL, server: restarted, client: httpServer.Client()}

	res := e2.requestJSON(http.MethodGet, "/api/players/me", nil, token)
	requireStatus(t, res, http.StatusOK)
	if res.json(t)["playerId"] != "p2" {
		t.Errorf("после перезапуска players/me = %s", res.Body)
	}
	res = e2.buzz(token)
	requireStatus(t, res, http.StatusOK)
	buzzes := res.json(t)["currentQuestion"].(map[string]any)["buzzes"].([]any)
	if len(buzzes) != 1 || buzzes[0] != "p2" {
		t.Errorf("после перезапуска buzzes = %v", buzzes)
	}
}
