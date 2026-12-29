package game

// Типы действий, которые принимает POST /api/game/actions.
// start_game, reset_game и undo управляют игрой целиком и обрабатываются
// сервером; остальные действия применяются к текущей партии методом Apply.
const (
	ActionStartGame           = "start_game"
	ActionResetGame           = "reset_game"
	ActionUndo                = "undo"
	ActionOpenQuestion        = "open_question"
	ActionAssignCat           = "assign_cat"
	ActionAwardAnswer         = "award_answer"
	ActionJudgeCat            = "judge_cat"
	ActionResetBuzzes         = "reset_buzzes"
	ActionNoAnswer            = "no_answer"
	ActionNextQuestion        = "next_question"
	ActionStartFinal          = "start_final"
	ActionSetFinalWagers      = "set_final_wagers"
	ActionRevealFinalQuestion = "reveal_final_question"
	ActionRevealFinalAnswer   = "reveal_final_answer"
	ActionJudgeFinal          = "judge_final"
	ActionFinishGame          = "finish_game"
	ActionAdjustScore         = "adjust_score"
)

// Action — одно действие ведущего. Набор используемых полей зависит от Type:
//
//	start_game            packId, players
//	reset_game            —
//	undo                  —
//	open_question         cell
//	assign_cat            playerId, stake
//	award_answer          playerId
//	judge_cat             correct
//	reset_buzzes          —
//	no_answer             —
//	next_question         —
//	start_final           —
//	set_final_wagers      wagers
//	reveal_final_question —
//	reveal_final_answer   —
//	judge_final           playerId, verdict
//	finish_game           —
//	adjust_score          playerId, delta
type Action struct {
	Type     string         `json:"type"`
	PackID   string         `json:"packId,omitempty"`
	Players  []string       `json:"players,omitempty"`
	Cell     *int           `json:"cell,omitempty"`
	PlayerID string         `json:"playerId,omitempty"`
	Stake    *int           `json:"stake,omitempty"`
	Correct  *bool          `json:"correct,omitempty"`
	Wagers   map[string]int `json:"wagers,omitempty"`
	Verdict  string         `json:"verdict,omitempty"`
	Delta    *int           `json:"delta,omitempty"`
}

// IsGameAction сообщает, относится ли тип действия к текущей партии.
// Для start_game, reset_game и undo возвращается false: ими управляет сервер.
func IsGameAction(actionType string) bool {
	switch actionType {
	case ActionOpenQuestion, ActionAssignCat, ActionAwardAnswer, ActionJudgeCat,
		ActionResetBuzzes, ActionNoAnswer, ActionNextQuestion, ActionStartFinal, ActionSetFinalWagers,
		ActionRevealFinalQuestion, ActionRevealFinalAnswer, ActionJudgeFinal,
		ActionFinishGame, ActionAdjustScore:
		return true
	}
	return false
}

// Apply выполняет действие над текущей партией. Действия start_game,
// reset_game и undo сюда не входят: они обрабатываются сервером.
func (g *Game) Apply(action Action) error {
	switch action.Type {
	case ActionOpenQuestion:
		if action.Cell == nil {
			return invalidf("для open_question нужно поле cell")
		}
		return g.OpenQuestion(*action.Cell)

	case ActionAssignCat:
		if action.PlayerID == "" {
			return invalidf("для assign_cat нужно поле playerId")
		}
		if action.Stake == nil {
			return invalidf("для assign_cat нужно поле stake")
		}
		return g.AssignCat(action.PlayerID, *action.Stake)

	case ActionAwardAnswer:
		if action.PlayerID == "" {
			return invalidf("для award_answer нужно поле playerId")
		}
		return g.AwardAnswer(action.PlayerID)

	case ActionJudgeCat:
		if action.Correct == nil {
			return invalidf("для judge_cat нужно поле correct")
		}
		return g.JudgeCat(*action.Correct)

	case ActionResetBuzzes:
		return g.ResetBuzzes()

	case ActionNoAnswer:
		return g.NoAnswer()

	case ActionNextQuestion:
		return g.NextQuestion()

	case ActionStartFinal:
		return g.StartFinal()

	case ActionSetFinalWagers:
		if len(action.Wagers) == 0 {
			return invalidf("для set_final_wagers нужно непустое поле wagers")
		}
		return g.SetFinalWagers(action.Wagers)

	case ActionRevealFinalQuestion:
		return g.RevealFinalQuestion()

	case ActionRevealFinalAnswer:
		return g.RevealFinalAnswer()

	case ActionJudgeFinal:
		if action.PlayerID == "" {
			return invalidf("для judge_final нужно поле playerId")
		}
		if action.Verdict == "" {
			return invalidf("для judge_final нужно поле verdict")
		}
		return g.JudgeFinal(action.PlayerID, FinalVerdict(action.Verdict))

	case ActionFinishGame:
		return g.FinishGame()

	case ActionAdjustScore:
		if action.PlayerID == "" {
			return invalidf("для adjust_score нужно поле playerId")
		}
		if action.Delta == nil {
			return invalidf("для adjust_score нужно поле delta")
		}
		return g.AdjustScore(action.PlayerID, *action.Delta)

	default:
		return invalidf("неизвестный тип действия %q", action.Type)
	}
}
