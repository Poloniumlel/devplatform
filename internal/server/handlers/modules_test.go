package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"polonium.me/devplatform/internal/modules"
)

func setupModuleHandler(t *testing.T) (*ModuleHandler, *chi.Mux) {
	t.Helper()

	registry := modules.NewRegistry()

	err := registry.Register(modules.Manifest{
		ID:          "example",
		Name:        "Example Module",
		Version:     "1.0.0",
		PlatformApi: "1",
		Backend: modules.BackendManifest{
			Runtime: "wasm",
			Entry:   "backend/module.wasm",
		},
		Frontend: modules.FrontendManifest{
			Integration: "native",
			Entry:       "frontend/index.js",
		},
	})

	if err != nil {
		t.Fatalf("failed to register module: %v", err)
	}

	manager := modules.NewManager(registry)
	handler := NewModuleHandler(manager, []modules.ModuleError{
		{
			Directory: "broken",
			Err:       "invalid manifest",
		},
	})

	router := chi.NewRouter()

	router.Get("/api/modules/", handler.List)
	router.Get("/api/modules/errors", handler.Errors)
	router.Post("/api/modules/{id}/activate", handler.Activate)
	router.Post("/api/modules/{id}/disable", handler.Disable)
	router.Post("/api/modules/{id}/fail", handler.Fail)

	return handler, router
}

func performRequest(
	router http.Handler,
	method string,
	path string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, nil)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	return response
}

func TestListModules(t *testing.T) {
	_, router := setupModuleHandler(t)

	response := performRequest(router, http.MethodGet, "/api/modules/")

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}

	var result []*modules.Module

	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	if len(result) != 1 {
		t.Fatalf("expected 1 module, got %d", len(result))
	}

	if result[0].Manifest.ID != "example" {
		t.Errorf("expected module ID example, got %q", result[0].Manifest.ID)
	}
}

func TestListModuleErrors(t *testing.T) {
	_, router := setupModuleHandler(t)

	response := performRequest(router, http.MethodGet, "/api/modules/errors")

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}

	var result []modules.ModuleError

	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	if len(result) != 1 {
		t.Fatalf("expected 1 discovery error, got %d", len(result))
	}

	if result[0].Directory != "broken" {
		t.Errorf("expected directory broken, got %q", result[0].Directory)
	}
}

func TestActivateModule(t *testing.T) {
	_, router := setupModuleHandler(t)

	response := performRequest(
		router,
		http.MethodPost,
		"/api/modules/example/activate",
	)

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected status 204, got %d", response.Code)
	}

	response = performRequest(router, http.MethodGet, "/api/modules/")

	var result []*modules.Module
	json.Unmarshal(response.Body.Bytes(), &result)

	if result[0].Status != modules.StatusActive {
		t.Errorf("expected active status, got %q", result[0].Status)
	}
}

func TestActivateAlreadyActiveModule(t *testing.T) {
	_, router := setupModuleHandler(t)

	performRequest(router, http.MethodPost, "/api/modules/example/activate")

	response := performRequest(
		router,
		http.MethodPost,
		"/api/modules/example/activate",
	)

	if response.Code != http.StatusConflict {
		t.Fatalf("expected status 409, got %d", response.Code)
	}
}

func TestDisableDiscoveredModule(t *testing.T) {
	_, router := setupModuleHandler(t)

	response := performRequest(
		router,
		http.MethodPost,
		"/api/modules/example/disable",
	)

	if response.Code != http.StatusConflict {
		t.Fatalf("expected status 409, got %d", response.Code)
	}
}

func TestDisableActiveModule(t *testing.T) {
	_, router := setupModuleHandler(t)

	performRequest(router, http.MethodPost, "/api/modules/example/activate")

	response := performRequest(
		router,
		http.MethodPost,
		"/api/modules/example/disable",
	)

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected status 204, got %d", response.Code)
	}

	response = performRequest(router, http.MethodGet, "/api/modules/")

	var result []*modules.Module
	json.Unmarshal(response.Body.Bytes(), &result)

	if result[0].Status != modules.StatusDisabled {
		t.Errorf("expected disabled status, got %q", result[0].Status)
	}
}

func TestMissingModule(t *testing.T) {
	_, router := setupModuleHandler(t)

	response := performRequest(
		router,
		http.MethodPost,
		"/api/modules/nonexistent/activate",
	)

	if response.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", response.Code)
	}
}

func TestFailModule(t *testing.T) {
	_, router := setupModuleHandler(t)

	response := performRequest(
		router,
		http.MethodPost,
		"/api/modules/example/fail",
	)

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected status 204, got %d", response.Code)
	}

	response = performRequest(router, http.MethodGet, "/api/modules/")

	var result []*modules.Module
	json.Unmarshal(response.Body.Bytes(), &result)

	if result[0].Status != modules.StatusFailed {
		t.Errorf("expected failed status, got %q", result[0].Status)
	}

	if result[0].Error != "simulated failure" {
		t.Errorf("unexpected error message: %q", result[0].Error)
	}
}

func TestFailMissingModule(t *testing.T) {
	_, router := setupModuleHandler(t)

	response := performRequest(
		router,
		http.MethodPost,
		"/api/modules/nonexistent/fail",
	)

	if response.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", response.Code)
	}
}

func TestWriteModuleError(t *testing.T) {
	tests := []struct {
		name           string
		err            error
		expectedStatus int
	}{
		{
			name:           "module not found",
			err:            modules.ErrModuleNotFound,
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "invalid transition",
			err:            modules.ErrInvalidTransition,
			expectedStatus: http.StatusConflict,
		},
		{
			name:           "invalid failure cause",
			err:            modules.ErrInvalidFailureCause,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "unexpected error",
			err:            errors.New("unexpected"),
			expectedStatus: http.StatusInternalServerError,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()

			writeModuleError(response, test.err)

			if response.Code != test.expectedStatus {
				t.Errorf(
					"expected status %d, got %d",
					test.expectedStatus,
					response.Code,
				)
			}
		})
	}
}
