package modules

import (
	"errors"
	"testing"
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
