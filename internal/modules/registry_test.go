package modules

import (
	"errors"
	"sync"
	"testing"
)

func testManifest(id string) Manifest {
	return Manifest{
		ID:          id,
		Name:        "Test Module",
		Version:     "1.0.0",
		Description: "A test module",
		PlatformApi: "1",
		Backend: BackendManifest{
			Runtime: "wasm",
			Entry:   "backend/module.wasm",
		},
		Frontend: FrontendManifest{
			Integration: "native",
			Entry:       "frontend/index.js",
		},
		Permissions: []string{"storage"},
	}
}

func TestRegister(t *testing.T) {
	registry := NewRegistry()

	err := registry.Register(testManifest("test-module"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	module, exists := registry.Get("test-module")
	if !exists {
		t.Fatal("expected module to exist")
	}

	if module.Status != StatusDiscovered {
		t.Errorf("expected status %q, got %q", StatusDiscovered, module.Status)
	}
}

func TestRegisterDuplicate(t *testing.T) {
	registry := NewRegistry()

	if err := registry.Register(testManifest("test-module")); err != nil {
		t.Fatal(err)
	}

	err := registry.Register(testManifest("test-module"))
	if err == nil {
		t.Fatal("expected duplicate registration to fail")
	}
}

func TestGetMissingModule(t *testing.T) {
	registry := NewRegistry()

	_, exists := registry.Get("missing-module")
	if exists {
		t.Fatal("expected module not to exist")
	}
}

func TestList(t *testing.T) {
	registry := NewRegistry()

	registry.Register(testManifest("module-one"))
	registry.Register(testManifest("module-two"))

	modules := registry.List()

	if len(modules) != 2 {
		t.Fatalf("expected 2 modules, got %d", len(modules))
	}
}

func TestActivate(t *testing.T) {
	registry := NewRegistry()
	registry.Register(testManifest("test-module"))

	err := registry.Activate("test-module")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	module, _ := registry.Get("test-module")

	if module.Status != StatusActive {
		t.Errorf("expected status %q, got %q", StatusActive, module.Status)
	}
}

func TestDisable(t *testing.T) {
	registry := NewRegistry()
	registry.Register(testManifest("test-module"))

	registry.Activate("test-module")

	err := registry.Disable("test-module")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	module, _ := registry.Get("test-module")

	if module.Status != StatusDisabled {
		t.Errorf("expected status %q, got %q", StatusDisabled, module.Status)
	}
}

func TestReactivateDisabledModule(t *testing.T) {
	registry := NewRegistry()
	registry.Register(testManifest("test-module"))

	registry.Activate("test-module")
	registry.Disable("test-module")

	err := registry.Activate("test-module")
	if err != nil {
		t.Fatalf("expected reactivation to work: %v", err)
	}
}

func TestFail(t *testing.T) {
	registry := NewRegistry()
	registry.Register(testManifest("test-module"))

	err := registry.Fail("test-module", errors.New("test failure"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	module, _ := registry.Get("test-module")

	if module.Status != StatusFailed {
		t.Errorf("expected status %q, got %q", StatusFailed, module.Status)
	}

	if module.Error != "test failure" {
		t.Errorf("expected failure message, got %q", module.Error)
	}
}

func TestFailWithNilCause(t *testing.T) {
	registry := NewRegistry()
	registry.Register(testManifest("test-module"))

	err := registry.Fail("test-module", nil)
	if err == nil {
		t.Fatal("expected nil failure cause to be rejected")
	}
}

func TestInvalidStateTransitions(t *testing.T) {
	tests := []struct {
		name string
		run  func(*Registry) error
	}{
		{
			name: "disable discovered module",
			run: func(r *Registry) error {
				return r.Disable("test-module")
			},
		},
		{
			name: "activate active module",
			run: func(r *Registry) error {
				r.Activate("test-module")
				return r.Activate("test-module")
			},
		},
		{
			name: "disable disabled module",
			run: func(r *Registry) error {
				r.Activate("test-module")
				r.Disable("test-module")
				return r.Disable("test-module")
			},
		},
		{
			name: "activate failed module",
			run: func(r *Registry) error {
				r.Fail("test-module", errors.New("failure"))
				return r.Activate("test-module")
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			registry := NewRegistry()
			registry.Register(testManifest("test-module"))

			if err := test.run(registry); err == nil {
				t.Fatal("expected invalid transition to fail")
			}
		})
	}
}

func TestOperationsOnMissingModule(t *testing.T) {
	registry := NewRegistry()

	if err := registry.Activate("missing"); err == nil {
		t.Error("expected Activate to fail")
	}

	if err := registry.Disable("missing"); err == nil {
		t.Error("expected Disable to fail")
	}

	if err := registry.Fail("missing", errors.New("failure")); err == nil {
		t.Error("expected Fail to fail")
	}
}

func TestGetReturnsCopy(t *testing.T) {
	registry := NewRegistry()
	registry.Register(testManifest("test-module"))

	module, _ := registry.Get("test-module")

	module.Status = StatusFailed
	module.Error = "external modification"
	module.Manifest.Name = "Changed name"

	stored, _ := registry.Get("test-module")

	if stored.Status != StatusDiscovered {
		t.Error("Get returned access to internal module status")
	}

	if stored.Error != "" {
		t.Error("Get returned access to internal error field")
	}

	if stored.Manifest.Name != "Test Module" {
		t.Error("Get returned access to internal manifest")
	}
}

func TestListReturnsCopies(t *testing.T) {
	registry := NewRegistry()
	registry.Register(testManifest("test-module"))

	modules := registry.List()
	modules[0].Status = StatusFailed

	stored, _ := registry.Get("test-module")

	if stored.Status != StatusDiscovered {
		t.Error("List returned access to internal module data")
	}
}

func TestManifestPermissionsAreCopied(t *testing.T) {
	registry := NewRegistry()

	manifest := testManifest("test-module")
	registry.Register(manifest)

	manifest.Permissions[0] = "modified"

	stored, _ := registry.Get("test-module")

	if stored.Manifest.Permissions[0] != "storage" {
		t.Error("Register retained the original permissions slice")
	}

	stored.Manifest.Permissions[0] = "external-change"

	storedAgain, _ := registry.Get("test-module")

	if storedAgain.Manifest.Permissions[0] != "storage" {
		t.Error("Get exposed the internal permissions slice")
	}
}

func TestConcurrentRegistryAccess(t *testing.T) {
	registry := NewRegistry()
	registry.Register(testManifest("test-module"))

	var wg sync.WaitGroup

	for i := 0; i < 100; i++ {
		wg.Add(3)

		go func() {
			defer wg.Done()

			registry.Get("test-module")
		}()

		go func() {
			defer wg.Done()

			registry.List()
		}()

		go func() {
			defer wg.Done()

			registry.Activate("test-module")
			registry.Disable("test-module")
		}()
	}

	wg.Wait()
}
