package httpapi

import (
	"net/http"

	"podhod/server/internal/service"
)

func savedTemplateRoutes(mux *http.ServeMux, s *service.Service) {
	mux.HandleFunc(
		"GET /v1/saved-templates",
		requireScope("schedule:read", func(w http.ResponseWriter, r *http.Request, owner string) {
			result, err := s.GetSavedTemplates(r.Context(), owner)
			respond(w, result, err)
		}),
	)
	mux.HandleFunc(
		"PUT /v1/saved-templates",
		requireScope("schedule:write", func(w http.ResponseWriter, r *http.Request, owner string) {
			var input service.SavedTrainingTemplatesWrite
			if !decode(w, r, &input) {
				return
			}
			result, err := s.ReplaceSavedTemplates(r.Context(), owner, input)
			respond(w, result, err)
		}),
	)
}
