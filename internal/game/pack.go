package game

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"
)

// Ограничения формата и игры. Они защищают интерфейс от заведомо
// неудобных пакетов и игр, но оставляют пространство для любых домашних сценариев.
const (
	// MaxThemes — максимальное число тем на табло.
	MaxThemes = 10
	// MaxQuestionsPerTheme — максимальное число вопросов в одной теме.
	MaxQuestionsPerTheme = 10
	// MinPlayers и MaxPlayers ограничивают число игроков в одной игре.
	MinPlayers = 2
	MaxPlayers = 20

	maxNameLen = 60
	maxTextLen = 2000
)

// QuestionType определяет, как разыгрывается вопрос.
type QuestionType string

const (
	// QuestionNormal — обычный вопрос: верный ответ приносит номинал, неверный ничего не меняет.
	QuestionNormal QuestionType = "normal"
	// QuestionCatInBag — «Кот в мешке»: ведущий назначает отвечающего и ставку,
	// верный ответ приносит ставку, неверный — снимает её.
	QuestionCatInBag QuestionType = "cat_in_bag"
)

// Question — вопрос на табло.
type Question struct {
	Value  int          `json:"value"`
	Type   QuestionType `json:"type,omitempty"`
	Text   string       `json:"text"`
	Answer string       `json:"answer"`
}

// Theme — тема, объединяющая вопросы одной колонки табло.
type Theme struct {
	Name      string     `json:"name"`
	Questions []Question `json:"questions"`
}

// Final — финальный вопрос: тема объявляется до ставок, текст открывается после них.
type Final struct {
	Theme  string `json:"theme"`
	Text   string `json:"text"`
	Answer string `json:"answer"`
}

// Pack — пакет вопросов: табло из тем и необязательный финальный раунд.
type Pack struct {
	Title       string  `json:"title"`
	Author      string  `json:"author,omitempty"`
	Description string  `json:"description,omitempty"`
	Themes      []Theme `json:"themes"`
	Final       *Final  `json:"final,omitempty"`
}

// ParsePack разбирает JSON-пакет, проверяет его и приводит к каноническому виду.
// Неизвестные поля считаются ошибкой, чтобы опечатка в имени поля не прошла незамеченной.
func ParsePack(data []byte) (*Pack, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var pack Pack
	if err := dec.Decode(&pack); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPack, err)
	}
	if err := dec.Decode(new(struct{})); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: после объекта пакета есть лишние данные", ErrInvalidPack)
	}
	if err := pack.Normalize(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPack, err)
	}
	return &pack, nil
}

// Normalize проверяет пакет и приводит его к каноническому виду:
// у вопроса без типа появляется тип normal, вопросы темы сортируются по номиналу.
// После Normalize нумерация клеток табло (cell) становится предсказуемой.
func (p *Pack) Normalize() error {
	p.Title = strings.TrimSpace(p.Title)
	if p.Title == "" {
		return errors.New("не заполнено название пакета (title)")
	}
	if utf8.RuneCountInString(p.Title) > maxNameLen {
		return fmt.Errorf("название пакета длиннее %d символов", maxNameLen)
	}
	if len(p.Themes) == 0 {
		return errors.New("в пакете нет ни одной темы")
	}
	if len(p.Themes) > MaxThemes {
		return fmt.Errorf("слишком много тем: %d (максимум %d)", len(p.Themes), MaxThemes)
	}

	seenThemes := make(map[string]bool, len(p.Themes))
	for i := range p.Themes {
		theme := &p.Themes[i]
		theme.Name = strings.TrimSpace(theme.Name)
		if theme.Name == "" {
			return fmt.Errorf("тема %d: не заполнено название", i+1)
		}
		if utf8.RuneCountInString(theme.Name) > maxNameLen {
			return fmt.Errorf("тема %d: название длиннее %d символов", i+1, maxNameLen)
		}
		key := strings.ToLower(theme.Name)
		if seenThemes[key] {
			return fmt.Errorf("название темы %q повторяется", theme.Name)
		}
		seenThemes[key] = true

		if len(theme.Questions) == 0 {
			return fmt.Errorf("тема %q: нет ни одного вопроса", theme.Name)
		}
		if len(theme.Questions) > MaxQuestionsPerTheme {
			return fmt.Errorf("тема %q: слишком много вопросов: %d (максимум %d)",
				theme.Name, len(theme.Questions), MaxQuestionsPerTheme)
		}

		seenValues := make(map[int]bool, len(theme.Questions))
		for j := range theme.Questions {
			question := &theme.Questions[j]
			if err := normalizeQuestion(theme.Name, j+1, question); err != nil {
				return err
			}
			if seenValues[question.Value] {
				return fmt.Errorf("тема %q: номинал %d встречается больше одного раза", theme.Name, question.Value)
			}
			seenValues[question.Value] = true
		}
		sort.SliceStable(theme.Questions, func(a, b int) bool {
			return theme.Questions[a].Value < theme.Questions[b].Value
		})
	}

	if p.Final != nil {
		if err := normalizeFinal(p.Final); err != nil {
			return err
		}
	}
	return nil
}

// normalizeQuestion проверяет один вопрос и подставляет тип по умолчанию.
func normalizeQuestion(themeName string, number int, q *Question) error {
	where := fmt.Sprintf("тема %q, вопрос %d", themeName, number)

	if q.Type == "" {
		q.Type = QuestionNormal
	}
	if q.Type != QuestionNormal && q.Type != QuestionCatInBag {
		return fmt.Errorf("%s: неизвестный тип %q (допустимы normal и cat_in_bag)", where, q.Type)
	}
	if q.Value <= 0 {
		return fmt.Errorf("%s: номинал должен быть положительным числом", where)
	}
	if strings.TrimSpace(q.Text) == "" {
		return fmt.Errorf("%s: не заполнен текст вопроса (text)", where)
	}
	if strings.TrimSpace(q.Answer) == "" {
		return fmt.Errorf("%s: не заполнен ответ (answer)", where)
	}
	if utf8.RuneCountInString(q.Text) > maxTextLen {
		return fmt.Errorf("%s: текст вопроса длиннее %d символов", where, maxTextLen)
	}
	if utf8.RuneCountInString(q.Answer) > maxTextLen {
		return fmt.Errorf("%s: ответ длиннее %d символов", where, maxTextLen)
	}
	return nil
}

// normalizeFinal проверяет финальный вопрос.
func normalizeFinal(f *Final) error {
	f.Theme = strings.TrimSpace(f.Theme)
	if f.Theme == "" {
		return errors.New("финал: не заполнена тема")
	}
	if strings.TrimSpace(f.Text) == "" {
		return errors.New("финал: не заполнен текст вопроса")
	}
	if strings.TrimSpace(f.Answer) == "" {
		return errors.New("финал: не заполнен ответ")
	}
	if utf8.RuneCountInString(f.Theme) > maxNameLen {
		return fmt.Errorf("финал: тема длиннее %d символов", maxNameLen)
	}
	if utf8.RuneCountInString(f.Text) > maxTextLen {
		return fmt.Errorf("финал: текст вопроса длиннее %d символов", maxTextLen)
	}
	if utf8.RuneCountInString(f.Answer) > maxTextLen {
		return fmt.Errorf("финал: ответ длиннее %d символов", maxTextLen)
	}
	return nil
}

// QuestionCount возвращает общее число вопросов на табло.
func (p *Pack) QuestionCount() int {
	total := 0
	for i := range p.Themes {
		total += len(p.Themes[i].Questions)
	}
	return total
}

// MinValue возвращает наименьший номинал на табло.
// Для корректного пакета (хотя бы один вопрос) результат всегда больше нуля.
func (p *Pack) MinValue() int {
	lowest := 0
	for i := range p.Themes {
		for j := range p.Themes[i].Questions {
			value := p.Themes[i].Questions[j].Value
			if lowest == 0 || value < lowest {
				lowest = value
			}
		}
	}
	return lowest
}

// MaxValue возвращает наибольший номинал на табло.
func (p *Pack) MaxValue() int {
	highest := 0
	for i := range p.Themes {
		for j := range p.Themes[i].Questions {
			value := p.Themes[i].Questions[j].Value
			if value > highest {
				highest = value
			}
		}
	}
	return highest
}

// cellAt переводит плоский номер клетки (cell) в индексы темы и вопроса.
// Клетки нумеруются подряд: сначала все вопросы первой темы, затем второй и т. д.
func (p *Pack) cellAt(cell int) (themeIndex, questionIndex int, ok bool) {
	if cell < 0 {
		return 0, 0, false
	}
	for ti := range p.Themes {
		count := len(p.Themes[ti].Questions)
		if cell < count {
			return ti, cell, true
		}
		cell -= count
	}
	return 0, 0, false
}
