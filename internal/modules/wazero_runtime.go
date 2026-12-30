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
	mu        sync.Mutex
	ctx       context.Context
	runtime   wazero.Runtime
	compiled  map[string]wazero.CompiledModule
	instances map[string]api.Module
}

func NewWazeroRuntime() *WazeroRuntime {
	ctx := context.Background()

	runtime := wazero.NewRuntimeWithConfig(
		ctx,
		wazero.NewRuntimeConfig().WithCloseOnContextDone(true),
	)

	return &WazeroRuntime{
		ctx:       ctx,
		runtime:   runtime,
		compiled:  make(map[string]wazero.CompiledModule),
		instances: make(map[string]api.Module),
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

	r.compiled[id] = compiled
	r.instances[id] = instance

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

	return nil
}
