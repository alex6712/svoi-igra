// Package game содержит правила «Своей игры»: модель пакета вопросов,
// состояние партии и допустимые действия ведущего. Пакет не знает ничего
// о сети, базе данных и интерфейсе — это чистая логика, которую легко тестировать.
package game

import (
	"errors"
	"fmt"
)

// ErrInvalidAction возвращается, когда действие нельзя выполнить из-за
// ошибки в самом запросе: неизвестный тип, нет обязательного поля и т. п.
var ErrInvalidAction = errors.New("некорректное действие")

// ErrInvalidPack возвращается, когда пакет вопросов не прошёл проверку.
var ErrInvalidPack = errors.New("некорректный пакет вопросов")

// ConflictError сообщает, что действие корректно по форме, но противоречит
// текущему состоянию игры: не та фаза, вопрос уже сыгран, ставка вне
// допустимого диапазона и т. п.
type ConflictError struct {
	Message string
}

func (e *ConflictError) Error() string { return e.Message }

// conflictf создаёт ConflictError с отформатированным сообщением.
func conflictf(format string, args ...any) error {
	return &ConflictError{Message: fmt.Sprintf(format, args...)}
}

// invalidf создаёт ошибку, обёрнутую вокруг ErrInvalidAction.
func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidAction, fmt.Sprintf(format, args...))
}
