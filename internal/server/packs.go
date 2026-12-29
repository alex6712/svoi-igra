package server

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"svoi-igra/internal/game"
	"svoi-igra/internal/packimport"
	"svoi-igra/internal/store"
)

// packSummary — краткие сведения о пакете для списка в пульте ведущего.
// Тексты вопросов и ответов сюда не попадают.
type packSummary struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	Author        string    `json:"author,omitempty"`
	Description   string    `json:"description,omitempty"`
	ThemeCount    int       `json:"themeCount"`
	QuestionCount int       `json:"questionCount"`
	CatInBagCount int       `json:"catInBagCount"`
	HasFinal      bool      `json:"hasFinal"`
	Origin        string    `json:"origin,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// packDetail — полный пакет для предпросмотра ведущим.
type packDetail struct {
	ID     string `json:"id"`
	Origin string `json:"origin,omitempty"`
	game.Pack
}

// importURLRequest — тело запроса POST /api/packs/import-url.
type importURLRequest struct {
	URL string `json:"url"`
}

// reloadResponse — ответ POST /api/packs/reload: обновлённый список и итоги синхронизации.
type reloadResponse struct {
	Packs     []packSummary `json:"packs"`
	Added     int           `json:"added"`
	Updated   int           `json:"updated"`
	Removed   int           `json:"removed"`
	Unchanged int           `json:"unchanged"`
	Problems  []string      `json:"problems"`
}

// summarizePack собирает краткие сведения о пакете.
func summarizePack(record store.PackRecord) packSummary {
	summary := packSummary{
		ID:            record.ID,
		Title:         record.Pack.Title,
		Author:        record.Pack.Author,
		Description:   record.Pack.Description,
		ThemeCount:    len(record.Pack.Themes),
		QuestionCount: record.Pack.QuestionCount(),
		HasFinal:      record.Pack.Final != nil,
		Origin:        record.Origin,
		CreatedAt:     record.CreatedAt,
		UpdatedAt:     record.UpdatedAt,
	}
	for _, theme := range record.Pack.Themes {
		for _, question := range theme.Questions {
			if question.Type == game.QuestionCatInBag {
				summary.CatInBagCount++
			}
		}
	}
	return summary
}

// summarizePacks переводит записи базы в краткие сведения. Результат всегда
// не nil, чтобы в JSON получался пустой массив [], а не null.
func summarizePacks(records []store.PackRecord) []packSummary {
	summaries := make([]packSummary, 0, len(records))
	for _, record := range records {
		summaries = append(summaries, summarizePack(record))
	}
	return summaries
}

// handleListPacks — GET /api/packs: список пакетов без ответов и текстов вопросов.
func (s *Server) handleListPacks(w http.ResponseWriter, r *http.Request) {
	records, err := s.store.ListPacks(r.Context())
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, summarizePacks(records))
}

// handleGetPack — GET /api/packs/{id}: полный пакет с вопросами и ответами (только ведущий).
func (s *Server) handleGetPack(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	record, err := s.store.FindPack(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		s.writeError(w, http.StatusNotFound, "not_found", fmt.Sprintf("пакет %q не найден", id))
		return
	}
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, packDetail{ID: record.ID, Origin: record.Origin, Pack: record.Pack})
}

// handleCreatePack — POST /api/packs: создаёт пакет из JSON-тела запроса.
func (s *Server) handleCreatePack(w http.ResponseWriter, r *http.Request) {
	data, err := readBodyLimited(w, r, packimport.MaxPackSize)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	pack, err := game.ParsePack(data)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid_pack", err.Error())
		return
	}
	s.saveImportedPack(w, r, *pack, "")
}

// handleImportPack — POST /api/packs/import: импорт файла (multipart, поле file)
// или JSON-тела запроса. Формат определяется по Content-Type.
func (s *Server) handleImportPack(w http.ResponseWriter, r *http.Request) {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType == "multipart/form-data" {
		s.importPackFromUpload(w, r)
		return
	}
	s.handleCreatePack(w, r)
}

// importPackFromUpload разбирает multipart-форму с файлом в поле file.
func (s *Server) importPackFromUpload(w http.ResponseWriter, r *http.Request) {
	// Кроме самого файла форма содержит границы и заголовки частей — добавляем запас.
	const multipartOverhead = 64 << 10
	r.Body = http.MaxBytesReader(w, r.Body, packimport.MaxPackSize+multipartOverhead)

	if err := r.ParseMultipartForm(packimport.MaxPackSize); err != nil {
		s.writeError(w, http.StatusBadRequest, "bad_request",
			"не удалось разобрать multipart-форму: "+err.Error())
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll() // удаляет временные файлы, если они создавались
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "bad_request",
			"в форме нет файла в поле \"file\"")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, packimport.MaxPackSize+1))
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "bad_request",
			"не удалось прочитать файл «"+header.Filename+"»: "+err.Error())
		return
	}
	if len(data) > packimport.MaxPackSize {
		s.writeError(w, http.StatusBadRequest, "bad_request",
			fmt.Sprintf("файл больше %d байт", packimport.MaxPackSize))
		return
	}

	pack, err := game.ParsePack(data)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid_pack", err.Error())
		return
	}
	s.saveImportedPack(w, r, *pack, "")
}

// handleImportPackURL — POST /api/packs/import-url: скачивает пакет по ссылке.
// Повторный импорт той же ссылки обновляет ранее импортированный пакет.
func (s *Server) handleImportPackURL(w http.ResponseWriter, r *http.Request) {
	var request importURLRequest
	if err := decodeJSON(w, r, &request); err != nil {
		s.writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	rawURL := strings.TrimSpace(request.URL)
	if rawURL == "" {
		s.writeError(w, http.StatusBadRequest, "bad_request", "не указан адрес пакета (url)")
		return
	}

	pack, err := packimport.FetchURL(r.Context(), rawURL)
	if err != nil {
		switch {
		case errors.Is(err, packimport.ErrBadURL):
			s.writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		case errors.Is(err, game.ErrInvalidPack):
			s.writeError(w, http.StatusBadRequest, "invalid_pack", err.Error())
		default:
			// Ошибка на стороне внешнего сервера или сети.
			s.writeError(w, http.StatusBadGateway, "bad_gateway", err.Error())
		}
		return
	}
	s.saveImportedPack(w, r, *pack, "url:"+rawURL)
}

// saveImportedPack сохраняет пакет, полученный из файла, по ссылке или через API.
// Если origin не пуст и пакет с таким origin уже есть, обновляется он (ID и дата
// создания сохраняются, ответ — 200). Иначе создаётся новый пакет (ответ — 201).
func (s *Server) saveImportedPack(w http.ResponseWriter, r *http.Request, pack game.Pack, origin string) {
	ctx := r.Context()
	now := time.Now().UTC()
	record := store.PackRecord{
		ID:        store.NewID(),
		Pack:      pack,
		Origin:    origin,
		CreatedAt: now,
		UpdatedAt: now,
	}
	status := http.StatusCreated

	if origin != "" {
		existing, err := s.store.ListPacks(ctx)
		if err != nil {
			s.writeInternalError(w, err)
			return
		}
		for _, candidate := range existing {
			if candidate.Origin == origin {
				record.ID = candidate.ID
				record.CreatedAt = candidate.CreatedAt
				status = http.StatusOK
				break
			}
		}
	}

	if err := s.store.SavePack(ctx, record); err != nil {
		s.writeInternalError(w, err)
		return
	}
	s.writeJSON(w, status, summarizePack(record))
}

// handleReloadPacks — POST /api/packs/reload: перечитывает папку packs и
// синхронизирует её содержимое с базой.
func (s *Server) handleReloadPacks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	result, err := packimport.SyncFolder(ctx, s.store, s.packsDir)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	records, err := s.store.ListPacks(ctx)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}

	problems := result.Problems
	if problems == nil {
		problems = []string{}
	}
	s.writeJSON(w, http.StatusOK, reloadResponse{
		Packs:     summarizePacks(records),
		Added:     result.Added,
		Updated:   result.Updated,
		Removed:   result.Removed,
		Unchanged: result.Unchanged,
		Problems:  problems,
	})
}

// handleDeletePack — DELETE /api/packs/{id}: удаляет пакет из базы.
// Текущая игра не пострадает: в ней хранится собственная копия пакета.
func (s *Server) handleDeletePack(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.DeletePack(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		s.writeError(w, http.StatusNotFound, "not_found", fmt.Sprintf("пакет %q не найден", id))
		return
	}
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
