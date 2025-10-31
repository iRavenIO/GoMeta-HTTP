package plugin

import (
	"encoding/json"
	"io/ioutil"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadPluginsWithDependencies(t *testing.T) {
	// Create temporary directory for test plugins
	tmpDir, err := ioutil.TempDir("", "plugin-deps-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create test plugin executables and manifests
	setupTestPluginsWithDependencies(t, tmpDir)

	// Create manager config
	config := &ManagerConfig{
		PluginDirs:    []string{tmpDir},
		Enabled:       true,
		MaxPlugins:    10,
		LoadTimeout:   30 * time.Second,
		PluginTimeout: 10 * time.Second,
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	pm := NewPluginManager(config, logger)

	// Load plugins with dependency resolution
	result, err := pm.LoadPluginsWithDependencies()
	if err != nil {
		// Check if it's due to missing actual plugin binaries
		if result != nil && len(result.LoadOrder) > 0 {
			// Dependencies were resolved, just couldn't load the actual plugins
			t.Logf("dependency resolution succeeded, plugin loading failed (expected in test): %v", err)
		} else {
			t.Fatalf("LoadPluginsWithDependencies failed: %v", err)
		}
	}

	// Verify resolution result
	if result == nil {
		t.Fatal("expected resolution result, got nil")
	}

	// Check that plugins were discovered
	if len(result.LoadOrder) == 0 {
		t.Error("expected plugins in load order")
	}

	// Verify dependencies were tracked
	if len(result.Dependencies) == 0 {
		t.Error("expected dependency map to be populated")
	}
}

func TestResolveDependenciesDryRun(t *testing.T) {
	tmpDir, err := ioutil.TempDir("", "plugin-deps-dryrun-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	setupTestPluginsWithDependencies(t, tmpDir)

	config := &ManagerConfig{
		PluginDirs: []string{tmpDir},
		Enabled:    true,
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	pm := NewPluginManager(config, logger)

	// Resolve dependencies without loading
	result, err := pm.ResolveDependencies()
	if err != nil {
		// Check if we have partial results
		if result != nil && len(result.LoadOrder) > 0 {
			t.Logf("resolution completed with issues: %v", err)
		} else {
			t.Fatalf("ResolveDependencies failed: %v", err)
		}
	}

	if result == nil {
		t.Fatal("expected resolution result")
	}

	// Verify we got a load order
	if len(result.LoadOrder) == 0 {
		t.Error("expected load order to be determined")
	}

	// Verify no plugins were actually loaded
	plugins := pm.ListPlugins()
	for _, p := range plugins {
		if p.State == "running" || p.State == "loaded" {
			t.Error("plugins should not be loaded in dry run")
		}
	}
}

func TestValidatePluginCompatibility(t *testing.T) {
	config := DefaultManagerConfig()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	pm := NewPluginManager(config, logger)

	// Manually add some plugins to the manager
	pm.plugins["existing-plugin"] = &ManagedPlugin{
		metadata: &PluginMetadata{
			Name:    "existing-plugin",
			Version: "1.0.0",
		},
		state: PluginStateRunning,
	}

	pm.plugins["another-plugin"] = &ManagedPlugin{
		metadata: &PluginMetadata{
			Name:    "another-plugin",
			Version: "2.0.0",
		},
		state: PluginStateRunning,
	}

	tests := []struct {
		name        string
		newPlugin   *PluginDependencyInfo
		expectError bool
		errorMsg    string
	}{
		{
			name: "compatible plugin",
			newPlugin: &PluginDependencyInfo{
				PluginMetadata: &PluginMetadata{
					Name:    "new-plugin",
					Version: "1.0.0",
				},
				Dependencies: []PluginDependency{
					{Name: "existing-plugin", Version: ">=1.0.0"},
				},
			},
			expectError: false,
		},
		{
			name: "conflicting plugin",
			newPlugin: &PluginDependencyInfo{
				PluginMetadata: &PluginMetadata{
					Name:    "conflict-plugin",
					Version: "1.0.0",
				},
				ConflictsWith: []string{"existing-plugin"},
			},
			expectError: true,
			errorMsg:    "conflicts with",
		},
		{
			name: "missing required dependency",
			newPlugin: &PluginDependencyInfo{
				PluginMetadata: &PluginMetadata{
					Name:    "dep-plugin",
					Version: "1.0.0",
				},
				Dependencies: []PluginDependency{
					{Name: "non-existent", Version: ">=1.0.0"},
				},
			},
			expectError: true,
			errorMsg:    "not found",
		},
		{
			name: "optional missing dependency",
			newPlugin: &PluginDependencyInfo{
				PluginMetadata: &PluginMetadata{
					Name:    "optional-dep-plugin",
					Version: "1.0.0",
				},
				Dependencies: []PluginDependency{
					{Name: "non-existent", Version: ">=1.0.0", Optional: true},
				},
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := pm.ValidatePluginCompatibility(tt.newPlugin)

			if tt.expectError {
				if err == nil {
					t.Error("expected error but got none")
				} else if tt.errorMsg != "" && !containsString(err.Error(), tt.errorMsg) {
					t.Errorf("expected error containing '%s', got '%s'", tt.errorMsg, err.Error())
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
			}
		})
	}
}

func TestGetPluginDependencyInfo(t *testing.T) {
	tmpDir, err := ioutil.TempDir("", "plugin-depinfo-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create a plugin with manifest
	pluginDir := filepath.Join(tmpDir, "test-plugin")
	os.MkdirAll(pluginDir, 0755)

	// Create plugin executable
	pluginPath := filepath.Join(pluginDir, "plugin")
	ioutil.WriteFile(pluginPath, []byte("#!/bin/sh\necho plugin"), 0755)

	// Create plugin.yaml
	pluginYaml := filepath.Join(pluginDir, "plugin.yaml")
	yamlContent := `name: test-plugin
version: 1.0.0
description: Test plugin with dependencies
author: Test Author
capabilities:
  - generator
  - validator
entry_point: plugin`
	ioutil.WriteFile(pluginYaml, []byte(yamlContent), 0644)

	// Create manifest
	manifest := &PluginDependencyInfo{
		PluginMetadata: &PluginMetadata{
			Name:    "test-plugin",
			Version: "1.0.0",
		},
		Dependencies: []PluginDependency{
			{Name: "dep1", Version: ">=1.0.0"},
			{Name: "dep2", Version: "^2.0.0", Optional: true},
		},
		LoadPriority:  5,
		ConflictsWith: []string{"old-plugin"},
	}

	manifestPath := filepath.Join(pluginDir, "plugin.manifest.json")
	CreatePluginManifest(manifest, manifestPath)

	// Create manager and discover plugins
	config := &ManagerConfig{
		PluginDirs: []string{tmpDir},
		Enabled:    true,
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	pm := NewPluginManager(config, logger)

	// Discover the plugin
	pm.DiscoverPlugins()

	// Get dependency info
	depInfo, err := pm.GetPluginDependencyInfo("test-plugin")
	if err != nil {
		t.Fatalf("failed to get dependency info: %v", err)
	}

	// Verify the info
	if depInfo.Name != "test-plugin" {
		t.Errorf("expected name 'test-plugin', got '%s'", depInfo.Name)
	}

	if len(depInfo.Dependencies) != 2 {
		t.Errorf("expected 2 dependencies, got %d", len(depInfo.Dependencies))
	}

	if depInfo.LoadPriority != 5 {
		t.Errorf("expected priority 5, got %d", depInfo.LoadPriority)
	}

	// Test non-existent plugin
	_, err = pm.GetPluginDependencyInfo("non-existent")
	if err == nil {
		t.Error("expected error for non-existent plugin")
	}
}

func TestCreateAndLoadPluginManifest(t *testing.T) {
	tmpDir, err := ioutil.TempDir("", "plugin-manifest-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create a manifest
	manifest := &PluginDependencyInfo{
		PluginMetadata: &PluginMetadata{
			Name:        "test-manifest-plugin",
			Version:     "2.1.0",
			Author:      "Test Author",
			Description: "A test plugin",
			Capabilities: []string{"generator", "validator"},
			EntryPoint:  "./plugin",
		},
		Dependencies: []PluginDependency{
			{
				Name:     "core-plugin",
				Version:  ">=1.0.0",
				Optional: false,
			},
			{
				Name:       "optional-plugin",
				Version:    "^2.0.0",
				Optional:   true,
				LoadBefore: true,
			},
		},
		LoadPriority:  3,
		ConflictsWith: []string{"legacy-plugin"},
	}

	manifestPath := filepath.Join(tmpDir, "test.manifest.json")

	// Create the manifest
	err = CreatePluginManifest(manifest, manifestPath)
	if err != nil {
		t.Fatalf("failed to create manifest: %v", err)
	}

	// Verify file was created
	if _, err := os.Stat(manifestPath); os.IsNotExist(err) {
		t.Error("manifest file was not created")
	}

	// Load the manifest
	loaded, err := LoadPluginManifest(manifestPath)
	if err != nil {
		t.Fatalf("failed to load manifest: %v", err)
	}

	// Verify loaded content
	if loaded.Name != manifest.Name {
		t.Errorf("name mismatch: expected %s, got %s", manifest.Name, loaded.Name)
	}

	if loaded.Version != manifest.Version {
		t.Errorf("version mismatch: expected %s, got %s", manifest.Version, loaded.Version)
	}

	if len(loaded.Dependencies) != len(manifest.Dependencies) {
		t.Errorf("dependency count mismatch: expected %d, got %d",
			len(manifest.Dependencies), len(loaded.Dependencies))
	}

	if loaded.LoadPriority != manifest.LoadPriority {
		t.Errorf("priority mismatch: expected %d, got %d",
			manifest.LoadPriority, loaded.LoadPriority)
	}

	// Verify JSON structure
	data, _ := ioutil.ReadFile(manifestPath)
	var jsonData map[string]interface{}
	json.Unmarshal(data, &jsonData)

	if jsonData["name"] != "test-manifest-plugin" {
		t.Error("JSON structure incorrect")
	}
}

func TestLoadPluginManifestErrors(t *testing.T) {
	// Test loading non-existent file
	_, err := LoadPluginManifest("/non/existent/path.json")
	if err == nil {
		t.Error("expected error for non-existent file")
	}

	// Test loading invalid JSON
	tmpDir, _ := ioutil.TempDir("", "invalid-manifest-*")
	defer os.RemoveAll(tmpDir)

	invalidPath := filepath.Join(tmpDir, "invalid.json")
	ioutil.WriteFile(invalidPath, []byte("not valid json"), 0644)

	_, err = LoadPluginManifest(invalidPath)
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestPluginManifestPath(t *testing.T) {
	config := DefaultManagerConfig()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	pm := NewPluginManager(config, logger)

	tests := []struct {
		entryPoint   string
		expectedPath string
	}{
		{
			entryPoint:   "/path/to/plugin/binary",
			expectedPath: "/path/to/plugin/plugin.manifest.json",
		},
		{
			entryPoint:   "./plugins/myplugin/plugin.exe",
			expectedPath: "plugins/myplugin/plugin.manifest.json",
		},
		{
			entryPoint:   "plugin",
			expectedPath: "plugin.manifest.json",
		},
	}

	for _, tt := range tests {
		result := pm.getPluginManifestPath(tt.entryPoint)
		if result != tt.expectedPath {
			t.Errorf("for entry point %s, expected %s, got %s",
				tt.entryPoint, tt.expectedPath, result)
		}
	}
}

// Helper function to set up test plugins with dependencies
func setupTestPluginsWithDependencies(t *testing.T, dir string) {
	// Create plugin A (no dependencies)
	pluginADir := filepath.Join(dir, "plugin-a")
	os.MkdirAll(pluginADir, 0755)

	pluginAYaml := filepath.Join(pluginADir, "plugin.yaml")
	yamlA := `name: plugin-a
version: 1.0.0
description: Plugin A - Base plugin
author: Test
capabilities:
  - base
entry_point: plugin-a`
	ioutil.WriteFile(pluginAYaml, []byte(yamlA), 0644)

	manifestA := &PluginDependencyInfo{
		PluginMetadata: &PluginMetadata{
			Name:    "plugin-a",
			Version: "1.0.0",
		},
		Dependencies: []PluginDependency{},
		LoadPriority: 1,
	}
	manifestAPath := filepath.Join(pluginADir, "plugin.manifest.json")
	CreatePluginManifest(manifestA, manifestAPath)

	// Create plugin B (depends on A)
	pluginBDir := filepath.Join(dir, "plugin-b")
	os.MkdirAll(pluginBDir, 0755)

	pluginBYaml := filepath.Join(pluginBDir, "plugin.yaml")
	yamlB := `name: plugin-b
version: 1.0.0
description: Plugin B - Depends on A
author: Test
capabilities:
  - extended
entry_point: plugin-b`
	ioutil.WriteFile(pluginBYaml, []byte(yamlB), 0644)

	manifestB := &PluginDependencyInfo{
		PluginMetadata: &PluginMetadata{
			Name:    "plugin-b",
			Version: "1.0.0",
		},
		Dependencies: []PluginDependency{
			{Name: "plugin-a", Version: ">=1.0.0"},
		},
		LoadPriority: 2,
	}
	manifestBPath := filepath.Join(pluginBDir, "plugin.manifest.json")
	CreatePluginManifest(manifestB, manifestBPath)

	// Create plugin C (depends on B, optional dependency on D)
	pluginCDir := filepath.Join(dir, "plugin-c")
	os.MkdirAll(pluginCDir, 0755)

	pluginCYaml := filepath.Join(pluginCDir, "plugin.yaml")
	yamlC := `name: plugin-c
version: 2.0.0
description: Plugin C - Complex dependencies
author: Test
capabilities:
  - advanced
entry_point: plugin-c`
	ioutil.WriteFile(pluginCYaml, []byte(yamlC), 0644)

	manifestC := &PluginDependencyInfo{
		PluginMetadata: &PluginMetadata{
			Name:    "plugin-c",
			Version: "2.0.0",
		},
		Dependencies: []PluginDependency{
			{Name: "plugin-b", Version: ">=1.0.0"},
			{Name: "plugin-d", Version: ">=1.0.0", Optional: true},
		},
		LoadPriority: 3,
	}
	manifestCPath := filepath.Join(pluginCDir, "plugin.manifest.json")
	CreatePluginManifest(manifestC, manifestCPath)
}