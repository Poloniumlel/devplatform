package server

import (
	"net/http"
	"strings"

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

	// Platform management endpoints.
	s.router.Route("/api/modules", func(r chi.Router) {
		r.Get("/", moduleHandler.List)
		r.Get("/errors", moduleHandler.Errors)
		r.Post("/{id}/activate", moduleHandler.Activate)
		r.Post("/{id}/disable", moduleHandler.Disable)
		r.Post("/{id}/fail", moduleHandler.Fail)
	})

	// Dynamic routes owned by active modules.
	s.router.Handle("/api/{moduleID}/*", http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "moduleID")
			modulePath := "/" + strings.TrimPrefix(
				chi.URLParam(r, "*"),
				"/",
			)

			routes := s.runtime.Routes(id)

			pathExists := false
			methodExists := false

			for _, route := range routes {
				if route.Path != modulePath {
					continue
				}

				pathExists = true

				if route.Method == r.Method {
					methodExists = true
				}
			}

			if !pathExists {
				http.NotFound(w, r)
				return
			}

			if !methodExists {
				http.Error(
					w,
					"Method Not Allowed",
					http.StatusMethodNotAllowed,
				)
				return
			}

			moduleHandler.DispatchModule(
				w,
				r,
				id,
				modulePath,
			)
		},
	))
}
