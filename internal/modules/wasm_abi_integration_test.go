package modules

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestRustWASMHandleRequest(t *testing.T) {
	moduleDir, err := filepath.Abs(filepath.Join(
		"..", "..", "modules", "example",
	))
	if err != nil {
		t.Fatal(err)
	}

	runtime := NewWazeroRuntime()
	t.Cleanup(func() {
		_ = runtime.Close()
	})

	module := &Module{
		Manifest: Manifest{
			ID:        "example",
			Directory: moduleDir,
			Backend: BackendManifest{
				Runtime: "wasm",
				Entry:   "backend.wasm",
			},
		},
	}

	if err := runtime.Load(module); err != nil {
		t.Fatalf("failed to load Rust WASM module: %v", err)
	}

	tests := []struct {
		name         string
		request      string
		expectedBody string
	}{
		{
			name: "hello endpoint",
			request: `{
				"method": "GET",
				"path": "/hello",
				"query": {},
				"headers": {},
				"body": ""
			}`,
			expectedBody: `{"message":"Rust works!!!"}`,
		},
		{
			name: "query parameters",
			request: `{
				"method": "GET",
				"path": "/query",
				"query": {
					"page": ["2"],
					"tag": ["go", "rust"]
				},
				"headers": {},
				"body": ""
			}`,
			expectedBody: `{"page":"2","tags":["go","rust"]}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response, err := runtime.HandleRequest(
				"example",
				[]byte(test.request),
			)
			if err != nil {
				t.Fatalf("WASM request failed: %v", err)
			}

			var result struct {
				Status  int                 `json:"status"`
				Headers map[string][]string `json:"headers"`
				Body    string              `json:"body"`
			}

			if err := json.Unmarshal(response, &result); err != nil {
				t.Fatalf("invalid response JSON: %v", err)
			}

			if result.Status != 200 {
				t.Fatalf("expected status 200, got %d", result.Status)
			}

			if result.Body != test.expectedBody {
				t.Fatalf(
					"unexpected response body:\nexpected: %s\nactual:   %s",
					test.expectedBody,
					result.Body,
				)
			}

			if values := result.Headers["Content-Type"]; len(values) == 0 ||
				values[0] != "application/json" {
				t.Fatalf("unexpected Content-Type: %v", result.Headers)
			}
		})
	}
}
