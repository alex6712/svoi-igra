package game

// View — состояние игры, готовое к отправке клиенту. Если host равен true,
// в представление попадают правильные ответы и другие поля, скрытые от табло.
type View struct {
	Phase          Phase         `json:"phase"`
	Pack           *PackInfo     `json:"pack,omitempty"`
	Players        []Player      `json:"players,omitempty"`
	Themes         []ThemeView   `json:"themes,omitempty"`
	Current        *QuestionView `json:"currentQuestion,omitempty"`
	Result         *Result       `json:"result,omitempty"`
	Final          *FinalView    `json:"final,omitempty"`
	FinalAvailable bool          `json:"finalAvailable,omitempty"`
	CanUndo        bool          `json:"canUndo,omitempty"`
}

// PackInfo — сведения о пакете, которые видны на табло.
type PackInfo struct {
	Title       string `json:"title"`
	Author      string `json:"author,omitempty"`
	Description string `json:"description,omitempty"`
}

// ThemeView — тема на табло. Тип вопроса не раскрывается, пока клетка не открыта.
type ThemeView struct {
	Name      string     `json:"name"`
	Questions []CellView `json:"questions"`
}

// CellView — клетка табло. Cell — плоский номер вопроса для действий API.
type CellView struct {
	Cell   int  `json:"cell"`
	Value  int  `json:"value"`
	Closed bool `json:"closed"`
}

// QuestionView — открытый вопрос. В фазе cat_in_bag текст скрыт, пока ведущий
// не назначит отвечающего и ставку; Answer присутствует только в ответе для ведущего.
type QuestionView struct {
	Cell      int          `json:"cell"`
	Theme     string       `json:"theme"`
	Value     int          `json:"value"`
	Text      string       `json:"text,omitempty"`
	Type      QuestionType `json:"type"`
	Stake     int          `json:"stake"`
	Responder string       `json:"responder,omitempty"`
	Buzzes    []string     `json:"buzzes,omitempty"`
	Answer    string       `json:"answer,omitempty"`
	MinStake  int          `json:"minStake,omitempty"`
	MaxStake  int          `json:"maxStake,omitempty"`
}

// FinalView — финальный раунд. На табло вопрос скрыт до конца ставок,
// ответ — до явного показа или завершения игры, а ставки — до показа вопроса.
type FinalView struct {
	Theme          string                 `json:"theme"`
	Question       string                 `json:"question,omitempty"`
	Answer         string                 `json:"answer,omitempty"`
	AnswerRevealed bool                   `json:"answerRevealed"`
	Wagers         map[string]int         `json:"wagers,omitempty"`
	Results        map[string]FinalResult `json:"results,omitempty"`
}

// BuildView собирает представление игры для табло (host == false) или для
// ведущего (host == true). Для отсутствующей игры возвращается фаза idle.
func BuildView(g *Game, host bool) View {
	if g == nil {
		return View{Phase: PhaseIdle}
	}

	view := View{
		Phase: g.Phase,
		Pack: &PackInfo{
			Title:       g.Pack.Title,
			Author:      g.Pack.Author,
			Description: g.Pack.Description,
		},
		Players:        append([]Player(nil), g.Players...),
		FinalAvailable: g.Pack.Final != nil && g.Final == nil,
	}

	cell := 0
	for _, theme := range g.Pack.Themes {
		themeView := ThemeView{
			Name:      theme.Name,
			Questions: make([]CellView, len(theme.Questions)),
		}
		for i, question := range theme.Questions {
			themeView.Questions[i] = CellView{
				Cell:   cell,
				Value:  question.Value,
				Closed: g.Closed[cell],
			}
			cell++
		}
		view.Themes = append(view.Themes, themeView)
	}

	if g.Current != nil {
		themeName, question, ok := g.currentCell()
		if ok {
			questionView := &QuestionView{
				Cell:      g.Current.Cell,
				Theme:     themeName,
				Value:     question.Value,
				Text:      question.Text,
				Type:      question.Type,
				Stake:     g.Current.Stake,
				Responder: g.Current.Responder,
				Buzzes:    append([]string(nil), g.Current.Buzzes...),
			}
			if question.Type == QuestionCatInBag && g.Current.Responder == "" {
				// До назначения отвечающего вопрос и его тип — тайна даже для пульта.
				questionView.Text = ""
				questionView.MinStake = g.Pack.MinValue()
				questionView.MaxStake = g.Pack.MaxValue()
			}
			if host {
				questionView.Answer = question.Answer
			}
			view.Current = questionView
		}
	}

	if g.Result != nil && g.Phase == PhaseResult {
		result := *g.Result
		view.Result = &result
	}

	if g.Final != nil && g.Pack.Final != nil {
		finalView := &FinalView{
			Theme:          g.Pack.Final.Theme,
			AnswerRevealed: g.Final.AnswerRevealed,
			Wagers:         g.Final.Wagers,
			Results:        g.Final.Results,
		}
		if host || g.Phase != PhaseFinalWager {
			finalView.Question = g.Pack.Final.Text
		}
		if host || g.Final.AnswerRevealed {
			finalView.Answer = g.Pack.Final.Answer
		}
		if !host && g.Phase == PhaseFinalWager {
			finalView.Wagers = nil
			finalView.Results = nil
		}
		view.Final = finalView
	}

	return view
}
