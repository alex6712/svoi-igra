package game

import (
	"strings"
	"testing"
)

func TestBuzzOrderAndReset(t *testing.T) {
	g := newTestGame(t)
	mustApply(t, g, Action{Type: ActionOpenQuestion, Cell: cellPtr(1)})

	// Нажатия записываются в порядке прихода, первый — победитель.
	if err := g.Buzz("p2"); err != nil {
		t.Fatalf("Buzz(p2): %v", err)
	}
	if err := g.Buzz("p1"); err != nil {
		t.Fatalf("Buzz(p1): %v", err)
	}
	if g.Current == nil || len(g.Current.Buzzes) != 2 || g.Current.Buzzes[0] != "p2" || g.Current.Buzzes[1] != "p1" {
		t.Fatalf("Buzzes = %+v, ожидались [p2 p1]", g.Current)
	}
	publicJSON := marshalView(t, g, false)
	if !strings.Contains(publicJSON, `"buzzes":["p2","p1"]`) {
		t.Errorf("публичное представление не содержит порядок нажатий: %s", publicJSON)
	}

	// Повторное нажатие и несуществующий игрок отклоняются.
	mustConflict(t, g.Buzz("p2"))
	mustConflict(t, g.Buzz("p99"))

	// Сброс очищает нажатия, после него можно нажать заново.
	if err := g.ResetBuzzes(); err != nil {
		t.Fatalf("ResetBuzzes: %v", err)
	}
	if len(g.Current.Buzzes) != 0 {
		t.Errorf("после сброса Buzzes = %v, ожидалась пустота", g.Current.Buzzes)
	}
	mustConflict(t, g.ResetBuzzes())
	if err := g.Buzz("p3"); err != nil {
		t.Fatalf("Buzz(p3) после сброса: %v", err)
	}
	if len(g.Current.Buzzes) != 1 || g.Current.Buzzes[0] != "p3" {
		t.Errorf("Buzzes после повторного нажатия = %v", g.Current.Buzzes)
	}

	// Действие ведущего reset_buzzes работает через Apply.
	mustApply(t, g, Action{Type: ActionResetBuzzes})
	if len(g.Current.Buzzes) != 0 {
		t.Errorf("после Apply(reset_buzzes) Buzzes = %v", g.Current.Buzzes)
	}
}

func TestBuzzRejectedOutsideNormalQuestion(t *testing.T) {
	g := newTestGame(t)
	mustConflict(t, g.Buzz("p1")) // фаза board

	mustApply(t, g, Action{Type: ActionOpenQuestion, Cell: cellPtr(0)}) // Кот в мешке
	mustConflict(t, g.Buzz("p1"))
	mustApply(t, g, Action{Type: ActionAssignCat, PlayerID: "p1", Stake: cellPtr(100)})
	mustConflict(t, g.Buzz("p2")) // отвечает назначенный игрок
	mustConflict(t, g.ResetBuzzes())

	mustApply(t, g, Action{Type: ActionJudgeCat, Correct: boolPtr(true)})
	mustConflict(t, g.Buzz("p1")) // фаза result
}
