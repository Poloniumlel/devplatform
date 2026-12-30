package modules

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestRustWASMHandleRequest(t *testing.T) {
	// Locate the example module.
	moduleDir, err := filepath.Abs(filepath.Join(
		"..", "..", "modules", "example",
	))
	if err != nil {
		t.Fatal(err)
	}

	// Create the actual WASM runtime.
	runtime := NewWazeroRuntime()
	t.Cleanup(func() {
		_ = runtime.Close()
	})

	// Describe the module to the runtime.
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

	// Compile and instantiate the WASM module.
	if err := runtime.Load(module); err != nil {
		t.Fatalf("failed to load Rust WASM module: %v", err)
	}

	// Send a JSON request to the WASM module.
	request := []byte(`{
		"method": "GET",
		"path": "/hello",
		"headers": {},
		"body": "test"
	}`)

	response, err := runtime.HandleRequest("example", request)
	if err != nil {
		t.Fatalf("WASM request failed: %v", err)
	}

	// Decode the HTTP response returned by Rust.
	var result struct {
		Status  int                 `json:"status"`
		Headers map[string][]string `json:"headers"`
		Body    string              `json:"body"`
	}

	if err := json.Unmarshal(response, &result); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}

	// Verify the response.
	if result.Status != 200 {
		t.Fatalf("expected status 200, got %d", result.Status)
	}

	if result.Body != `{"message":"Hello from Rust WASM!"}` {
		t.Fatalf("unexpected response body: %s", result.Body)
	}

	if result.Headers["Content-Type"][0] != "application/json" {
		t.Fatalf("unexpected Content-Type: %v", result.Headers)
	}
}
