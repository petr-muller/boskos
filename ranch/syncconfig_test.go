/*
Copyright 2024 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package ranch

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	fakectrlruntimeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// TestSyncConfig_LoadsResourceSets verifies resource sets are loaded from config
func TestSyncConfig_LoadsResourceSets(t *testing.T) {
	// Create a temporary config file
	configContent := `
resources:
  - type: type-a
    state: free
    names: ["res-a1", "res-a2"]
  - type: type-b
    state: free
    names: ["res-b1", "res-b2"]

resource_sets:
  - type: test-set
    resources:
      - name: type-a
      - name: type-b
`
	configPath := createTempConfigFile(t, configContent)
	defer os.Remove(configPath)

	// Create ranch
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Sync config
	if err := ranch.SyncConfig(configPath); err != nil {
		t.Fatalf("SyncConfig failed: %v", err)
	}

	// Verify resource set was loaded
	if len(ranch.resourceSets) != 1 {
		t.Errorf("Expected 1 resource set, got %d", len(ranch.resourceSets))
	}

	set, exists := ranch.resourceSets["test-set"]
	if !exists {
		t.Fatal("Resource set 'test-set' not found")
	}

	if set.Type != "test-set" {
		t.Errorf("Expected set type 'test-set', got '%s'", set.Type)
	}

	expectedMembers := []string{"type-a", "type-b"}
	if len(set.MemberTypes) != len(expectedMembers) {
		t.Errorf("Expected %d members, got %d", len(expectedMembers), len(set.MemberTypes))
	}

	for i, expected := range expectedMembers {
		if set.MemberTypes[i] != expected {
			t.Errorf("Member %d: expected '%s', got '%s'", i, expected, set.MemberTypes[i])
		}
	}

	if set.selectionStrategy == nil {
		t.Error("Selection strategy should be assigned")
	}

	// Verify it's a LowestUtilizationStrategy
	if _, ok := set.selectionStrategy.(*LowestUtilizationStrategy); !ok {
		t.Errorf("Expected LowestUtilizationStrategy, got %T", set.selectionStrategy)
	}
}

// TestSyncConfig_MultipleResourceSets verifies multiple sets can be loaded
func TestSyncConfig_MultipleResourceSets(t *testing.T) {
	configContent := `
resources:
  - type: type-a
    state: free
    names: ["res-a1"]
  - type: type-b
    state: free
    names: ["res-b1"]
  - type: type-c
    state: free
    names: ["res-c1"]

resource_sets:
  - type: set-1
    resources:
      - name: type-a
      - name: type-b
  - type: set-2
    resources:
      - name: type-b
      - name: type-c
  - type: set-3
    resources:
      - name: type-a
      - name: type-b
      - name: type-c
`
	configPath := createTempConfigFile(t, configContent)
	defer os.Remove(configPath)

	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	if err := ranch.SyncConfig(configPath); err != nil {
		t.Fatalf("SyncConfig failed: %v", err)
	}

	// Verify all three sets were loaded
	if len(ranch.resourceSets) != 3 {
		t.Errorf("Expected 3 resource sets, got %d", len(ranch.resourceSets))
	}

	// Verify set-1
	set1, exists := ranch.resourceSets["set-1"]
	if !exists {
		t.Error("Resource set 'set-1' not found")
	} else {
		if len(set1.MemberTypes) != 2 {
			t.Errorf("set-1: expected 2 members, got %d", len(set1.MemberTypes))
		}
	}

	// Verify set-2
	set2, exists := ranch.resourceSets["set-2"]
	if !exists {
		t.Error("Resource set 'set-2' not found")
	} else {
		if len(set2.MemberTypes) != 2 {
			t.Errorf("set-2: expected 2 members, got %d", len(set2.MemberTypes))
		}
	}

	// Verify set-3
	set3, exists := ranch.resourceSets["set-3"]
	if !exists {
		t.Error("Resource set 'set-3' not found")
	} else {
		if len(set3.MemberTypes) != 3 {
			t.Errorf("set-3: expected 3 members, got %d", len(set3.MemberTypes))
		}
	}
}

// TestSyncConfig_NoResourceSets verifies config without resource_sets works
func TestSyncConfig_NoResourceSets(t *testing.T) {
	configContent := `
resources:
  - type: type-a
    state: free
    names: ["res-a1"]
`
	configPath := createTempConfigFile(t, configContent)
	defer os.Remove(configPath)

	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	if err := ranch.SyncConfig(configPath); err != nil {
		t.Fatalf("SyncConfig failed: %v", err)
	}

	// Verify resourceSets is empty but not nil
	if ranch.resourceSets == nil {
		t.Error("resourceSets should not be nil")
	}

	if len(ranch.resourceSets) != 0 {
		t.Errorf("Expected 0 resource sets, got %d", len(ranch.resourceSets))
	}
}

// TestSyncConfig_ConfigReload verifies reloading config replaces resource sets
func TestSyncConfig_ConfigReload(t *testing.T) {
	// Create initial config
	configContent1 := `
resources:
  - type: type-a
    state: free
    names: ["res-a1"]
  - type: type-b
    state: free
    names: ["res-b1"]

resource_sets:
  - type: old-set
    resources:
      - name: type-a
`
	configPath := createTempConfigFile(t, configContent1)
	defer os.Remove(configPath)

	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Initial sync
	if err := ranch.SyncConfig(configPath); err != nil {
		t.Fatalf("Initial SyncConfig failed: %v", err)
	}

	// Verify old-set exists
	if _, exists := ranch.resourceSets["old-set"]; !exists {
		t.Error("old-set should exist after initial sync")
	}

	// Update config file with new resource sets
	configContent2 := `
resources:
  - type: type-a
    state: free
    names: ["res-a1"]
  - type: type-b
    state: free
    names: ["res-b1"]

resource_sets:
  - type: new-set
    resources:
      - name: type-a
      - name: type-b
`
	if err := os.WriteFile(configPath, []byte(configContent2), 0644); err != nil {
		t.Fatalf("Failed to update config file: %v", err)
	}

	// Reload config
	if err := ranch.SyncConfig(configPath); err != nil {
		t.Fatalf("Reload SyncConfig failed: %v", err)
	}

	// Verify old-set is gone and new-set exists
	if _, exists := ranch.resourceSets["old-set"]; exists {
		t.Error("old-set should not exist after config reload")
	}

	newSet, exists := ranch.resourceSets["new-set"]
	if !exists {
		t.Fatal("new-set should exist after config reload")
	}

	if len(newSet.MemberTypes) != 2 {
		t.Errorf("new-set should have 2 members, got %d", len(newSet.MemberTypes))
	}
}

// TestSyncConfig_InvalidConfig verifies validation errors are caught
func TestSyncConfig_InvalidConfig(t *testing.T) {
	// Config with non-existent member type
	configContent := `
resources:
  - type: type-a
    state: free
    names: ["res-a1"]

resource_sets:
  - type: invalid-set
    resources:
      - name: non-existent-type
`
	configPath := createTempConfigFile(t, configContent)
	defer os.Remove(configPath)

	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// SyncConfig should fail validation
	err = ranch.SyncConfig(configPath)
	if err == nil {
		t.Error("Expected validation error, got nil")
	}

	// Resource sets should not be updated on validation failure
	if len(ranch.resourceSets) != 0 {
		t.Error("resourceSets should remain empty on validation failure")
	}
}

// TestSyncConfig_EmptyResourceSets verifies empty resource_sets array works
func TestSyncConfig_EmptyResourceSets(t *testing.T) {
	configContent := `
resources:
  - type: type-a
    state: free
    names: ["res-a1"]

resource_sets: []
`
	configPath := createTempConfigFile(t, configContent)
	defer os.Remove(configPath)

	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	if err := ranch.SyncConfig(configPath); err != nil {
		t.Fatalf("SyncConfig failed: %v", err)
	}

	if len(ranch.resourceSets) != 0 {
		t.Errorf("Expected 0 resource sets, got %d", len(ranch.resourceSets))
	}
}

// TestSyncConfig_MemberOrderPreserved verifies member order is preserved
func TestSyncConfig_MemberOrderPreserved(t *testing.T) {
	configContent := `
resources:
  - type: type-a
    state: free
    names: ["res-a1"]
  - type: type-b
    state: free
    names: ["res-b1"]
  - type: type-c
    state: free
    names: ["res-c1"]

resource_sets:
  - type: ordered-set
    resources:
      - name: type-c
      - name: type-a
      - name: type-b
`
	configPath := createTempConfigFile(t, configContent)
	defer os.Remove(configPath)

	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	if err := ranch.SyncConfig(configPath); err != nil {
		t.Fatalf("SyncConfig failed: %v", err)
	}

	set := ranch.resourceSets["ordered-set"]
	expectedOrder := []string{"type-c", "type-a", "type-b"}

	for i, expected := range expectedOrder {
		if set.MemberTypes[i] != expected {
			t.Errorf("Member %d: expected '%s', got '%s'", i, expected, set.MemberTypes[i])
		}
	}
}

// Helper function to create a temporary config file for testing
func createTempConfigFile(t *testing.T, content string) string {
	t.Helper()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create temp config file: %v", err)
	}

	return configPath
}
