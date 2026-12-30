package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"polonium.me/devplatform/internal/modules"
)

type ModuleHandler struct {
	Manager      *modules.Manager
	ModuleErrors []modules.ModuleError
}

func NewModuleHandler(
	manager *modules.Manager,
	moduleErrors []modules.ModuleError,
) *ModuleHandler {
	return &ModuleHandler{
		Manager:      manager,
		ModuleErrors: moduleErrors,
	}
}

func (h *ModuleHandler) List(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(h.Manager.List())
}

func (h *ModuleHandler) Errors(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(h.ModuleErrors)
}

func (h *ModuleHandler) Activate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	if err := h.Manager.Activate(id); err != nil {
		writeModuleError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *ModuleHandler) Disable(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	if err := h.Manager.Disable(id); err != nil {
		writeModuleError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *ModuleHandler) Fail(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	if err := h.Manager.Fail(id, fmt.Errorf("simulated failure")); err != nil {
		writeModuleError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func writeModuleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, modules.ErrModuleNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)

	case errors.Is(err, modules.ErrInvalidTransition):
		http.Error(w, err.Error(), http.StatusConflict)

	case errors.Is(err, modules.ErrInvalidFailureCause):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, modules.ErrModuleNotActive):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)

	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

const maxHTTPBodySize = modules.WASMMaxMessageSize

type moduleHTTPRequest struct {
	Method  string              `json:"method"`
	Path    string              `json:"path"`
	Query   map[string][]string `json:"query"`
	Headers map[string][]string `json:"headers"`
	Body    string              `json:"body"`
}

type moduleHTTPResponse struct {
	Status  int                 `json:"status"`
	Headers map[string][]string `json:"headers"`
	Body    string              `json:"body"`
}

func (h *ModuleHandler) Dispatch(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	modulePath := "/" + strings.TrimPrefix(
		chi.URLParam(r, "*"),
		"/",
	)

	h.DispatchModule(w, r, id, modulePath)
}

func (h *ModuleHandler) DispatchModule(
	w http.ResponseWriter,
	r *http.Request,
	id string,
	modulePath string,
) {

	// Limit incoming request bodies.
	r.Body = http.MaxBytesReader(w, r.Body, maxHTTPBodySize)

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "request body too large or unreadable", http.StatusRequestEntityTooLarge)
		return
	}

	// Initially, only forward non-sensitive headers.
	headers := make(map[string][]string)

	for _, name := range []string{"Accept", "Content-Type"} {
		if values, exists := r.Header[http.CanonicalHeaderKey(name)]; exists {
			headers[name] = values
		}
	}

	request := moduleHTTPRequest{
		Method:  r.Method,
		Path:    modulePath,
		Query:   r.URL.Query(),
		Headers: headers,
		Body:    string(body),
	}

	requestJSON, err := json.Marshal(request)
	if err != nil {
		http.Error(w, "failed to encode module request", http.StatusInternalServerError)
		return
	}

	responseJSON, err := h.Manager.HandleRequest(id, requestJSON)
	if err != nil {
		writeModuleError(w, err)
		return
	}

	var response moduleHTTPResponse

	if err := json.Unmarshal(responseJSON, &response); err != nil {
		http.Error(w, "module returned an invalid HTTP response", http.StatusBadGateway)
		return
	}

	if response.Status < 200 || response.Status > 599 {
		http.Error(w, "module returned an invalid HTTP status", http.StatusBadGateway)
		return
	}

	// Prevent modules from overriding HTTP transport-level headers.
	forbiddenHeaders := map[string]bool{
		"Connection":          true,
		"Keep-Alive":          true,
		"Proxy-Authenticate":  true,
		"Proxy-Authorization": true,
		"Te":                  true,
		"Trailer":             true,
		"Transfer-Encoding":   true,
		"Upgrade":             true,
		"Content-Length":      true,
	}

	for name, values := range response.Headers {
		canonicalName := http.CanonicalHeaderKey(name)

		if forbiddenHeaders[canonicalName] {
			continue
		}

		for _, value := range values {
			w.Header().Add(canonicalName, value)
		}
	}

	w.WriteHeader(response.Status)
	_, _ = w.Write([]byte(response.Body))
}
