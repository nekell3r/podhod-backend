package httpapi

import (
	"net/http"

	"podhod/server/internal/service"
)

func creatineRoutes(mux *http.ServeMux, s *service.Service) {
	mux.HandleFunc(
		"GET /v1/creatine/{date}",
		requireScope("workout:read", func(w http.ResponseWriter, r *http.Request, owner string) {
			result, err := s.GetCreatine(r.Context(), owner, r.PathValue("date"))
			respond(w, result, err)
		}),
	)
	mux.HandleFunc(
		"PUT /v1/creatine/{date}",
		requireScope("workout:write", func(w http.ResponseWriter, r *http.Request, owner string) {
			var input service.CreatineDayWrite
			if !decode(w, r, &input) {
				return
			}
			result, err := s.ReplaceCreatine(r.Context(), owner, r.PathValue("date"), input)
			respond(w, result, err)
		}),
	)
}
