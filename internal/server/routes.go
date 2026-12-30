package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"polonium.me/devplatform/internal/server/handlers"
)

func (s *Server) routes() {
	moduleHandler := handlers.NewModuleHandler(
		s.manager,
		s.moduleErrors,
	)

	s.router.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	s.router.Route("/api/modules", func(r chi.Router) {
		r.Get("/", moduleHandler.List)
		r.Get("/errors", moduleHandler.Errors)
		r.Post("/{id}/activate", moduleHandler.Activate)
		r.Post("/{id}/disable", moduleHandler.Disable)
		r.Post("/{id}/fail", moduleHandler.Fail)
		r.Get("/{id}/runtime/*", moduleHandler.Dispatch)
		r.Post("/{id}/runtime/*", moduleHandler.Dispatch)
		r.Put("/{id}/runtime/*", moduleHandler.Dispatch)
		r.Patch("/{id}/runtime/*", moduleHandler.Dispatch)
		r.Delete("/{id}/runtime/*", moduleHandler.Dispatch)
	})
}
