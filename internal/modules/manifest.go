package modules

import (
	"fmt"
	"regexp"
)

type Manifest struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Version     string           `json:"version"`
	Description string           `json:"description"`
	PlatformApi string           `json:"platform_api"`
	Backend     BackendManifest  `json:"backend"`
	Frontend    FrontendManifest `json:"frontend"`
	Permissions []string         `json:"permissions"`
	Directory 	  string 		 `json:"-"`

}
type BackendManifest struct {
	Runtime string `json:"runtime"`
	Entry   string `json:"entry"`
}
type FrontendManifest struct {
	Integration string `json:"integration"`
	Entry       string `json:"entry"`
}

type ModuleError struct {
	Directory string `json:"directory"`
	Err       string `json:"error"`
}

// Validation
var moduleIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func (m *Manifest) Validate() error {
	if m.ID == "" {
		return fmt.Errorf("module ID is required")
	}

	if !moduleIDPattern.MatchString(m.ID) {
		return fmt.Errorf("invalid module ID %q: use lowercase letters, numbers and hyphens", m.ID)
	}

	if m.Name == "" {
		return fmt.Errorf("module name is required")
	}

	if m.Version == "" {
		return fmt.Errorf("module version is required")
	}

	if m.PlatformApi != "1" {
		return fmt.Errorf("unsupported platform API version %q", m.PlatformApi)
	}

	if m.Backend.Runtime != "wasm" {
		return fmt.Errorf("unsupported backend runtime %q", m.Backend.Runtime)
	}

	if m.Backend.Entry == "" {
		return fmt.Errorf("backend entry point is required")
	}

	if m.Frontend.Integration != "native" &&
		m.Frontend.Integration != "framework-adapter" {
		return fmt.Errorf("unsupported frontend integration %q", m.Frontend.Integration)
	}

	if m.Frontend.Entry == "" {
		return fmt.Errorf("frontend entry point is required")
	}

	return nil
}
