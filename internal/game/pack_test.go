package game

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

const testPackJSON = `{
  "title": "Тестовый пакет",
  "author": "Тестер",
  "themes": [
    {
      "name": "Тема А",
      "questions": [
        {"value": 300, "text": "Вопрос 300", "answer": "Ответ 300"},
        {"value": 100, "type": "cat_in_bag", "text": "Вопрос 100", "answer": "Ответ 100"}
      ]
    },
    {
      "name": "Тема Б",
      "questions": [
        {"value": 200, "text": "Вопрос Б", "answer": "Ответ Б"}
      ]
    }
  ],
  "final": {"theme": "Финал", "text": "Финальный вопрос", "answer": "Финальный ответ"}
}`

func mustParsePack(t *testing.T, data string) *Pack {
	t.Helper()
	pack, err := ParsePack([]byte(data))
	if err != nil {
		t.Fatalf("ParsePack вернул ошибку: %v", err)
	}
	return pack
}

func TestParsePackNormalizes(t *testing.T) {
	pack := mustParsePack(t, testPackJSON)

	if pack.Title != "Тестовый пакет" || pack.Author != "Тестер" {
		t.Errorf("метаданные пакета = %q / %q, хотелось «Тестовый пакет» / «Тестер»", pack.Title, pack.Author)
	}

	questions := pack.Themes[0].Questions
	if len(questions) != 2 {
		t.Fatalf("в первой теме %d вопросов, ожидалось 2", len(questions))
	}
	if questions[0].Value != 100 || questions[1].Value != 300 {
		t.Errorf("вопросы не отсортированы по номиналу: %d, %d", questions[0].Value, questions[1].Value)
	}
	if questions[0].Type != QuestionCatInBag {
		t.Errorf("тип первого вопроса = %q, ожидался cat_in_bag", questions[0].Type)
	}
	if questions[1].Type != QuestionNormal {
		t.Errorf("тип второго вопроса = %q, ожидался normal по умолчанию", questions[1].Type)
	}

	if got := pack.QuestionCount(); got != 3 {
		t.Errorf("QuestionCount() = %d, ожидалось 3", got)
	}
	if got := pack.MinValue(); got != 100 {
		t.Errorf("MinValue() = %d, ожидалось 100", got)
	}
	if got := pack.MaxValue(); got != 300 {
		t.Errorf("MaxValue() = %d, ожидалось 300", got)
	}
}

func TestPackCellAt(t *testing.T) {
	pack := mustParsePack(t, testPackJSON)

	tests := []struct {
		cell      int
		wantTheme int
		wantQuest int
		wantOK    bool
	}{
		{cell: 0, wantTheme: 0, wantQuest: 0, wantOK: true},
		{cell: 1, wantTheme: 0, wantQuest: 1, wantOK: true},
		{cell: 2, wantTheme: 1, wantQuest: 0, wantOK: true},
		{cell: 3, wantOK: false},
		{cell: -1, wantOK: false},
	}
	for _, tt := range tests {
		theme, question, ok := pack.cellAt(tt.cell)
		if ok != tt.wantOK || (ok && (theme != tt.wantTheme || question != tt.wantQuest)) {
			t.Errorf("cellAt(%d) = (%d, %d, %v), ожидалось (%d, %d, %v)",
				tt.cell, theme, question, ok, tt.wantTheme, tt.wantQuest, tt.wantOK)
		}
	}
}

func TestParsePackRejectsInvalid(t *testing.T) {
	tests := []struct {
		name    string
		json    string
		wantSub string
	}{
		{
			name:    "не JSON",
			json:    `{"title": `,
			wantSub: "некорректный пакет",
		},
		{
			name:    "неизвестное поле",
			json:    `{"title": "П", "themes": [{"name": "Т", "questions": [{"value": 100, "text": "В", "answer": "О", "typo": 1}]}]}`,
			wantSub: "unknown field",
		},
		{
			name:    "лишние данные после объекта",
			json:    `{"title": "П", "themes": [{"name": "Т", "questions": [{"value": 100, "text": "В", "answer": "О"}]}]} {}`,
			wantSub: "лишние данные",
		},
		{
			name:    "пустое название",
			json:    `{"title": "  ", "themes": [{"name": "Т", "questions": [{"value": 100, "text": "В", "answer": "О"}]}]}`,
			wantSub: "название пакета",
		},
		{
			name:    "нет тем",
			json:    `{"title": "П", "themes": []}`,
			wantSub: "нет ни одной темы",
		},
		{
			name:    "пустое название темы",
			json:    `{"title": "П", "themes": [{"name": " ", "questions": [{"value": 100, "text": "В", "answer": "О"}]}]}`,
			wantSub: "тема 1: не заполнено название",
		},
		{
			name: "темы повторяются",
			json: `{"title": "П", "themes": [
				{"name": "Космос", "questions": [{"value": 100, "text": "В", "answer": "О"}]},
				{"name": "космос", "questions": [{"value": 100, "text": "В", "answer": "О"}]}
			]}`,
			wantSub: "повторяется",
		},
		{
			name:    "в теме нет вопросов",
			json:    `{"title": "П", "themes": [{"name": "Т", "questions": []}]}`,
			wantSub: "нет ни одного вопроса",
		},
		{
			name:    "неизвестный тип вопроса",
			json:    `{"title": "П", "themes": [{"name": "Т", "questions": [{"value": 100, "type": "auction", "text": "В", "answer": "О"}]}]}`,
			wantSub: "неизвестный тип",
		},
		{
			name:    "нулевой номинал",
			json:    `{"title": "П", "themes": [{"name": "Т", "questions": [{"value": 0, "text": "В", "answer": "О"}]}]}`,
			wantSub: "номинал",
		},
		{
			name:    "номиналы повторяются",
			json:    `{"title": "П", "themes": [{"name": "Т", "questions": [{"value": 100, "text": "В", "answer": "О"}, {"value": 100, "text": "В2", "answer": "О2"}]}]}`,
			wantSub: "встречается больше одного раза",
		},
		{
			name:    "пустой текст вопроса",
			json:    `{"title": "П", "themes": [{"name": "Т", "questions": [{"value": 100, "text": " ", "answer": "О"}]}]}`,
			wantSub: "текст вопроса",
		},
		{
			name:    "пустой ответ",
			json:    `{"title": "П", "themes": [{"name": "Т", "questions": [{"value": 100, "text": "В", "answer": ""}]}]}`,
			wantSub: "не заполнен ответ",
		},
		{
			name:    "финал без темы",
			json:    `{"title": "П", "themes": [{"name": "Т", "questions": [{"value": 100, "text": "В", "answer": "О"}]}], "final": {"theme": "", "text": "В", "answer": "О"}}`,
			wantSub: "финал: не заполнена тема",
		},
		{
			name:    "финал без ответа",
			json:    `{"title": "П", "themes": [{"name": "Т", "questions": [{"value": 100, "text": "В", "answer": "О"}]}], "final": {"theme": "Т", "text": "В", "answer": " "}}`,
			wantSub: "финал: не заполнен ответ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParsePack([]byte(tt.json))
			if err == nil {
				t.Fatal("ParsePack принял некорректный пакет")
			}
			if !errors.Is(err, ErrInvalidPack) {
				t.Errorf("ошибка не обёрнута вокруг ErrInvalidPack: %v", err)
			}
			if !strings.Contains(err.Error(), tt.wantSub) {
				t.Errorf("ошибка %q не содержит %q", err.Error(), tt.wantSub)
			}
		})
	}
}

func TestParsePackWithoutFinal(t *testing.T) {
	pack := mustParsePack(t, `{"title": "П", "themes": [{"name": "Т", "questions": [{"value": 100, "text": "В", "answer": "О"}]}]}`)
	if pack.Final != nil {
		t.Errorf("Final = %+v, ожидался nil", pack.Final)
	}
}

func TestParsePackLimits(t *testing.T) {
	themes := make([]string, 0, MaxThemes+1)
	for i := 0; i <= MaxThemes; i++ {
		themes = append(themes, fmt.Sprintf(
			`{"name": "Тема %d", "questions": [{"value": 100, "text": "В", "answer": "О"}]}`, i))
	}
	tooManyThemes := `{"title": "П", "themes": [` + strings.Join(themes, ",") + `]}`
	_, err := ParsePack([]byte(tooManyThemes))
	if !errors.Is(err, ErrInvalidPack) || !strings.Contains(err.Error(), "слишком много тем") {
		t.Errorf("пакет с %d темами должен отклоняться, получено: %v", MaxThemes+1, err)
	}

	questions := make([]string, 0, MaxQuestionsPerTheme+1)
	for i := 0; i <= MaxQuestionsPerTheme; i++ {
		// Номиналы разные, чтобы проверка дошла именно до ограничения на количество.
		questions = append(questions, fmt.Sprintf(
			`{"value": %d, "text": "В", "answer": "О"}`, i+1))
	}
	tooManyQuestions := `{"title": "П", "themes": [{"name": "Т", "questions": [` + strings.Join(questions, ",") + `]}]}`
	_, err = ParsePack([]byte(tooManyQuestions))
	if !errors.Is(err, ErrInvalidPack) || !strings.Contains(err.Error(), "слишком много вопросов") {
		t.Errorf("пакет с %d вопросами в теме должен отклоняться, получено: %v", MaxQuestionsPerTheme+1, err)
	}
}
