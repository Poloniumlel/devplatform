package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tetratelabs/wazero/api"
)

const (
	WASMAllocExport         = "alloc"
	WASMDeallocExport       = "dealloc"
	WASMInitExport          = "module_init"
	WASMGetRoutesExport     = "get_routes"
	WASMHandleRequestExport = "handle_request"
	WASMMaxMessageSize      = 1024 * 1024 // 1 MiB
)

type RegisteredRoute struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

func (r *WazeroRuntime) HandleRequest(moduleID string, request []byte) ([]byte, error) {
	if !json.Valid(request) {
		return nil, fmt.Errorf("request is not valid JSON")
	}

	if len(request) > WASMMaxMessageSize {
		return nil, fmt.Errorf("request exceeds maximum size")
	}

	// Retrieve the instance and its execution lock.
	r.mu.Lock()

	instance, exists := r.instances[moduleID]
	executionLock := r.executionLocks[moduleID]

	r.mu.Unlock()

	if !exists || executionLock == nil {
		return nil, fmt.Errorf("module %q is not running", moduleID)
	}

	// Only serialize requests belonging to this module.
	executionLock.Lock()
	defer executionLock.Unlock()

	memory := instance.Memory()
	if memory == nil {
		return nil, fmt.Errorf("module %q does not export memory", moduleID)
	}

	alloc := instance.ExportedFunction(WASMAllocExport)
	if alloc == nil {
		return nil, fmt.Errorf("module %q does not export %q", moduleID, WASMAllocExport)
	}

	handleRequest := instance.ExportedFunction(WASMHandleRequestExport)
	if handleRequest == nil {
		return nil, fmt.Errorf("module %q does not export %q", moduleID, WASMHandleRequestExport)
	}

	dealloc := instance.ExportedFunction(WASMDeallocExport)
	if dealloc == nil {
		return nil, fmt.Errorf("module %q does not export %q", moduleID, WASMDeallocExport)
	}

	// Ask the module to reserve space for the incoming JSON.
	allocResult, err := alloc.Call(r.ctx, uint64(len(request)))
	if err != nil {
		return nil, fmt.Errorf("allocate request memory: %w", err)
	}

	if len(allocResult) != 1 {
		return nil, fmt.Errorf("alloc returned an unexpected number of values")
	}

	requestPointer := uint32(allocResult[0])

	defer func() {
		_, _ = dealloc.Call(
			r.ctx,
			uint64(requestPointer),
			uint64(len(request)),
		)
	}()

	// Copy the request into the module's memory.
	if !memory.Write(requestPointer, request) {
		return nil, fmt.Errorf("failed to write request into WASM memory")
	}

	// Call the module's request handler.
	result, err := handleRequest.Call(
		r.ctx,
		uint64(requestPointer),
		uint64(len(request)),
	)
	if err != nil {
		return nil, fmt.Errorf("execute module request: %w", err)
	}

	if len(result) != 1 {
		return nil, fmt.Errorf("handle_request returned an unexpected number of values")
	}

	// Decode the packed pointer and length.
	responsePointer := uint32(result[0] >> 32)
	responseLength := uint32(result[0])

	if responseLength > WASMMaxMessageSize {
		return nil, fmt.Errorf("module response exceeds maximum size")
	}

	response, ok := memory.Read(responsePointer, responseLength)
	if !ok {
		return nil, fmt.Errorf("module returned an invalid response memory range")
	}

	// Copy the response because it references WASM memory.
	responseCopy := append([]byte(nil), response...)

	if responsePointer != requestPointer {
		_, _ = dealloc.Call(
			r.ctx,
			uint64(responsePointer),
			uint64(responseLength),
		)
	}

	if !json.Valid(responseCopy) {
		return nil, fmt.Errorf("module returned invalid JSON")
	}

	return responseCopy, nil
}

func readWasmRoutes(instance api.Module) ([]RegisteredRoute, error) {
	getRoutes := instance.ExportedFunction(WASMGetRoutesExport)

	// Older modules without route discovery are treated as
	// modules that don't expose HTTP routes.
	if getRoutes == nil {
		return nil, nil
	}

	result, err := getRoutes.Call(context.Background())
	if err != nil {
		return nil, fmt.Errorf("call get_routes: %w", err)
	}

	if len(result) != 1 {
		return nil, fmt.Errorf("get_routes returned an unexpected number of values")
	}

	responsePointer := uint32(result[0] >> 32)
	responseLength := uint32(result[0])

	if responsePointer == 0 || responseLength == 0 {
		return nil, fmt.Errorf("get_routes returned an empty result")
	}

	if responseLength > WASMMaxMessageSize {
		return nil, fmt.Errorf("route metadata exceeds maximum size")
	}

	memory := instance.Memory()
	if memory == nil {
		return nil, fmt.Errorf("module does not export memory")
	}

	data, ok := memory.Read(responsePointer, responseLength)
	if !ok {
		return nil, fmt.Errorf("invalid route metadata memory range")
	}

	// Copy before freeing the WASM allocation.
	dataCopy := append([]byte(nil), data...)

	dealloc := instance.ExportedFunction(WASMDeallocExport)
	if dealloc == nil {
		return nil, fmt.Errorf("module does not export %q", WASMDeallocExport)
	}

	_, err = dealloc.Call(
		context.Background(),
		uint64(responsePointer),
		uint64(responseLength),
	)
	if err != nil {
		return nil, fmt.Errorf("free route metadata: %w", err)
	}

	var routes []RegisteredRoute

	if err := json.Unmarshal(dataCopy, &routes); err != nil {
		return nil, fmt.Errorf("decode route metadata: %w", err)
	}

	seen := make(map[string]bool)

	for _, route := range routes {
		if route.Method == "" {
			return nil, fmt.Errorf("route has an empty HTTP method")
		}

		if route.Path == "" || !strings.HasPrefix(route.Path, "/") {
			return nil, fmt.Errorf("route has an invalid path %q", route.Path)
		}

		key := route.Method + " " + route.Path

		if seen[key] {
			return nil, fmt.Errorf("duplicate route %q", key)
		}

		seen[key] = true
	}

	return routes, nil
}
