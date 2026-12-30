package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestServerDispatchToRustWASM(t *testing.T) {
	// Locate the real Rust WASM module.
	moduleDir, err := filepath.Abs(
		filepath.Join("..", "..", "modules"),
	)
	if err != nil {
		t.Fatal(err)
	}

	// Create the real server and runtime.
	s, err := New(moduleDir)
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}

	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("failed to close server: %v", err)
		}
	})

	// Activate the example module.
	if err := s.manager.Activate("example"); err != nil {
		t.Fatalf("failed to activate module: %v", err)
	}

	// Send an HTTP request through the actual Go server.
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/example/hello",
		nil,
	)

	request.Header.Set("Accept", "application/json")

	response := httptest.NewRecorder()

	s.ServeHTTP(response, request)

	// Verify the HTTP response.
	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status 200, got %d: %s",
			response.Code,
			response.Body.String(),
		)
	}

	expectedBody := `{"message":"Rust works!!!"}`

	if response.Body.String() != expectedBody {
		t.Fatalf(
			"unexpected response body: %s",
			response.Body.String(),
		)
	}

	if contentType := response.Header().Get("Content-Type"); contentType != "application/json" {
		t.Fatalf(
			"expected application/json, got %q",
			contentType,
		)
	}
	// An unregistered path should return 404.
	missingRequest := httptest.NewRequest(
		http.MethodGet,
		"/api/example/missing",
		nil,
	)

	missingResponse := httptest.NewRecorder()
	s.ServeHTTP(missingResponse, missingRequest)

	if missingResponse.Code != http.StatusNotFound {
		t.Errorf(
			"expected 404 for missing route, got %d",
			missingResponse.Code,
		)
	}

	// A registered path with the wrong method should return 405.
	wrongMethodRequest := httptest.NewRequest(
		http.MethodPost,
		"/api/example/hello",
		nil,
	)

	wrongMethodResponse := httptest.NewRecorder()
	s.ServeHTTP(wrongMethodResponse, wrongMethodRequest)

	if wrongMethodResponse.Code != http.StatusMethodNotAllowed {
		t.Errorf(
			"expected 405 for wrong method, got %d",
			wrongMethodResponse.Code,
		)
	}
}
