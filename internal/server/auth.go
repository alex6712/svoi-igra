package server

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// requireHost пускает дальше только запросы с верным токеном ведущего
// в заголовке Authorization: Bearer <токен>.
func (s *Server) requireHost(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.isHostToken(bearerToken(r)) {
			s.writeError(w, http.StatusUnauthorized, "unauthorized",
				"нужен верный токен ведущего в заголовке Authorization: Bearer <токен>")
			return
		}
		next(w, r)
	})
}

// bearerToken извлекает токен из заголовка Authorization: Bearer <токен>.
func bearerToken(r *http.Request) string {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// isHostToken сравнивает токен за постоянное время, чтобы его нельзя было
// подобрать по времени ответа сервера.
func (s *Server) isHostToken(token string) bool {
	return token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) == 1
}
