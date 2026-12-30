package modules

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func LoadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)

	if err != nil {
		return nil, fmt.Errorf("reading manifest: %w", err)
	}

	var manifest Manifest

	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("parsing manifest: %w", err)
	}

	if err := manifest.Validate(); err != nil {
		return nil, fmt.Errorf("validating manifest: %w", err)
	}

	return &manifest, nil
}

func DiscoverModules(directory string) ([]Manifest, []ModuleError, error) {
	entries, err := os.ReadDir(directory)
	seenIDs := make(map[string]bool)
	if err != nil {
		return nil, nil, fmt.Errorf("reading modules directory: %w", err)
	}

	var discovered []Manifest
	var moduleErrors []ModuleError

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		manifestPath := filepath.Join(
			directory,
			entry.Name(),
			"manifest.json",
		)

		manifest, err := LoadManifest(manifestPath)
		if err != nil {
			moduleErrors = append(moduleErrors, ModuleError{
				Directory: entry.Name(),
				Err:       err.Error(),
			})

			continue
		}

		if seenIDs[manifest.ID] {
			moduleErrors = append(moduleErrors, ModuleError{
				Directory: entry.Name(),
				Err:       fmt.Sprintf("duplicate module ID %q", manifest.ID),
			})

			continue
		}

		manifest.Directory = filepath.Join(directory, entry.Name())
		seenIDs[manifest.ID] = true
		discovered = append(discovered, *manifest)
	}

	return discovered, moduleErrors, nil
}
