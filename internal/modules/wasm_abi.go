package modules

import (
	"encoding/json"
	"fmt"
)

const (
	WASMAllocExport         = "alloc"
	WASMDeallocExport       = "dealloc"
	WASMHandleRequestExport = "handle_request"
	WASMMaxMessageSize      = 1024 * 1024 // 1 MiB
)

func (r *WazeroRuntime) HandleRequest(moduleID string, request []byte) ([]byte, error) {
	if !json.Valid(request) {
		return nil, fmt.Errorf("request is not valid JSON")
	}

	if len(request) > WASMMaxMessageSize {
		return nil, fmt.Errorf("request exceeds maximum size")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	instance, exists := r.instances[moduleID]
	if !exists {
		return nil, fmt.Errorf("module %q is not running", moduleID)
	}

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
		return nil, fmt.Errorf(
			"module %q does not export %q",
			moduleID,
			WASMDeallocExport,
		)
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
