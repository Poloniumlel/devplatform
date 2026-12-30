package modules

type Runtime interface {
	Load(module *Module) error
	Unload(moduleID string) error
}

// RequestRuntime is implemented by runtimes that can execute
// requests inside a loaded module.
type RequestRuntime interface {
	HandleRequest(moduleID string, request []byte) ([]byte, error)
}

type NoopRuntime struct{}

func (r *NoopRuntime) Load(module *Module) error {
	return nil
}

func (r *NoopRuntime) Unload(moduleID string) error {
	return nil
}
