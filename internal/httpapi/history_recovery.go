package httpapi

import (
	"net/http"

	"podhod/server/internal/service"
)

func historyRecoveryRoutes(mux *http.ServeMux, s *service.Service) {
	mux.HandleFunc("GET /v1/history/{sessionID}/recovery",
		requireScope("workout:read", func(w http.ResponseWriter, r *http.Request, owner string) {
			result, err := s.GetHistoryRecovery(r.Context(), owner, r.PathValue("sessionID"))
			respond(w, result, err)
		}),
	)
	mux.HandleFunc("PUT /v1/history/{sessionID}/recovery",
		requireScope("workout:write", func(w http.ResponseWriter, r *http.Request, owner string) {
			var input service.HistoryRecoveryWrite
			if !decode(w, r, &input) {
				return
			}
			result, err := s.RecoverHistory(r.Context(), owner, r.PathValue("sessionID"), input)
			respond(w, result, err)
		}),
	)
}
