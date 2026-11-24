package contracts

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/manu/blindspot/configs/frameworks"
	"github.com/manu/blindspot/configs/stdlib"
	"gopkg.in/yaml.v3"
)

// DefaultFrameworkNames lists frameworks enabled by default when no .blindspot.yaml is present.
var DefaultFrameworkNames = []string{"net_http", "gin", "cobra"}

// LoadProjectContracts loads the configuration for a project at projectRoot.
// It searches for .blindspot.yaml (or blindspot.yaml) in projectRoot.
// If not found, it initializes a Registry with the default built-in frameworks.
func LoadProjectContracts(projectRoot string) (*Registry, error) {
	registry := NewRegistry()

	// 1. Load built-in standard library contracts from embedded FS
	builtinLibraries, err := loadBuiltinLibraries()
	if err != nil {
		return nil, fmt.Errorf("failed to load built-in stdlib configs: %w", err)
	}
	for _, lib := range builtinLibraries {
		registry.RegisterLibrary(lib)
	}

	// 2. Load built-in framework configs from embedded FS
	builtinFrameworks, err := loadBuiltinFrameworks()
	if err != nil {
		return nil, fmt.Errorf("failed to load built-in framework configs: %w", err)
	}

	// 3. Discover project config file
	projConfig, err := loadProjectConfigFile(projectRoot)
	if err != nil {
		return nil, err
	}

	// 4. Register frameworks
	if projConfig != nil && len(projConfig.Frameworks) > 0 {
		for _, name := range projConfig.Frameworks {
			fw, ok := builtinFrameworks[name]
			if !ok {
				// Also check if name has .yaml suffix or is a custom file
				cleanName := strings.TrimSuffix(name, ".yaml")
				if fw, ok = builtinFrameworks[cleanName]; !ok {
					continue
				}
			}
			registry.RegisterFramework(fw)
		}
	} else {
		// Use default frameworks
		for _, name := range DefaultFrameworkNames {
			if fw, ok := builtinFrameworks[name]; ok {
				registry.RegisterFramework(fw)
			}
		}
	}

	// 5. Register custom project contracts and libraries
	if projConfig != nil {
		for _, lib := range projConfig.Libraries {
			libCopy := lib
			registry.RegisterLibrary(&libCopy)
		}
		registry.RegisterProjectContracts(projConfig.Contracts)
		registry.SetAnalysisConfig(projConfig.Analysis)
	}

	// 6. Automatically detect project DI containers (Wire, Fx)
	if projectRoot != "" {
		if di := DetectProjectDI(projectRoot); di != nil {
			registry.RegisterInjectedPackages(di.Packages...)
			registry.RegisterInjectedTypes(di.Types...)
		}
	}

	return registry, nil
}

// loadBuiltinLibraries reads all YAML files embedded in configs/stdlib.
func loadBuiltinLibraries() (map[string]*LibraryContract, error) {
	result := make(map[string]*LibraryContract)

	entries, err := fs.ReadDir(stdlib.FS, ".")
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.IsDir() || (!strings.HasSuffix(entry.Name(), ".yaml") && !strings.HasSuffix(entry.Name(), ".yml")) {
			continue
		}

		data, err := fs.ReadFile(stdlib.FS, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("failed to read embedded stdlib config %s: %w", entry.Name(), err)
		}

		var lib LibraryContract
		if err := yaml.Unmarshal(data, &lib); err != nil {
			return nil, fmt.Errorf("failed to parse embedded stdlib config %s: %w", entry.Name(), err)
		}

		if lib.Package != "" {
			result[lib.Package] = &lib
		}
	}

	return result, nil
}

// loadBuiltinFrameworks reads all YAML files embedded in configs/frameworks.
func loadBuiltinFrameworks() (map[string]*FrameworkConfig, error) {
	result := make(map[string]*FrameworkConfig)

	entries, err := fs.ReadDir(frameworks.FS, ".")
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.IsDir() || (!strings.HasSuffix(entry.Name(), ".yaml") && !strings.HasSuffix(entry.Name(), ".yml")) {
			continue
		}

		data, err := fs.ReadFile(frameworks.FS, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("failed to read embedded framework config %s: %w", entry.Name(), err)
		}

		var fw FrameworkConfig
		if err := yaml.Unmarshal(data, &fw); err != nil {
			return nil, fmt.Errorf("failed to parse embedded framework config %s: %w", entry.Name(), err)
		}

		name := fw.Name
		if name == "" {
			name = strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		}
		result[name] = &fw
	}

	return result, nil
}

// loadProjectConfigFile looks for .blindspot.yaml or blindspot.yaml in projectRoot.
func loadProjectConfigFile(projectRoot string) (*ProjectConfig, error) {
	if projectRoot == "" {
		return nil, nil
	}

	candidates := []string{
		filepath.Join(projectRoot, ".blindspot.yaml"),
		filepath.Join(projectRoot, ".blindspot.yml"),
		filepath.Join(projectRoot, "blindspot.yaml"),
		filepath.Join(projectRoot, "blindspot.yml"),
	}

	var foundPath string
	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			foundPath = c
			break
		}
	}

	if foundPath == "" {
		return nil, nil
	}

	data, err := os.ReadFile(foundPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read project config at %s: %w", foundPath, err)
	}

	var cfg ProjectConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", foundPath, err)
	}

	return &cfg, nil
}
