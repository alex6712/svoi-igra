package game

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// testPack: cell 0 — Тема А / 100 / cat_in_bag, cell 1 — Тема А / 300 / normal,
// cell 2 — Тема Б / 200 / normal.
func newTestGame(t *testing.T) *Game {
	t.Helper()
	pack := mustParsePack(t, testPackJSON)
	g, err := New(*pack, []string{"Аня", "Боря", "Витя"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return g
}

func mustApply(t *testing.T, g *Game, action Action) {
	t.Helper()
	if err := g.Apply(action); err != nil {
		t.Fatalf("Apply(%s) вернул ошибку: %v", action.Type, err)
	}
}

func mustConflict(t *testing.T, err error) {
	t.Helper()
	var conflict *ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("ожидалась ошибка конфликта (ConflictError), получено: %v", err)
	}
}

func mustInvalidAction(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("ожидалась ErrInvalidAction, получено: %v", err)
	}
}

func cellPtr(v int) *int   { return &v }
func boolPtr(v bool) *bool { return &v }
func marshalView(t *testing.T, g *Game, host bool) string {
	t.Helper()
	data, err := json.Marshal(BuildView(g, host))
	if err != nil {
		t.Fatalf("json.Marshal(view): %v", err)
	}
	return string(data)
}

func TestNew(t *testing.T) {
	g := newTestGame(t)

	if g.Phase != PhaseBoard {
		t.Errorf("фаза = %q, ожидалась board", g.Phase)
	}
	if len(g.Closed) != 3 {
		t.Errorf("len(Closed) = %d, ожидалось 3", len(g.Closed))
	}
	wantPlayers := []Player{
		{ID: "p1", Name: "Аня"},
		{ID: "p2", Name: "Боря"},
		{ID: "p3", Name: "Витя"},
	}
	if len(g.Players) != len(wantPlayers) {
		t.Fatalf("игроков %d, ожидалось %d", len(g.Players), len(wantPlayers))
	}
	for i, want := range wantPlayers {
		if g.Players[i] != want {
			t.Errorf("игрок %d = %+v, ожидался %+v", i, g.Players[i], want)
		}
	}
}

func TestNewValidatesPlayers(t *testing.T) {
	pack := mustParsePack(t, testPackJSON)

	tooMany := make([]string, MaxPlayers+1)
	for i := range tooMany {
		tooMany[i] = "Игрок " + strings.Repeat("А", i+1)
	}

	tests := []struct {
		name  string
		names []string
	}{
		{name: "один игрок", names: []string{"Аня"}},
		{name: "слишком много игроков", names: tooMany},
		{name: "пустое имя", names: []string{"Аня", "  "}},
		{name: "имена повторяются", names: []string{"Аня", " аня "}},
		{name: "слишком длинное имя", names: []string{"Аня", strings.Repeat("Б", 61)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(*pack, tt.names)
			if err == nil {
				t.Fatal("New принял некорректных игроков")
			}
			mustInvalidAction(t, err)
		})
	}
}

func TestNormalQuestionFlow(t *testing.T) {
	g := newTestGame(t)

	mustApply(t, g, Action{Type: ActionOpenQuestion, Cell: cellPtr(1)})
	if g.Phase != PhaseQuestion {
		t.Fatalf("фаза = %q, ожидалась question", g.Phase)
	}
	if g.Current == nil || g.Current.Cell != 1 || g.Current.Stake != 300 {
		t.Fatalf("Current = %+v, ожидался вопрос cell=1 со ставкой 300", g.Current)
	}

	publicJSON := marshalView(t, g, false)
	if strings.Contains(publicJSON, "Ответ 300") {
		t.Errorf("публичное представление раскрывает ответ: %s", publicJSON)
	}
	if !strings.Contains(publicJSON, "Вопрос 300") {
		t.Errorf("публичное представление не содержит текст вопроса: %s", publicJSON)
	}
	hostJSON := marshalView(t, g, true)
	if !strings.Contains(hostJSON, "Ответ 300") {
		t.Errorf("представление ведущего не содержит ответ: %s", hostJSON)
	}

	mustApply(t, g, Action{Type: ActionAwardAnswer, PlayerID: "p2"})
	if g.Phase != PhaseResult {
		t.Fatalf("фаза = %q, ожидалась result", g.Phase)
	}
	if g.Players[1].Score != 300 {
		t.Errorf("счёт Бори = %d, ожидалось 300", g.Players[1].Score)
	}
	if g.Closed[1] != true || g.Closed[0] || g.Closed[2] {
		t.Errorf("Closed = %v, ожидалось [false true false]", g.Closed)
	}
	if g.Current != nil {
		t.Errorf("Current = %+v, ожидался nil", g.Current)
	}
	want := Result{
		Cell: 1, Theme: "Тема А", Text: "Вопрос 300", Answer: "Ответ 300",
		PlayerID: "p2", Stake: 300, Delta: 300,
	}
	if g.Result == nil || *g.Result != want {
		t.Errorf("Result = %+v, ожидался %+v", g.Result, want)
	}

	publicJSON = marshalView(t, g, false)
	if !strings.Contains(publicJSON, "Ответ 300") {
		t.Errorf("после вскрытия ответ должен быть виден на табло: %s", publicJSON)
	}

	mustApply(t, g, Action{Type: ActionNextQuestion})
	if g.Phase != PhaseBoard || g.Result != nil {
		t.Errorf("после next_question фаза = %q, Result = %+v; ожидались board и nil", g.Phase, g.Result)
	}

	mustConflict(t, g.Apply(Action{Type: ActionOpenQuestion, Cell: cellPtr(1)}))
	mustInvalidAction(t, g.Apply(Action{Type: ActionOpenQuestion, Cell: cellPtr(99)}))
}

func TestNoAnswer(t *testing.T) {
	g := newTestGame(t)

	mustApply(t, g, Action{Type: ActionOpenQuestion, Cell: cellPtr(2)})
	mustApply(t, g, Action{Type: ActionNoAnswer})

	if g.Phase != PhaseResult || g.Result == nil {
		t.Fatalf("фаза = %q, Result = %+v; ожидался результат", g.Phase, g.Result)
	}
	if g.Result.PlayerID != "" || g.Result.Delta != 0 || g.Result.Stake != 200 {
		t.Errorf("Result = %+v, ожидались пустой PlayerID, Delta 0 и Stake 200", *g.Result)
	}
	for _, p := range g.Players {
		if p.Score != 0 {
			t.Errorf("счёт игрока %q изменился: %d", p.Name, p.Score)
		}
	}
}

func TestCatInBag(t *testing.T) {
	g := newTestGame(t)

	mustApply(t, g, Action{Type: ActionOpenQuestion, Cell: cellPtr(0)})
	if g.Phase != PhaseCatInBag || g.Current == nil || g.Current.Stake != 0 {
		t.Fatalf("фаза = %q, Current = %+v; ожидался кот в мешке без ставки", g.Phase, g.Current)
	}

	// До назначения отвечающего текст вопроса скрыт даже от ведущего.
	publicJSON := marshalView(t, g, false)
	if strings.Contains(publicJSON, "Вопрос 100") || strings.Contains(publicJSON, "Ответ 100") {
		t.Errorf("в фазе cat_in_bag текст вопроса не должен попадать на табло: %s", publicJSON)
	}
	hostView := BuildView(g, true)
	if hostView.Current == nil {
		t.Fatal("Current = nil в представлении ведущего")
	}
	if hostView.Current.Text != "" {
		t.Errorf("текст вопроса в фазе cat_in_bag = %q, ожидалась пустая строка", hostView.Current.Text)
	}
	if hostView.Current.MinStake != 100 || hostView.Current.MaxStake != 300 {
		t.Errorf("границы ставки = %d..%d, ожидались 100..300", hostView.Current.MinStake, hostView.Current.MaxStake)
	}

	mustConflict(t, g.Apply(Action{Type: ActionJudgeCat, Correct: boolPtr(true)}))
	mustConflict(t, g.Apply(Action{Type: ActionAssignCat, PlayerID: "p9", Stake: cellPtr(200)}))
	mustConflict(t, g.Apply(Action{Type: ActionAssignCat, PlayerID: "p2", Stake: cellPtr(50)}))
	mustConflict(t, g.Apply(Action{Type: ActionAssignCat, PlayerID: "p2", Stake: cellPtr(301)}))

	mustApply(t, g, Action{Type: ActionAssignCat, PlayerID: "p2", Stake: cellPtr(200)})
	if g.Phase != PhaseQuestion || g.Current.Responder != "p2" || g.Current.Stake != 200 {
		t.Fatalf("после assign_cat фаза = %q, Current = %+v", g.Phase, g.Current)
	}
	if !strings.Contains(marshalView(t, g, false), "Вопрос 100") {
		t.Error("после назначения отвечающего текст вопроса должен появиться на табло")
	}

	// Для «Кота в мешке» доступен только judge_cat.
	mustConflict(t, g.Apply(Action{Type: ActionAwardAnswer, PlayerID: "p2"}))
	mustConflict(t, g.Apply(Action{Type: ActionNoAnswer}))

	mustApply(t, g, Action{Type: ActionJudgeCat, Correct: boolPtr(false)})
	if g.Players[1].Score != -200 {
		t.Errorf("счёт Бори = %d, ожидалось -200", g.Players[1].Score)
	}
	want := Result{
		Cell: 0, Theme: "Тема А", Text: "Вопрос 100", Answer: "Ответ 100",
		PlayerID: "p2", Stake: 200, Delta: -200, CatInBag: true,
	}
	if g.Result == nil || *g.Result != want {
		t.Errorf("Result = %+v, ожидался %+v", g.Result, want)
	}
	if !g.Closed[0] || g.Phase != PhaseResult {
		t.Errorf("Closed[0] = %v, фаза = %q", g.Closed[0], g.Phase)
	}
}

func TestCatInBagCorrectAnswer(t *testing.T) {
	g := newTestGame(t)

	mustApply(t, g, Action{Type: ActionOpenQuestion, Cell: cellPtr(0)})
	mustApply(t, g, Action{Type: ActionAssignCat, PlayerID: "p3", Stake: cellPtr(100)})
	mustApply(t, g, Action{Type: ActionJudgeCat, Correct: boolPtr(true)})

	if g.Players[2].Score != 100 {
		t.Errorf("счёт Вити = %d, ожидалось 100", g.Players[2].Score)
	}
	if g.Result == nil || g.Result.Delta != 100 || g.Result.Stake != 100 {
		t.Errorf("Result = %+v, ожидался выигрыш 100", g.Result)
	}
}

func TestFinalRound(t *testing.T) {
	g := newTestGame(t)
	mustApply(t, g, Action{Type: ActionAdjustScore, PlayerID: "p1", Delta: cellPtr(500)})
	mustApply(t, g, Action{Type: ActionAdjustScore, PlayerID: "p2", Delta: cellPtr(300)})
	mustApply(t, g, Action{Type: ActionAdjustScore, PlayerID: "p3", Delta: cellPtr(-100)})

	// До финала публичное представление не раскрывает финальный вопрос.
	boardJSON := marshalView(t, g, false)
	if strings.Contains(boardJSON, "Финальный вопрос") || strings.Contains(boardJSON, "Финальный ответ") {
		t.Errorf("табло в фазе board раскрывает финал: %s", boardJSON)
	}

	mustApply(t, g, Action{Type: ActionStartFinal})
	if g.Phase != PhaseFinalWager || g.Final == nil {
		t.Fatalf("фаза = %q, Final = %+v; ожидался final_wager", g.Phase, g.Final)
	}
	mustConflict(t, g.Apply(Action{Type: ActionStartFinal}))
	mustConflict(t, g.Apply(Action{Type: ActionRevealFinalQuestion}))

	// В фазе ставок табло видит только тему, а ведущий — вопрос, ответ и ставки.
	publicView := BuildView(g, false)
	if publicView.Final == nil {
		t.Fatal("Final = nil в публичном представлении")
	}
	if publicView.Final.Theme != "Финал" || publicView.Final.Question != "" ||
		publicView.Final.Answer != "" || publicView.Final.Wagers != nil || publicView.Final.Results != nil {
		t.Errorf("публичный Final в фазе ставок = %+v", *publicView.Final)
	}
	hostView := BuildView(g, true)
	if hostView.Final == nil || hostView.Final.Question != "Финальный вопрос" || hostView.Final.Answer != "Финальный ответ" {
		t.Errorf("Final ведущего в фазе ставок = %+v", hostView.Final)
	}

	// Проверяем ставки: больше счёта нельзя, отрицательным игрокам — только 0.
	mustConflict(t, g.Apply(Action{Type: ActionSetFinalWagers, Wagers: map[string]int{"p1": 600}}))
	mustConflict(t, g.Apply(Action{Type: ActionSetFinalWagers, Wagers: map[string]int{"p1": -1}}))
	mustConflict(t, g.Apply(Action{Type: ActionSetFinalWagers, Wagers: map[string]int{"p1": 400, "p2": 400}}))
	if _, ok := g.Final.Wagers["p1"]; ok {
		t.Error("неудачный set_final_wagers не должен сохранять часть ставок")
	}
	mustConflict(t, g.Apply(Action{Type: ActionSetFinalWagers, Wagers: map[string]int{"p3": 1}}))
	mustConflict(t, g.Apply(Action{Type: ActionSetFinalWagers, Wagers: map[string]int{"p9": 0}}))

	// Ставки можно передавать частями.
	mustApply(t, g, Action{Type: ActionSetFinalWagers, Wagers: map[string]int{"p1": 200}})
	mustConflict(t, g.Apply(Action{Type: ActionRevealFinalQuestion})) // у p2 и p3 ещё нет ставок
	mustApply(t, g, Action{Type: ActionSetFinalWagers, Wagers: map[string]int{"p2": 300, "p3": 0}})
	mustApply(t, g, Action{Type: ActionRevealFinalQuestion})

	if g.Phase != PhaseFinalQuestion {
		t.Fatalf("фаза = %q, ожидалась final_question", g.Phase)
	}
	publicFinal := BuildView(g, false).Final
	if publicFinal.Question != "Финальный вопрос" {
		t.Errorf("на табло должен быть виден финальный вопрос, получено %q", publicFinal.Question)
	}
	if publicFinal.Answer != "" {
		t.Errorf("ответ не должен быть виден до показа: %q", publicFinal.Answer)
	}
	if publicFinal.Wagers["p1"] != 200 {
		t.Errorf("ставки должны быть видны в фазе final_question: %+v", publicFinal.Wagers)
	}

	// До вскрытия ответа ведущий может оценивать ответы: он видит ответ в пульте.
	mustInvalidAction(t, g.Apply(Action{Type: ActionJudgeFinal, PlayerID: "p1", Verdict: "maybe"}))
	mustApply(t, g, Action{Type: ActionJudgeFinal, PlayerID: "p1", Verdict: string(VerdictCorrect)})
	if g.Players[0].Score != 700 {
		t.Errorf("счёт Ани = %d, ожидалось 700", g.Players[0].Score)
	}
	if got := g.Final.Results["p1"]; got.Verdict != VerdictCorrect || got.Delta != 200 {
		t.Errorf("результат Ани = %+v, ожидались correct и +200", got)
	}
	mustConflict(t, g.Apply(Action{Type: ActionJudgeFinal, PlayerID: "p1", Verdict: string(VerdictCorrect)}))
	mustConflict(t, g.Apply(Action{Type: ActionFinishGame}))

	mustApply(t, g, Action{Type: ActionRevealFinalAnswer})
	if got := BuildView(g, false).Final.Answer; got != "Финальный ответ" {
		t.Errorf("после reveal_final_answer ответ на табло = %q", got)
	}

	mustApply(t, g, Action{Type: ActionJudgeFinal, PlayerID: "p2", Verdict: string(VerdictWrong)})
	mustApply(t, g, Action{Type: ActionJudgeFinal, PlayerID: "p3", Verdict: string(VerdictSkipped)})
	if g.Players[1].Score != 0 {
		t.Errorf("счёт Бори = %d, ожидалось 0 (300 - 300)", g.Players[1].Score)
	}
	if g.Players[2].Score != -100 {
		t.Errorf("счёт Вити = %d, ожидалось -100", g.Players[2].Score)
	}

	mustApply(t, g, Action{Type: ActionFinishGame})
	if g.Phase != PhaseFinished {
		t.Fatalf("фаза = %q, ожидалась finished", g.Phase)
	}
	if !g.Final.AnswerRevealed {
		t.Error("после завершения игры ответ финала должен быть раскрыт")
	}
	finishedPublic := BuildView(g, false)
	if finishedPublic.Final == nil || finishedPublic.Final.Answer != "Финальный ответ" {
		t.Errorf("табло после финала не показывает ответ: %+v", finishedPublic.Final)
	}
	mustConflict(t, g.Apply(Action{Type: ActionAdjustScore, PlayerID: "p1", Delta: cellPtr(1)}))
}

func TestFinalRequiresWagerFromEveryone(t *testing.T) {
	g := newTestGame(t)
	mustApply(t, g, Action{Type: ActionStartFinal})
	mustApply(t, g, Action{Type: ActionSetFinalWagers, Wagers: map[string]int{"p1": 0, "p2": 0}})
	mustConflict(t, g.Apply(Action{Type: ActionRevealFinalQuestion}))
}

func TestFinishWithoutFinal(t *testing.T) {
	pack := mustParsePack(t, `{"title": "Без финала", "themes": [{"name": "Тема", "questions": [{"value": 100, "text": "В", "answer": "О"}]}]}`)
	g, err := New(*pack, []string{"Аня", "Боря"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	mustConflict(t, g.Apply(Action{Type: ActionStartFinal}))

	mustApply(t, g, Action{Type: ActionOpenQuestion, Cell: cellPtr(0)})
	mustApply(t, g, Action{Type: ActionNoAnswer})
	mustApply(t, g, Action{Type: ActionNextQuestion})
	if BuildView(g, false).FinalAvailable {
		t.Error("FinalAvailable должен быть false для пакета без финала")
	}

	mustApply(t, g, Action{Type: ActionFinishGame})
	if g.Phase != PhaseFinished {
		t.Fatalf("фаза = %q, ожидалась finished", g.Phase)
	}
	mustConflict(t, g.Apply(Action{Type: ActionOpenQuestion, Cell: cellPtr(0)}))
	mustConflict(t, g.Apply(Action{Type: ActionNextQuestion}))
}

func TestAdjustScore(t *testing.T) {
	g := newTestGame(t)

	mustInvalidAction(t, g.Apply(Action{Type: ActionAdjustScore, PlayerID: "p1", Delta: cellPtr(0)}))
	mustConflict(t, g.Apply(Action{Type: ActionAdjustScore, PlayerID: "p9", Delta: cellPtr(10)}))
	mustApply(t, g, Action{Type: ActionAdjustScore, PlayerID: "p1", Delta: cellPtr(-50)})
	if g.Players[0].Score != -50 {
		t.Errorf("счёт Ани = %d, ожидалось -50", g.Players[0].Score)
	}
}

func TestWrongPhaseActions(t *testing.T) {
	g := newTestGame(t)

	actions := []Action{
		{Type: ActionAwardAnswer, PlayerID: "p1"},
		{Type: ActionNoAnswer},
		{Type: ActionJudgeCat, Correct: boolPtr(true)},
		{Type: ActionNextQuestion},
		{Type: ActionRevealFinalQuestion},
		{Type: ActionRevealFinalAnswer},
		{Type: ActionJudgeFinal, PlayerID: "p1", Verdict: string(VerdictCorrect)},
		{Type: ActionAssignCat, PlayerID: "p1", Stake: cellPtr(100)},
		{Type: ActionSetFinalWagers, Wagers: map[string]int{"p1": 0}},
	}
	for _, action := range actions {
		mustConflict(t, g.Apply(action))
	}
	if g.Phase != PhaseBoard {
		t.Errorf("фаза изменилась на %q после отклонённых действий", g.Phase)
	}
}

func TestApplyValidatesActionFields(t *testing.T) {
	actions := []Action{
		{Type: ""},
		{Type: "unknown"},
		{Type: ActionOpenQuestion},
		{Type: ActionAssignCat, Stake: cellPtr(100)},
		{Type: ActionAssignCat, PlayerID: "p1"},
		{Type: ActionAwardAnswer},
		{Type: ActionJudgeCat},
		{Type: ActionJudgeFinal, Verdict: string(VerdictCorrect)},
		{Type: ActionJudgeFinal, PlayerID: "p1"},
		{Type: ActionSetFinalWagers},
		{Type: ActionAdjustScore, Delta: cellPtr(10)},
		{Type: ActionAdjustScore, PlayerID: "p1"},
	}
	for _, action := range actions {
		t.Run(action.Type, func(t *testing.T) {
			g := newTestGame(t)
			mustInvalidAction(t, g.Apply(action))
		})
	}
}

func TestCloneIsIndependent(t *testing.T) {
	g := newTestGame(t)
	g.OpenQuestion(1)

	clone := g.Clone()
	if err := clone.AwardAnswer("p1"); err != nil {
		t.Fatalf("AwardAnswer в копии: %v", err)
	}
	if g.Phase != PhaseQuestion || g.Players[0].Score != 0 || g.Closed[1] {
		t.Errorf("изменения копии затронули оригинал: фаза %q, счёт %d, Closed %v",
			g.Phase, g.Players[0].Score, g.Closed)
	}

	g2 := newTestGame(t)
	g2.Final = &FinalRound{
		Wagers:  map[string]int{"p1": 10},
		Results: map[string]FinalResult{},
	}
	clone2 := g2.Clone()
	clone2.Final.Wagers["p1"] = 999
	clone2.Final.Results["p1"] = FinalResult{Verdict: VerdictCorrect, Delta: 10}
	if g2.Final.Wagers["p1"] != 10 {
		t.Errorf("Wagers оригинала изменились: %d", g2.Final.Wagers["p1"])
	}
	if _, ok := g2.Final.Results["p1"]; ok {
		t.Error("Results оригинала изменились вместе с копией")
	}
}

func TestBuildViewIdle(t *testing.T) {
	data, err := json.Marshal(BuildView(nil, false))
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if got := string(data); got != `{"phase":"idle"}` {
		t.Errorf("представление без игры = %s, ожидалось {\"phase\":\"idle\"}", got)
	}
}

func TestBoardViewHidesQuestionDetails(t *testing.T) {
	g := newTestGame(t)

	for _, host := range []bool{false, true} {
		viewJSON := marshalView(t, g, host)
		for _, secret := range []string{"Вопрос 100", "Ответ 100", "Вопрос 300", "Ответ 300", "cat_in_bag", "Финальный вопрос", "Финальный ответ"} {
			if strings.Contains(viewJSON, secret) {
				t.Errorf("представление на табло (host=%v) содержит скрытые данные %q: %s", host, secret, viewJSON)
			}
		}
		if !strings.Contains(viewJSON, "Тема А") || !strings.Contains(viewJSON, "Тестовый пакет") {
			t.Errorf("представление на табло не содержит тему или название пакета: %s", viewJSON)
		}
	}
}
