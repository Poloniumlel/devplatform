package modules

import (
	"errors"
	"fmt"
	"sync"
)

type Manager struct {
	mu       sync.RWMutex
	registry *Registry
	runtime  Runtime
}

func NewManager(registry *Registry, runtimes ...Runtime) *Manager {
	var runtime Runtime = &NoopRuntime{}

	if len(runtimes) > 0 && runtimes[0] != nil {
		runtime = runtimes[0]
	}

	return &Manager{
		registry: registry,
		runtime:  runtime,
	}
}

func (m *Manager) List() []*Module {
	return m.registry.List()
}

func (m *Manager) Get(id string) (*Module, bool) {
	return m.registry.Get(id)
}

func (m *Manager) Activate(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	module, exists := m.registry.Get(id)
	if !exists {
		return ErrModuleNotFound
	}
	if module.Status != StatusDiscovered && module.Status != StatusDisabled {
		return fmt.Errorf(
			"%w: cannot activate %q from status %q",
			ErrInvalidTransition,
			id,
			module.Status,
		)
	}

	if err := m.runtime.Load(module); err != nil {
		return err
	}

	if err := m.registry.Activate(id); err != nil {
		// If activation fails, release the runtime resources.
		_ = m.runtime.Unload(id)
		return err
	}

	return nil
}

func (m *Manager) Disable(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	module, exists := m.registry.Get(id)
	if !exists {
		return ErrModuleNotFound
	}
	if module.Status != StatusActive {
		return fmt.Errorf(
			"%w: cannot disable %q from status %q",
			ErrInvalidTransition,
			id,
			module.Status,
		)
	}

	if err := m.runtime.Unload(id); err != nil {
		return err
	}

	if err := m.registry.Disable(id); err != nil {
		// Restore the runtime if the registry transition fails.
		_ = m.runtime.Load(module)
		return err
	}

	return nil
}

func (m *Manager) Fail(id string, cause error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.registry.Fail(id, cause)
}

var (
	ErrModuleNotActive    = errors.New("module is not active")
	ErrRequestUnsupported = errors.New("runtime does not support requests")
)

func (m *Manager) HandleRequest(moduleID string, request []byte) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	module, exists := m.registry.Get(moduleID)
	if !exists {
		return nil, ErrModuleNotFound
	}

	if module.Status != StatusActive {
		return nil, fmt.Errorf(
			"%w: %q is currently %q",
			ErrModuleNotActive,
			moduleID,
			module.Status,
		)
	}

	runtime, ok := m.runtime.(RequestRuntime)
	if !ok {
		return nil, ErrRequestUnsupported
	}

	return runtime.HandleRequest(moduleID, request)
}
