package server

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

const frontendMissingMessage = "Фронтенд не собран. Выполните `npm run build` в папке web и пересоберите бинарник."

// spaHandler раздаёт собранный фронтенд из s.assets.
//
// По адресам / и /host отдаётся index.html (дальше маршрутом управляет React),
// по остальным путям — только реально существующие файлы. Неизвестные адреса
// /api/… получают JSON-ошибку 404, а не index.html.
func (s *Server) spaHandler() http.Handler {
	if s.assets == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				s.writeError(w, http.StatusNotFound, "not_found", "такого метода API нет")
				return
			}
			http.Error(w, frontendMissingMessage, http.StatusServiceUnavailable)
		})
	}

	files := http.FileServerFS(s.assets)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			s.writeError(w, http.StatusNotFound, "not_found", "такого метода API нет")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			s.writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "метод не поддерживается")
			return
		}

		// Эти адреса обслуживает React: /board — табло, /host — пульт ведущего,
		// /play — кнопка игрока на телефоне.
		switch r.URL.Path {
		case "/", "/board", "/board/", "/host", "/host/", "/play", "/play/":
			serveIndex(w, s.assets)
			return
		}

		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		info, err := fs.Stat(s.assets, name)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		// Файлы в assets/ содержат хеш в имени, поэтому их можно кешировать навсегда.
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

// serveIndex отдаёт index.html без долгого кеширования, чтобы после обновления
// приложения браузер сразу получил новую версию.
func serveIndex(w http.ResponseWriter, assets fs.FS) {
	data, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		http.Error(w, frontendMissingMessage, http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}
