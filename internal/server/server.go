package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"polonium.me/devplatform/internal/modules"
)

type Server struct {
	router       *chi.Mux
	manager      *modules.Manager
	runtime      *modules.WazeroRuntime
	moduleErrors []modules.ModuleError
}

func New(moduleDirectory string) (*Server, error) {
	discovered, moduleErrors, err := modules.DiscoverModules(moduleDirectory)
	if err != nil {
		return nil, err
	}

	registry := modules.NewRegistry()

	for _, manifest := range discovered {
		if err := registry.Register(manifest); err != nil {
			return nil, err
		}
	}

	runtime := modules.NewWazeroRuntime()
	manager := modules.NewManager(registry, runtime)

	s := &Server{
		router:       chi.NewRouter(),
		manager:      manager,
		runtime:      runtime,
		moduleErrors: moduleErrors,
	}

	s.routes()

	return s, nil
}

func (s *Server) Start(address string) error {
	return http.ListenAndServe(address, s.router)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.router.ServeHTTP(w, r)
}

func (s *Server) Close() error {
	return s.runtime.Close()
}
