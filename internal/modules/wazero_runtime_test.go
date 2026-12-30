package modules

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var minimalWasm = []byte{
	// WASM header
	0x00, 0x61, 0x73, 0x6d,
	0x01, 0x00, 0x00, 0x00,

	// Type section: () -> i32
	0x01, 0x05,
	0x01, 0x60, 0x00, 0x01, 0x7f,

	// Function section
	0x03, 0x02,
	0x01, 0x00,

	// Export section: module_init
	0x07, 0x0f,
	0x01,
	0x0b,
	'm', 'o', 'd', 'u', 'l', 'e', '_',
	'i', 'n', 'i', 't',
	0x00, 0x00,

	// Code section: return 0
	0x0a, 0x06,
	0x01, 0x04,
	0x00, 0x41, 0x00, 0x0b,
}

func setupWazeroTest(t *testing.T) (*WazeroRuntime, *Module) {
	t.Helper()

	directory := t.TempDir()

	if err := os.WriteFile(
		filepath.Join(directory, "module.wasm"),
		minimalWasm,
		0644,
	); err != nil {
		t.Fatal(err)
	}

	runtime := NewWazeroRuntime()

	module := &Module{
		Manifest: Manifest{
			ID:        "example",
			Directory: directory,
			Backend: BackendManifest{
				Runtime: "wasm",
				Entry:   "module.wasm",
			},
		},
		Status: StatusDiscovered,
	}

	t.Cleanup(func() {
		if err := runtime.Close(); err != nil {
			t.Errorf("failed to close runtime: %v", err)
		}
	})

	return runtime, module
}

func TestWazeroLoad(t *testing.T) {
	runtime, module := setupWazeroTest(t)

	if err := runtime.Load(module); err != nil {
		t.Fatalf("failed to load module: %v", err)
	}

	if _, exists := runtime.compiled["example"]; !exists {
		t.Fatal("expected module to be compiled")
	}
	if _, exists := runtime.instances["example"]; !exists {
		t.Fatal("expected module to be instantiated")
	}
}

func TestWazeroLoadDuplicate(t *testing.T) {
	runtime, module := setupWazeroTest(t)

	if err := runtime.Load(module); err != nil {
		t.Fatal(err)
	}

	err := runtime.Load(module)
	if err == nil {
		t.Fatal("expected duplicate load to fail")
	}
}

func TestWazeroLoadInvalidWasm(t *testing.T) {
	runtime, module := setupWazeroTest(t)

	path := filepath.Join(module.Manifest.Directory, "module.wasm")

	if err := os.WriteFile(path, []byte("not wasm"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := runtime.Load(module); err == nil {
		t.Fatal("expected invalid WASM to fail")
	}
}

func TestWazeroLoadMissingFile(t *testing.T) {
	runtime, module := setupWazeroTest(t)

	module.Manifest.Backend.Entry = "missing.wasm"

	if err := runtime.Load(module); err == nil {
		t.Fatal("expected missing file to fail")
	}
}

func TestWazeroLoadPathTraversal(t *testing.T) {
	runtime, module := setupWazeroTest(t)

	module.Manifest.Backend.Entry = "../outside.wasm"

	err := runtime.Load(module)
	if err == nil {
		t.Fatal("expected path traversal to fail")
	}

	if !strings.Contains(err.Error(), "escapes module directory") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWazeroUnload(t *testing.T) {
	runtime, module := setupWazeroTest(t)

	if err := runtime.Load(module); err != nil {
		t.Fatal(err)
	}

	if err := runtime.Unload("example"); err != nil {
		t.Fatalf("failed to unload module: %v", err)
	}

	if _, exists := runtime.compiled["example"]; exists {
		t.Fatal("expected module to be removed from compiled map")
	}
	if _, exists := runtime.instances["example"]; exists {
		t.Fatal("expected module instance to be removed")
	}
}

func TestWazeroUnloadMissing(t *testing.T) {
	runtime, _ := setupWazeroTest(t)

	if err := runtime.Unload("nonexistent"); err == nil {
		t.Fatal("expected unloading missing module to fail")
	}
}
func TestWazeroLoadNilModule(t *testing.T) {
	runtime := NewWazeroRuntime()
	defer runtime.Close()

	if err := runtime.Load(nil); err == nil {
		t.Fatal("expected loading nil module to fail")
	}
}

func TestHandleRequestModuleNotRunning(t *testing.T) {
	runtime, _ := setupWazeroTest(t)

	_, err := runtime.HandleRequest("example", []byte(`{}`))
	if err == nil {
		t.Fatal("expected request to a non-running module to fail")
	}
}

func TestHandleRequestInvalidJSON(t *testing.T) {
	runtime, _ := setupWazeroTest(t)

	_, err := runtime.HandleRequest("example", []byte(`not json`))
	if err == nil {
		t.Fatal("expected invalid JSON to fail")
	}
}

func TestHandleRequestOversizedRequest(t *testing.T) {
	runtime, _ := setupWazeroTest(t)

	request := make([]byte, WASMMaxMessageSize+1)

	_, err := runtime.HandleRequest("example", request)
	if err == nil {
		t.Fatal("expected oversized request to fail")
	}
}

func TestHandleRequestMissingMemory(t *testing.T) {
	runtime, module := setupWazeroTest(t)

	if err := runtime.Load(module); err != nil {
		t.Fatal(err)
	}

	_, err := runtime.HandleRequest("example", []byte(`{}`))
	if err == nil {
		t.Fatal("expected module without exported memory to fail")
	}
}

func TestWazeroRuntimeLoadsRegisteredRoutes(t *testing.T) {
	moduleDir, err := filepath.Abs(
		filepath.Join("..", "..", "modules", "example"),
	)
	if err != nil {
		t.Fatal(err)
	}

	manifest, err := LoadManifest(
		filepath.Join(moduleDir, "manifest.json"),
	)
	if err != nil {
		t.Fatal(err)
	}

	manifest.Directory = moduleDir

	registry := NewRegistry()

	if err := registry.Register(*manifest); err != nil {
		t.Fatal(err)
	}

	runtime := NewWazeroRuntime()
	defer runtime.Close()

	manager := NewManager(registry, runtime)

	if err := manager.Activate("example"); err != nil {
		t.Fatalf("failed to activate module: %v", err)
	}

	routes := runtime.Routes("example")

	if len(routes) != 2 {
		t.Fatalf("expected 2 route, got %d: %+v", len(routes), routes)
	}

	if routes[0].Method != "GET" {
		t.Errorf("expected GET, got %s", routes[0].Method)
	}

	if routes[0].Path != "/hello" {
		t.Errorf("expected /hello, got %s", routes[0].Path)
	}
}

func TestWazeroRuntimeAllowsDifferentModulesConcurrently(t *testing.T) {
	runtime := NewWazeroRuntime()
	defer runtime.Close()

	firstStarted := make(chan struct{})
	secondStarted := make(chan struct{})

	release := make(chan struct{})

	var wg sync.WaitGroup

	runRequest := func(moduleID string, started chan struct{}) {
		defer wg.Done()

		// Each module gets its own execution lock.
		runtime.mu.Lock()
		lock := runtime.executionLocks[moduleID]
		runtime.mu.Unlock()

		if lock == nil {
			t.Errorf("missing execution lock for module %q", moduleID)
			return
		}

		lock.Lock()
		defer lock.Unlock()

		close(started)
		<-release
	}

	// Register two independent execution locks.
	runtime.mu.Lock()
	runtime.executionLocks["module-a"] = &sync.Mutex{}
	runtime.executionLocks["module-b"] = &sync.Mutex{}
	runtime.mu.Unlock()

	wg.Add(2)

	go runRequest("module-a", firstStarted)
	go runRequest("module-b", secondStarted)

	// Both should start before either is released.
	select {
	case <-firstStarted:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("first module did not start")
	}

	select {
	case <-secondStarted:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("second module was blocked by the first")
	}

	close(release)
	wg.Wait()
}
