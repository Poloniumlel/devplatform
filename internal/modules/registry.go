package modules

import (
	"errors"
	"fmt"
	"sync"
)

var (
	ErrModuleNotFound      = errors.New("module not found")
	ErrModuleAlreadyExists = errors.New("module already registered")
	ErrInvalidTransition   = errors.New("invalid module state transition")
	ErrInvalidFailureCause = errors.New("failure cause cannot be nil")
)

type ModuleStatus string

const (
	StatusDiscovered ModuleStatus = "discovered"
	StatusActive     ModuleStatus = "active"
	StatusFailed     ModuleStatus = "failed"
	StatusDisabled   ModuleStatus = "disabled"
)

type Module struct {
	Manifest Manifest     `json:"manifest"`
	Status   ModuleStatus `json:"status"`
	Error    string       `json:"error,omitempty"`
}

type Registry struct {
	mu      sync.RWMutex
	modules map[string]*Module
}

func NewRegistry() *Registry {
	return &Registry{
		modules: make(map[string]*Module),
	}
}

func cloneModule(module *Module) *Module {
	if module == nil {
		return nil
	}

	copy := *module
	copy.Manifest.Permissions = append([]string(nil), module.Manifest.Permissions...)

	return &copy
}

func (r *Registry) Register(manifest Manifest) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.modules[manifest.ID]; exists {
		return fmt.Errorf("%w: %q", ErrModuleAlreadyExists, manifest.ID)
	}

	module := &Module{
		Manifest: manifest,
		Status:   StatusDiscovered,
	}

	module.Manifest.Permissions = append([]string(nil), manifest.Permissions...)
	r.modules[manifest.ID] = module

	return nil
}

func (r *Registry) Get(id string) (*Module, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	module, exists := r.modules[id]
	if !exists {
		return nil, false
	}

	return cloneModule(module), true
}

func (r *Registry) List() []*Module {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*Module, 0, len(r.modules))

	for _, module := range r.modules {
		result = append(result, cloneModule(module))
	}

	return result
}

func (r *Registry) Activate(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	module, exists := r.modules[id]
	if !exists {
		return fmt.Errorf("%w: %q", ErrModuleNotFound, id)
	}

	if module.Status != StatusDiscovered && module.Status != StatusDisabled {
		return fmt.Errorf(
			"%w: cannot activate %q from status %q",
			ErrInvalidTransition,
			id,
			module.Status,
		)
	}

	module.Status = StatusActive
	module.Error = ""

	return nil
}

func (r *Registry) Disable(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	module, exists := r.modules[id]
	if !exists {
		return fmt.Errorf("%w: %q", ErrModuleNotFound, id)
	}

	if module.Status != StatusActive {
		return fmt.Errorf(
			"%w: cannot disable %q from status %q",
			ErrInvalidTransition,
			id,
			module.Status,
		)
	}

	module.Status = StatusDisabled

	return nil
}

func (r *Registry) Fail(id string, cause error) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	module, exists := r.modules[id]
	if !exists {
		return fmt.Errorf("%w: %q", ErrModuleNotFound, id)
	}

	if cause == nil {
		return ErrInvalidFailureCause
	}

	if module.Status == StatusFailed {
		return ErrInvalidTransition
	}

	module.Status = StatusFailed
	module.Error = cause.Error()

	return nil
}
