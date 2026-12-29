package packimport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"svoi-igra/internal/game"
)

// ErrBadURL возвращается, если ссылка на пакет не является http(s)-адресом.
var ErrBadURL = errors.New("некорректная ссылка")

// fetchTimeout ограничивает время скачивания пакета по ссылке.
const fetchTimeout = 10 * time.Second

// FetchURL скачивает JSON-пакет по ссылке http(s) и возвращает разобранный пакет.
// Размер ответа ограничен MaxPackSize, время ожидания — fetchTimeout.
func FetchURL(ctx context.Context, rawURL string) (*game.Pack, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("%w: нужен адрес вида http://… или https://…", ErrBadURL)
	}

	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadURL, err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("скачать пакет по ссылке: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("сервер по ссылке вернул статус %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxPackSize+1))
	if err != nil {
		return nil, fmt.Errorf("прочитать ответ по ссылке: %w", err)
	}
	if len(data) > MaxPackSize {
		return nil, fmt.Errorf("ответ по ссылке больше %d байт", MaxPackSize)
	}
	return game.ParsePack(data)
}
