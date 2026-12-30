package modules

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

type WazeroRuntime struct {
	mu             sync.RWMutex
	ctx            context.Context
	runtime        wazero.Runtime
	compiled       map[string]wazero.CompiledModule
	instances      map[string]api.Module
	routes         map[string][]RegisteredRoute
	executionLocks map[string]*sync.Mutex
}

func NewWazeroRuntime() *WazeroRuntime {
	ctx := context.Background()

	runtime := wazero.NewRuntimeWithConfig(
		ctx,
		wazero.NewRuntimeConfig().WithCloseOnContextDone(true),
	)

	return &WazeroRuntime{
		ctx:            ctx,
		runtime:        runtime,
		compiled:       make(map[string]wazero.CompiledModule),
		instances:      make(map[string]api.Module),
		routes:         make(map[string][]RegisteredRoute),
		executionLocks: make(map[string]*sync.Mutex),
	}
}

func (r *WazeroRuntime) Load(module *Module) error {
	if module == nil {
		return fmt.Errorf("cannot load a nil module")
	}

	id := module.Manifest.ID

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.instances[id]; exists {
		return fmt.Errorf("module %q is already instantiated", id)
	}

	if _, exists := r.compiled[id]; exists {
		return fmt.Errorf("module %q is already compiled", id)
	}

	moduleDirectory, err := filepath.Abs(module.Manifest.Directory)
	if err != nil {
		return fmt.Errorf("resolve module directory: %w", err)
	}

	entry := module.Manifest.Backend.Entry
	if entry == "" || filepath.IsAbs(entry) {
		return fmt.Errorf("invalid WASM entry path %q", entry)
	}

	wasmPath := filepath.Join(moduleDirectory, filepath.Clean(entry))

	relativePath, err := filepath.Rel(moduleDirectory, wasmPath)
	if err != nil {
		return fmt.Errorf("resolve WASM entry path: %w", err)
	}

	if relativePath == ".." ||
		strings.HasPrefix(relativePath, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("WASM entry path escapes module directory")
	}

	info, err := os.Stat(wasmPath)
	if err != nil {
		return fmt.Errorf("find WASM file: %w", err)
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("WASM entry is not a regular file")
	}

	wasmBytes, err := os.ReadFile(wasmPath)
	if err != nil {
		return fmt.Errorf("read WASM file: %w", err)
	}

	compiled, err := r.runtime.CompileModule(r.ctx, wasmBytes)
	if err != nil {
		return fmt.Errorf("compile WASM module %q: %w", id, err)
	}

	instance, err := r.runtime.InstantiateModule(
		r.ctx,
		compiled,
		wazero.NewModuleConfig().WithName(id),
	)
	if err != nil {
		_ = compiled.Close(r.ctx)
		return fmt.Errorf("instantiate WASM module %q: %w", id, err)
	}

	// Find the module initialization function.
	init := instance.ExportedFunction(WASMInitExport)
	if init == nil {
		_ = instance.Close(r.ctx)
		_ = compiled.Close(r.ctx)

		return fmt.Errorf(
			"module %q does not export %q",
			id,
			WASMInitExport,
		)
	}

	// Initialize the module.
	result, err := init.Call(r.ctx)
	if err != nil {
		_ = instance.Close(r.ctx)
		_ = compiled.Close(r.ctx)

		return fmt.Errorf("initialize WASM module %q: %w", id, err)
	}

	// The initialization function must return exactly one value.
	if len(result) != 1 {
		_ = instance.Close(r.ctx)
		_ = compiled.Close(r.ctx)

		return fmt.Errorf(
			"module %q initialization returned an unexpected number of values",
			id,
		)
	}

	// Zero means successful initialization.
	if result[0] != 0 {
		_ = instance.Close(r.ctx)
		_ = compiled.Close(r.ctx)

		return fmt.Errorf(
			"module %q initialization failed with code %d",
			id,
			result[0],
		)
	}

	// Retrieve the routes registered by the module.
	registeredRoutes, err := readWasmRoutes(instance)
	if err != nil {
		_ = instance.Close(r.ctx)
		_ = compiled.Close(r.ctx)

		return fmt.Errorf(
			"retrieve routes from module %q: %w",
			id,
			err,
		)
	}

	// Only store the module after successful initialization
	// and route discovery.
	r.compiled[id] = compiled
	r.instances[id] = instance
	r.routes[id] = registeredRoutes
	r.executionLocks[id] = &sync.Mutex{}

	return nil
}

func (r *WazeroRuntime) Unload(moduleID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	instance, exists := r.instances[moduleID]
	if !exists {
		return fmt.Errorf("module %q is not instantiated", moduleID)
	}

	if err := instance.Close(r.ctx); err != nil {
		return fmt.Errorf("close WASM instance %q: %w", moduleID, err)
	}

	delete(r.instances, moduleID)

	compiled, exists := r.compiled[moduleID]
	if !exists {
		return nil
	}

	if err := compiled.Close(r.ctx); err != nil {
		return fmt.Errorf("close compiled module %q: %w", moduleID, err)
	}

	delete(r.compiled, moduleID)
	delete(r.routes, moduleID)
	delete(r.executionLocks, moduleID)

	return nil
}

func (r *WazeroRuntime) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.runtime.Close(r.ctx); err != nil {
		return fmt.Errorf("close WASM runtime: %w", err)
	}

	clear(r.instances)
	clear(r.compiled)
	clear(r.routes)
	clear(r.executionLocks)

	return nil
}

func (r *WazeroRuntime) Routes(moduleID string) []RegisteredRoute {
	r.mu.RLock()
	defer r.mu.RUnlock()

	routes := r.routes[moduleID]

	return append([]RegisteredRoute(nil), routes...)
}
