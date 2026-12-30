package modules

import (
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeRuntime struct {
	loaded    []string
	unloaded  []string
	loadErr   error
	unloadErr error
}

func (r *fakeRuntime) Load(module *Module) error {
	if r.loadErr != nil {
		return r.loadErr
	}

	r.loaded = append(r.loaded, module.Manifest.ID)
	return nil
}

func (r *fakeRuntime) Unload(id string) error {
	if r.unloadErr != nil {
		return r.unloadErr
	}

	r.unloaded = append(r.unloaded, id)
	return nil
}

func setupManagerTest(t *testing.T, runtime Runtime) *Manager {
	t.Helper()

	registry := NewRegistry()

	err := registry.Register(testManifest("example"))
	if err != nil {
		t.Fatalf("failed to register module: %v", err)
	}

	return NewManager(registry, runtime)
}

func TestManagerActivateLoadsRuntime(t *testing.T) {
	runtime := &fakeRuntime{}
	manager := setupManagerTest(t, runtime)

	if err := manager.Activate("example"); err != nil {
		t.Fatalf("activation failed: %v", err)
	}

	if len(runtime.loaded) != 1 || runtime.loaded[0] != "example" {
		t.Fatalf("expected runtime to load example, got %v", runtime.loaded)
	}
}

func TestManagerDisableUnloadsRuntime(t *testing.T) {
	runtime := &fakeRuntime{}
	manager := setupManagerTest(t, runtime)

	if err := manager.Activate("example"); err != nil {
		t.Fatal(err)
	}

	if err := manager.Disable("example"); err != nil {
		t.Fatalf("disable failed: %v", err)
	}

	if len(runtime.unloaded) != 1 || runtime.unloaded[0] != "example" {
		t.Fatalf("expected runtime to unload example, got %v", runtime.unloaded)
	}
}

func TestManagerActivateRuntimeFailure(t *testing.T) {
	runtime := &fakeRuntime{
		loadErr: errors.New("runtime unavailable"),
	}
	manager := setupManagerTest(t, runtime)

	err := manager.Activate("example")
	if err == nil {
		t.Fatal("expected activation to fail")
	}

	module, _ := manager.Get("example")
	if module.Status != StatusDiscovered {
		t.Errorf("expected discovered status, got %q", module.Status)
	}
}

func TestManagerDisableRuntimeFailure(t *testing.T) {
	runtime := &fakeRuntime{
		unloadErr: errors.New("runtime unavailable"),
	}
	manager := setupManagerTest(t, runtime)

	// Activate first using a runtime that works.
	runtime.unloadErr = nil

	if err := manager.Activate("example"); err != nil {
		t.Fatal(err)
	}

	runtime.unloadErr = errors.New("unload failed")

	if err := manager.Disable("example"); err == nil {
		t.Fatal("expected disable to fail")
	}

	module, _ := manager.Get("example")
	if module.Status != StatusActive {
		t.Errorf("expected active status, got %q", module.Status)
	}
}

func TestManagerDoesNotLoadAlreadyActiveModule(t *testing.T) {
	runtime := &fakeRuntime{}
	manager := setupManagerTest(t, runtime)

	if err := manager.Activate("example"); err != nil {
		t.Fatal(err)
	}

	err := manager.Activate("example")
	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected invalid transition, got %v", err)
	}

	if len(runtime.loaded) != 1 {
		t.Errorf("expected exactly one load, got %d", len(runtime.loaded))
	}
}

func TestManagerConcurrentActivate(t *testing.T) {
	runtime := &fakeRuntime{}
	manager := setupManagerTest(t, runtime)

	const goroutines = 10

	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0

	start := make(chan struct{})

	for i := 0; i < goroutines; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()
			<-start

			err := manager.Activate("example")

			if err == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}

	close(start)
	wg.Wait()

	if successes != 1 {
		t.Fatalf("expected 1 successful activation, got %d", successes)
	}

	if len(runtime.loaded) != 1 {
		t.Fatalf("expected runtime to load once, got %d loads", len(runtime.loaded))
	}
}

func TestManagerConcurrentDisable(t *testing.T) {
	runtime := &fakeRuntime{}
	manager := setupManagerTest(t, runtime)

	if err := manager.Activate("example"); err != nil {
		t.Fatalf("failed to activate module: %v", err)
	}

	const goroutines = 10

	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0

	start := make(chan struct{})

	for i := 0; i < goroutines; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()
			<-start

			err := manager.Disable("example")

			if err == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}

	close(start)
	wg.Wait()

	if successes != 1 {
		t.Fatalf("expected 1 successful deactivation, got %d", successes)
	}

	if len(runtime.unloaded) != 1 {
		t.Fatalf("expected runtime to unload once, got %d unloads", len(runtime.unloaded))
	}
}

func TestManagerConcurrentFail(t *testing.T) {
	runtime := &fakeRuntime{}
	manager := setupManagerTest(t, runtime)

	const goroutines = 10

	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0

	start := make(chan struct{})

	for i := 0; i < goroutines; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()
			<-start

			err := manager.Fail("example", errors.New("test failure"))

			if err == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}

	close(start)
	wg.Wait()

	if successes != 1 {
		t.Fatalf("expected 1 successful failure transition, got %d", successes)
	}
}

type blockingRuntime struct {
	requestStarted chan struct{}
	releaseRequest chan struct{}
}

func newBlockingRuntime() *blockingRuntime {
	return &blockingRuntime{
		requestStarted: make(chan struct{}),
		releaseRequest: make(chan struct{}),
	}
}

func (r *blockingRuntime) Load(_ *Module) error {
	return nil
}

func (r *blockingRuntime) Unload(_ string) error {
	return nil
}

func (r *blockingRuntime) HandleRequest(_ string, _ []byte) ([]byte, error) {
	close(r.requestStarted)
	<-r.releaseRequest

	return []byte(`{"status":"finished"}`), nil
}

func TestManagerDisableWaitsForActiveRequest(t *testing.T) {
	runtime := newBlockingRuntime()
	manager := setupManagerTest(t, runtime)

	if err := manager.Activate("example"); err != nil {
		t.Fatalf("failed to activate module: %v", err)
	}

	requestDone := make(chan error, 1)

	go func() {
		_, err := manager.HandleRequest("example", []byte(`{}`))
		requestDone <- err
	}()

	// Wait until the request is executing.
	<-runtime.requestStarted

	disableDone := make(chan error, 1)

	go func() {
		disableDone <- manager.Disable("example")
	}()

	// Disable should still be waiting for the request.
	select {
	case err := <-disableDone:
		t.Fatalf("disable finished before request: %v", err)
	case <-time.After(100 * time.Millisecond):
		// Expected: Disable is waiting.
	}

	// Allow the request to finish.
	close(runtime.releaseRequest)

	if err := <-requestDone; err != nil {
		t.Fatalf("request failed: %v", err)
	}

	if err := <-disableDone; err != nil {
		t.Fatalf("disable failed: %v", err)
	}

	module, exists := manager.Get("example")
	if !exists {
		t.Fatal("module disappeared from registry")
	}

	if module.Status != StatusDisabled {
		t.Fatalf("expected module status %q, got %q", StatusDisabled, module.Status)
	}
}
