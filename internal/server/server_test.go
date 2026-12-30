package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"polonium.me/devplatform/internal/modules"
)

func setupTestServer(t *testing.T) *Server {
	t.Helper()

	moduleDir := t.TempDir()

	// Create a valid module.
	exampleDir := filepath.Join(moduleDir, "example")
	if err := os.MkdirAll(exampleDir, 0755); err != nil {
		t.Fatal(err)
	}

	backendDir := filepath.Join(exampleDir, "backend")

	if err := os.MkdirAll(backendDir, 0755); err != nil {
		t.Fatalf("failed to create backend directory: %v", err)
	}

	minimalWasm := []byte{
		0x00, 0x61, 0x73, 0x6d,
		0x01, 0x00, 0x00, 0x00,

		0x01, 0x05,
		0x01, 0x60, 0x00, 0x01, 0x7f,

		0x03, 0x02,
		0x01, 0x00,

		0x07, 0x0f,
		0x01,
		0x0b,
		'm', 'o', 'd', 'u', 'l', 'e', '_',
		'i', 'n', 'i', 't',
		0x00, 0x00,

		0x0a, 0x06,
		0x01, 0x04,
		0x00, 0x41, 0x00, 0x0b,
	}

	if err := os.WriteFile(
		filepath.Join(backendDir, "module.wasm"),
		minimalWasm,
		0644,
	); err != nil {
		t.Fatalf("failed to write WASM file: %v", err)
	}

	manifest := `{
		"id": "example",
		"name": "Example Module",
		"version": "1.0.0",
		"description": "Test module",
		"platform_api": "1",
		"backend": {
			"runtime": "wasm",
			"entry": "backend/module.wasm"
		},
		"frontend": {
			"integration": "native",
			"entry": "frontend/index.js"
		},
		"permissions": []
	}`

	err := os.WriteFile(
		filepath.Join(exampleDir, "manifest.json"),
		[]byte(manifest),
		0644,
	)
	if err != nil {
		t.Fatal(err)
	}

	// Create a broken module to test discovery errors.
	brokenDir := filepath.Join(moduleDir, "broken")
	if err := os.MkdirAll(brokenDir, 0755); err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(
		filepath.Join(brokenDir, "manifest.json"),
		[]byte(`{ invalid json }`),
		0644,
	)
	if err != nil {
		t.Fatal(err)
	}

	s, err := New(moduleDir)
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}

	return s
}

func sendRequest(s *Server, method, path string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, nil)
	response := httptest.NewRecorder()

	s.router.ServeHTTP(response, request)

	return response
}

func TestServerHealth(t *testing.T) {
	s := setupTestServer(t)

	response := sendRequest(s, http.MethodGet, "/health")

	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.Code)
	}

	if response.Body.String() != "ok" {
		t.Errorf("expected body 'ok', got %q", response.Body.String())
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("failed to close server: %v", err)
		}
	})
}

func TestServerListModules(t *testing.T) {
	s := setupTestServer(t)

	response := sendRequest(s, http.MethodGet, "/api/modules/")

	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.Code)
	}

	var result []*modules.Module

	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	if len(result) != 1 {
		t.Fatalf("expected 1 discovered module, got %d", len(result))
	}

	if result[0].Manifest.ID != "example" {
		t.Errorf("expected example module, got %q", result[0].Manifest.ID)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("failed to close server: %v", err)
		}
	})
}

func TestServerModuleErrors(t *testing.T) {
	s := setupTestServer(t)

	response := sendRequest(s, http.MethodGet, "/api/modules/errors")

	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.Code)
	}

	var result []modules.ModuleError

	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	if len(result) != 1 {
		t.Fatalf("expected 1 discovery error, got %d", len(result))
	}

	if result[0].Directory != "broken" {
		t.Errorf("expected broken directory, got %q", result[0].Directory)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("failed to close server: %v", err)
		}
	})
}

func TestServerModuleLifecycle(t *testing.T) {
	s := setupTestServer(t)

	tests := []struct {
		name           string
		method         string
		path           string
		expectedStatus int
	}{
		{
			name:           "activate module",
			method:         http.MethodPost,
			path:           "/api/modules/example/activate",
			expectedStatus: http.StatusNoContent,
		},
		{
			name:           "activate already active module",
			method:         http.MethodPost,
			path:           "/api/modules/example/activate",
			expectedStatus: http.StatusConflict,
		},
		{
			name:           "disable active module",
			method:         http.MethodPost,
			path:           "/api/modules/example/disable",
			expectedStatus: http.StatusNoContent,
		},
		{
			name:           "disable already disabled module",
			method:         http.MethodPost,
			path:           "/api/modules/example/disable",
			expectedStatus: http.StatusConflict,
		},
		{
			name:           "activate nonexistent module",
			method:         http.MethodPost,
			path:           "/api/modules/nonexistent/activate",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "simulate module failure",
			method:         http.MethodPost,
			path:           "/api/modules/example/fail",
			expectedStatus: http.StatusNoContent,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := sendRequest(s, test.method, test.path)

			if response.Code != test.expectedStatus {
				t.Errorf(
					"expected status %d, got %d",
					test.expectedStatus,
					response.Code,
				)
			}
		})
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("failed to close server: %v", err)
		}
	})
}

func TestServerUnknownRoute(t *testing.T) {
	s := setupTestServer(t)

	response := sendRequest(s, http.MethodGet, "/does-not-exist")

	if response.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", response.Code)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("failed to close server: %v", err)
		}
	})
}

func TestServerWrongMethod(t *testing.T) {
	s := setupTestServer(t)

	response := sendRequest(s, http.MethodGet, "/api/modules/example/activate")

	if response.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", response.Code)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("failed to close server: %v", err)
		}
	})
}
