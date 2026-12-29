package game

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Phase — фаза игры, то есть что сейчас происходит на табло и в пульте ведущего.
type Phase string

const (
	// PhaseIdle — активной игры нет, ведущий выбирает пакет и игроков.
	PhaseIdle Phase = "idle"
	// PhaseBoard — на экране табло, ведущий выбирает вопрос.
	PhaseBoard Phase = "board"
	// PhaseQuestion — вопрос открыт и ждёт ответа игроков.
	PhaseQuestion Phase = "question"
	// PhaseCatInBag — открыт «Кот в мешке», ведущий назначает отвечающего и ставку.
	PhaseCatInBag Phase = "cat_in_bag"
	// PhaseResult — показан итог разыгранного вопроса, ведущий возвращается к табло.
	PhaseResult Phase = "result"
	// PhaseFinalWager — объявлена тема финала, игроки делают ставки.
	PhaseFinalWager Phase = "final_wager"
	// PhaseFinalQuestion — финальный вопрос открыт, ведущий оценивает ответы.
	PhaseFinalQuestion Phase = "final_question"
	// PhaseFinished — игра окончена, показаны итоги.
	PhaseFinished Phase = "finished"
)

// Player — участник игры.
type Player struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Score int    `json:"score"`
}

// CurrentQuestion — вопрос, который открыт прямо сейчас.
type CurrentQuestion struct {
	Cell int `json:"cell"`
	// Stake — разыгрываемая сумма. У обычного вопроса равна номиналу,
	// у «Кота в мешке» появляется после AssignCat.
	Stake     int    `json:"stake"`
	Responder string `json:"responder,omitempty"`
	// Buzzes — идентификаторы игроков в порядке нажатия кнопки на телефонах.
	// Первый элемент — тот, кто нажал первым. Сбрасывается вместе с вопросом.
	Buzzes []string `json:"buzzes,omitempty"`
}

// Result — итог только что разыгранного вопроса. Показывается на табло,
// пока ведущий не вернётся к сетке вопросов действием next_question.
type Result struct {
	Cell     int    `json:"cell"`
	Theme    string `json:"theme"`
	Text     string `json:"text"`
	Answer   string `json:"answer"`
	PlayerID string `json:"playerId,omitempty"`
	Stake    int    `json:"stake"`
	Delta    int    `json:"delta"`
	CatInBag bool   `json:"catInBag,omitempty"`
}

// FinalVerdict — оценка ответа игрока в финале.
type FinalVerdict string

const (
	VerdictCorrect FinalVerdict = "correct"
	VerdictWrong   FinalVerdict = "wrong"
	VerdictSkipped FinalVerdict = "skipped"
)

// FinalResult — оценка ответа игрока и изменение его счёта в финале.
type FinalResult struct {
	Verdict FinalVerdict `json:"verdict"`
	Delta   int          `json:"delta"`
}

// FinalRound — состояние финального раунда.
type FinalRound struct {
	Wagers         map[string]int         `json:"wagers"`
	Results        map[string]FinalResult `json:"results"`
	AnswerRevealed bool                   `json:"answerRevealed"`
}

// Game — состояние партии: пакет, игроки, фаза и всё, что нужно для продолжения
// после перезапуска сервера.
type Game struct {
	Pack    Pack             `json:"pack"`
	Players []Player         `json:"players"`
	Phase   Phase            `json:"phase"`
	Closed  []bool           `json:"closed"`
	Current *CurrentQuestion `json:"current,omitempty"`
	Result  *Result          `json:"result,omitempty"`
	Final   *FinalRound      `json:"final,omitempty"`
}

// New начинает новую игру по пакету pack. Игроки получают идентификаторы
// p1, p2, ... и нулевые счета. Игра сразу переходит в фазу табло.
func New(pack Pack, playerNames []string) (*Game, error) {
	if err := pack.Normalize(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPack, err)
	}
	names, err := normalizePlayerNames(playerNames)
	if err != nil {
		return nil, err
	}

	g := &Game{
		Pack:   pack,
		Phase:  PhaseBoard,
		Closed: make([]bool, pack.QuestionCount()),
	}
	for i, name := range names {
		g.Players = append(g.Players, Player{
			ID:   fmt.Sprintf("p%d", i+1),
			Name: name,
		})
	}
	return g, nil
}

// normalizePlayerNames проверяет имена игроков: количество в пределах
// MinPlayers..MaxPlayers, имена не пустые, не длиннее maxNameLen и не повторяются.
func normalizePlayerNames(raw []string) ([]string, error) {
	if len(raw) < MinPlayers || len(raw) > MaxPlayers {
		return nil, invalidf("нужно от %d до %d игроков, получено %d", MinPlayers, MaxPlayers, len(raw))
	}
	names := make([]string, len(raw))
	seen := make(map[string]bool, len(raw))
	for i, value := range raw {
		name := strings.TrimSpace(value)
		if name == "" {
			return nil, invalidf("игрок %d: пустое имя", i+1)
		}
		if utf8.RuneCountInString(name) > maxNameLen {
			return nil, invalidf("игрок %d: имя длиннее %d символов", i+1, maxNameLen)
		}
		key := strings.ToLower(name)
		if seen[key] {
			return nil, invalidf("имя игрока %q повторяется", name)
		}
		seen[key] = true
		names[i] = name
	}
	return names, nil
}

// Clone возвращает независимую копию игры: изменения копии не затрагивают оригинал.
// Сервер применяет действие к копии и сохраняет её только после успешной записи в базу.
func (g *Game) Clone() *Game {
	data, err := json.Marshal(g)
	if err != nil {
		// В Game нет полей, которые невозможно сериализовать в JSON.
		panic(fmt.Sprintf("game: marshal game: %v", err))
	}
	var clone Game
	if err := json.Unmarshal(data, &clone); err != nil {
		panic(fmt.Sprintf("game: unmarshal game: %v", err))
	}
	return &clone
}

// OpenQuestion открывает вопрос с номером cell на табло. Обычный вопрос
// сразу переходит в фазу question, «Кот в мешке» — в фазу cat_in_bag.
func (g *Game) OpenQuestion(cell int) error {
	if g.Phase != PhaseBoard {
		return conflictf("открыть вопрос можно только с табло, текущая фаза — %q", g.Phase)
	}
	if cell < 0 || cell >= len(g.Closed) {
		return invalidf("вопроса с номером %d не существует", cell)
	}
	if g.Closed[cell] {
		return conflictf("вопрос уже сыгран")
	}

	themeIndex, questionIndex, _ := g.Pack.cellAt(cell)
	question := &g.Pack.Themes[themeIndex].Questions[questionIndex]

	current := &CurrentQuestion{Cell: cell}
	if question.Type == QuestionCatInBag {
		g.Phase = PhaseCatInBag
	} else {
		current.Stake = question.Value
		g.Phase = PhaseQuestion
	}
	g.Current = current
	g.Result = nil
	return nil
}

// AssignCat назначает игрока, которому достался «Кот в мешке», и размер ставки.
// Ставка должна лежать в диапазоне номиналов на табло.
func (g *Game) AssignCat(playerID string, stake int) error {
	if g.Phase != PhaseCatInBag || g.Current == nil {
		return conflictf("сейчас нельзя назначить «Кота в мешке»: текущая фаза — %q", g.Phase)
	}
	_, question, ok := g.currentCell()
	if !ok || question.Type != QuestionCatInBag {
		return conflictf("открытый вопрос не является «Котом в мешке»")
	}
	if g.player(playerID) == nil {
		return conflictf("игрок %q не найден", playerID)
	}
	lowest, highest := g.Pack.MinValue(), g.Pack.MaxValue()
	if stake < lowest || stake > highest {
		return conflictf("ставка %d вне допустимого диапазона от %d до %d", stake, lowest, highest)
	}

	g.Current.Responder = playerID
	g.Current.Stake = stake
	g.Phase = PhaseQuestion
	return nil
}

// Buzz записывает нажатие кнопки игроком на обычном открытом вопросе.
// Порядок вызовов определяет порядок нажатий: первый вызов — победитель.
// Повторное нажатие того же игрока отклоняется.
func (g *Game) Buzz(playerID string) error {
	if g.Phase != PhaseQuestion || g.Current == nil {
		return conflictf("кнопка работает только на открытом вопросе, текущая фаза — %q", g.Phase)
	}
	_, question, ok := g.currentCell()
	if !ok {
		return conflictf("открытый вопрос не найден в пакете")
	}
	if question.Type == QuestionCatInBag || g.Current.Responder != "" {
		return conflictf("на вопрос «Кот в мешке» отвечает назначенный игрок, кнопка не используется")
	}
	if g.player(playerID) == nil {
		return conflictf("игрок %q не найден", playerID)
	}
	for _, existing := range g.Current.Buzzes {
		if existing == playerID {
			return conflictf("игрок %q уже нажимал кнопку на этом вопросе", playerID)
		}
	}
	g.Current.Buzzes = append(g.Current.Buzzes, playerID)
	return nil
}

// ResetBuzzes очищает список нажатий текущего вопроса, чтобы игроки могли
// нажать кнопку заново (например, если первый ответил неверно).
func (g *Game) ResetBuzzes() error {
	if g.Phase != PhaseQuestion || g.Current == nil {
		return conflictf("сбросить нажатия можно только на открытом вопросе, текущая фаза — %q", g.Phase)
	}
	if len(g.Current.Buzzes) == 0 {
		return conflictf("на этом вопросе ещё никто не нажимал кнопку")
	}
	g.Current.Buzzes = nil
	return nil
}

// AwardAnswer закрывает обычный вопрос и начисляет его номинал игроку playerID.
func (g *Game) AwardAnswer(playerID string) error {
	if g.Phase != PhaseQuestion || g.Current == nil {
		return conflictf("сейчас нет открытого обычного вопроса")
	}
	_, question, ok := g.currentCell()
	if !ok {
		return conflictf("открытый вопрос не найден в пакете")
	}
	if question.Type == QuestionCatInBag || g.Current.Responder != "" {
		return conflictf("на вопрос «Кот в мешке» отвечает назначенный игрок: используйте judge_cat")
	}
	player := g.player(playerID)
	if player == nil {
		return conflictf("игрок %q не найден", playerID)
	}
	return g.finishQuestion(player, g.Current.Stake, false)
}

// NoAnswer закрывает обычный вопрос без начисления очков: никто не ответил.
func (g *Game) NoAnswer() error {
	if g.Phase != PhaseQuestion || g.Current == nil {
		return conflictf("сейчас нет открытого обычного вопроса")
	}
	_, question, ok := g.currentCell()
	if !ok {
		return conflictf("открытый вопрос не найден в пакете")
	}
	if question.Type == QuestionCatInBag || g.Current.Responder != "" {
		return conflictf("на вопрос «Кот в мешке» отвечает назначенный игрок: используйте judge_cat")
	}
	return g.finishQuestion(nil, 0, false)
}

// JudgeCat оценивает ответ на «Кота в мешке»: верный ответ приносит ставку,
// неверный — снимает её. Очки могут уйти в минус.
func (g *Game) JudgeCat(correct bool) error {
	if g.Phase != PhaseQuestion || g.Current == nil {
		return conflictf("сейчас нет открытого вопроса")
	}
	_, question, ok := g.currentCell()
	if !ok {
		return conflictf("открытый вопрос не найден в пакете")
	}
	if question.Type != QuestionCatInBag || g.Current.Responder == "" {
		return conflictf("открытый вопрос не является «Котом в мешке»")
	}
	player := g.player(g.Current.Responder)
	if player == nil {
		return conflictf("игрок %q не найден", g.Current.Responder)
	}

	delta := -g.Current.Stake
	if correct {
		delta = g.Current.Stake
	}
	return g.finishQuestion(player, delta, true)
}

// finishQuestion — общее завершение обычного вопроса и «Кота в мешке»:
// меняет счёт игрока (если он есть), закрывает клетку и показывает результат.
func (g *Game) finishQuestion(player *Player, delta int, catInBag bool) error {
	_, question, ok := g.currentCell()
	if !ok {
		return conflictf("открытый вопрос не найден в пакете")
	}
	cell := g.Current.Cell
	if player != nil {
		player.Score += delta
	}

	result := &Result{
		Cell:     cell,
		Theme:    g.themeName(cell),
		Text:     question.Text,
		Answer:   question.Answer,
		Stake:    g.Current.Stake,
		Delta:    delta,
		CatInBag: catInBag,
	}
	if player != nil {
		result.PlayerID = player.ID
	}

	g.Closed[cell] = true
	g.Result = result
	g.Current = nil
	g.Phase = PhaseResult
	return nil
}

// NextQuestion убирает результат с табло и возвращает игру в фазу board.
func (g *Game) NextQuestion() error {
	if g.Phase != PhaseResult {
		return conflictf("вернуться к табло можно только после показа результата, текущая фаза — %q", g.Phase)
	}
	g.Result = nil
	g.Phase = PhaseBoard
	return nil
}

// StartFinal начинает финальный раунд с табло. Несыгранные вопросы при этом
// просто остаются открытыми: ведущий сам решает, когда переходить к финалу.
func (g *Game) StartFinal() error {
	if g.Phase != PhaseBoard {
		return conflictf("начать финал можно только с табло, текущая фаза — %q", g.Phase)
	}
	if g.Pack.Final == nil {
		return conflictf("в этом пакете нет финального вопроса")
	}
	if g.Final != nil {
		return conflictf("финал уже сыгран")
	}
	g.Result = nil
	g.Final = &FinalRound{
		Wagers:  make(map[string]int),
		Results: make(map[string]FinalResult),
	}
	g.Phase = PhaseFinalWager
	return nil
}

// SetFinalWagers задаёт ставки игроков в финале. Ставки можно передавать
// частично и несколькими вызовами: новые значения дополняют сохранённые.
// Ставка каждого игрока — от 0 до его текущего счёта; при неположительном
// счёте игрок ставит 0 и фактически не участвует в финале.
func (g *Game) SetFinalWagers(wagers map[string]int) error {
	if g.Phase != PhaseFinalWager || g.Final == nil {
		return conflictf("ставки принимаются только до показа финального вопроса, текущая фаза — %q", g.Phase)
	}
	if len(wagers) == 0 {
		return invalidf("не передано ни одной ставки (wagers)")
	}

	// Сначала проверяем все ставки, чтобы ошибка не оставила частичное обновление.
	for playerID, amount := range wagers {
		player := g.player(playerID)
		if player == nil {
			return conflictf("игрок %q не найден", playerID)
		}
		limit := max(player.Score, 0)
		if amount < 0 || amount > limit {
			return conflictf("ставка игрока %q должна быть от 0 до %d, получено %d", player.Name, limit, amount)
		}
	}
	for playerID, amount := range wagers {
		g.Final.Wagers[playerID] = amount
	}
	return nil
}

// RevealFinalQuestion открывает финальный вопрос на табло. Требует, чтобы
// ставки были заданы для всех игроков.
func (g *Game) RevealFinalQuestion() error {
	if g.Phase != PhaseFinalWager || g.Final == nil {
		return conflictf("показать финальный вопрос можно только после сбора ставок, текущая фаза — %q", g.Phase)
	}
	for _, player := range g.Players {
		if _, ok := g.Final.Wagers[player.ID]; !ok {
			return conflictf("игрок %q ещё не сделал ставку", player.Name)
		}
	}
	g.Phase = PhaseFinalQuestion
	return nil
}

// RevealFinalAnswer показывает правильный ответ финального вопроса на табло.
func (g *Game) RevealFinalAnswer() error {
	if g.Phase != PhaseFinalQuestion || g.Final == nil {
		return conflictf("показать ответ можно только на финальном вопросе, текущая фаза — %q", g.Phase)
	}
	g.Final.AnswerRevealed = true
	return nil
}

// JudgeFinal оценивает ответ игрока в финале и сразу меняет его счёт:
// верный ответ приносит ставку, неверный — снимает её, «не отвечал» ничего не меняет.
// Оценить ответ каждого игрока можно только один раз.
func (g *Game) JudgeFinal(playerID string, verdict FinalVerdict) error {
	if g.Phase != PhaseFinalQuestion || g.Final == nil {
		return conflictf("оценить ответ можно только на финальном вопросе, текущая фаза — %q", g.Phase)
	}
	player := g.player(playerID)
	if player == nil {
		return conflictf("игрок %q не найден", playerID)
	}
	if _, judged := g.Final.Results[playerID]; judged {
		return conflictf("ответ игрока %q уже оценён", player.Name)
	}

	var delta int
	switch verdict {
	case VerdictCorrect:
		delta = g.Final.Wagers[playerID]
	case VerdictWrong:
		delta = -g.Final.Wagers[playerID]
	case VerdictSkipped:
		delta = 0
	default:
		return invalidf("неизвестный вердикт %q (допустимы correct, wrong, skipped)", verdict)
	}

	player.Score += delta
	g.Final.Results[playerID] = FinalResult{Verdict: verdict, Delta: delta}
	return nil
}

// FinishGame завершает игру. С табло игру можно закончить досрочно (например,
// если в пакете нет финала); на финальном вопросе — только когда оценены
// ответы всех игроков.
func (g *Game) FinishGame() error {
	switch g.Phase {
	case PhaseBoard:
		g.Result = nil
		g.Phase = PhaseFinished
		return nil
	case PhaseFinalQuestion:
		for _, player := range g.Players {
			if _, judged := g.Final.Results[player.ID]; !judged {
				return conflictf("ответ игрока %q ещё не оценён", player.Name)
			}
		}
		g.Final.AnswerRevealed = true
		g.Phase = PhaseFinished
		return nil
	default:
		return conflictf("завершить игру сейчас нельзя: текущая фаза — %q", g.Phase)
	}
}

// AdjustScore вручную меняет счёт игрока на delta. Действие нужно, чтобы
// исправить ошибку ведущего; на фазу игры оно не влияет.
func (g *Game) AdjustScore(playerID string, delta int) error {
	if g.Phase == PhaseFinished {
		return conflictf("игра уже завершена, менять счёт нельзя")
	}
	player := g.player(playerID)
	if player == nil {
		return conflictf("игрок %q не найден", playerID)
	}
	if delta == 0 {
		return invalidf("изменение счёта (delta) не должно быть нулевым")
	}
	player.Score += delta
	return nil
}

// currentCell возвращает тему и вопрос, открытый в данный момент.
// Если вопрос не открыт, ok равен false.
func (g *Game) currentCell() (themeName string, question *Question, ok bool) {
	if g.Current == nil {
		return "", nil, false
	}
	themeIndex, questionIndex, ok := g.Pack.cellAt(g.Current.Cell)
	if !ok {
		return "", nil, false
	}
	return g.Pack.Themes[themeIndex].Name, &g.Pack.Themes[themeIndex].Questions[questionIndex], true
}

// themeName возвращает название темы клетки с номером cell.
func (g *Game) themeName(cell int) string {
	themeIndex, _, ok := g.Pack.cellAt(cell)
	if !ok {
		return ""
	}
	return g.Pack.Themes[themeIndex].Name
}

// player возвращает указатель на игрока с данным идентификатором или nil.
func (g *Game) player(id string) *Player {
	for i := range g.Players {
		if g.Players[i].ID == id {
			return &g.Players[i]
		}
	}
	return nil
}
