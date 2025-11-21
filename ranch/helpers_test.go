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
	"testing"
	"time"

	fakectrlruntimeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// TestIsResourceSet_True verifies IsResourceSet returns true for existing sets
func TestIsResourceSet_True(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Add a resource set
	ranch.resourceSets["test-set"] = &ResourceSet{
		Type:              "test-set",
		MemberTypes:       []string{"type-a", "type-b"},
		selectionStrategy: &LowestUtilizationStrategy{},
	}

	// Check that it's recognized as a resource set
	if !ranch.IsResourceSet("test-set") {
		t.Error("Expected IsResourceSet to return true for existing set")
	}
}

// TestIsResourceSet_False verifies IsResourceSet returns false for non-sets
func TestIsResourceSet_False(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Add a resource set
	ranch.resourceSets["test-set"] = &ResourceSet{
		Type:        "test-set",
		MemberTypes: []string{"type-a"},
	}

	// Check that non-existent type is not a resource set
	if ranch.IsResourceSet("non-existent") {
		t.Error("Expected IsResourceSet to return false for non-existent type")
	}

	// Check that an actual resource type (not a set) returns false
	if ranch.IsResourceSet("type-a") {
		t.Error("Expected IsResourceSet to return false for regular resource type")
	}
}

// TestIsResourceSet_EmptyMap verifies IsResourceSet works with empty resourceSets
func TestIsResourceSet_EmptyMap(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// No resource sets added
	if ranch.IsResourceSet("any-type") {
		t.Error("Expected IsResourceSet to return false when no sets exist")
	}
}

// TestGetResourceSetMembers_Success verifies getting members from existing set
func TestGetResourceSetMembers_Success(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Add a resource set
	expectedMembers := []string{"type-a", "type-b", "type-c"}
	ranch.resourceSets["test-set"] = &ResourceSet{
		Type:              "test-set",
		MemberTypes:       expectedMembers,
		selectionStrategy: &LowestUtilizationStrategy{},
	}

	// Get members
	members, err := ranch.GetResourceSetMembers("test-set")
	if err != nil {
		t.Fatalf("GetResourceSetMembers failed: %v", err)
	}

	// Verify members match
	if len(members) != len(expectedMembers) {
		t.Errorf("Expected %d members, got %d", len(expectedMembers), len(members))
	}

	for i, expected := range expectedMembers {
		if members[i] != expected {
			t.Errorf("Member %d: expected '%s', got '%s'", i, expected, members[i])
		}
	}
}

// TestGetResourceSetMembers_NotFound verifies error for non-existent set
func TestGetResourceSetMembers_NotFound(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Try to get members from non-existent set
	_, err = ranch.GetResourceSetMembers("non-existent")
	if err == nil {
		t.Error("Expected error for non-existent resource set, got nil")
	}

	// Verify error message
	expectedErr := "resource set non-existent not found"
	if err.Error() != expectedErr {
		t.Errorf("Expected error '%s', got '%s'", expectedErr, err.Error())
	}
}

// TestGetResourceSetMembers_EmptyMembers verifies handling of set with no members
func TestGetResourceSetMembers_EmptyMembers(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Add a resource set with empty members
	ranch.resourceSets["empty-set"] = &ResourceSet{
		Type:        "empty-set",
		MemberTypes: []string{},
	}

	// Get members
	members, err := ranch.GetResourceSetMembers("empty-set")
	if err != nil {
		t.Fatalf("GetResourceSetMembers failed: %v", err)
	}

	// Verify empty slice is returned
	if len(members) != 0 {
		t.Errorf("Expected 0 members, got %d", len(members))
	}
}

// TestGetResourceSetMembers_SingleMember verifies set with one member
func TestGetResourceSetMembers_SingleMember(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Add a resource set with single member
	ranch.resourceSets["single-set"] = &ResourceSet{
		Type:        "single-set",
		MemberTypes: []string{"only-type"},
	}

	// Get members
	members, err := ranch.GetResourceSetMembers("single-set")
	if err != nil {
		t.Fatalf("GetResourceSetMembers failed: %v", err)
	}

	// Verify single member
	if len(members) != 1 {
		t.Errorf("Expected 1 member, got %d", len(members))
	}

	if members[0] != "only-type" {
		t.Errorf("Expected member 'only-type', got '%s'", members[0])
	}
}

// TestGetResourceSetMembers_ReturnsCopy verifies modifying returned slice doesn't affect internal state
func TestGetResourceSetMembers_ReturnsCopy(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Add a resource set
	ranch.resourceSets["test-set"] = &ResourceSet{
		Type:        "test-set",
		MemberTypes: []string{"type-a", "type-b"},
	}

	// Get members
	members, err := ranch.GetResourceSetMembers("test-set")
	if err != nil {
		t.Fatalf("GetResourceSetMembers failed: %v", err)
	}

	// Modify the returned slice
	originalLen := len(members)
	members = append(members, "type-c")

	// Get members again
	members2, err := ranch.GetResourceSetMembers("test-set")
	if err != nil {
		t.Fatalf("GetResourceSetMembers failed on second call: %v", err)
	}

	// Verify internal state wasn't modified
	if len(members2) != originalLen {
		t.Errorf("Internal state was modified: expected %d members, got %d", originalLen, len(members2))
	}
}

// TestHelpers_MultipleSets verifies helpers work with multiple sets
func TestHelpers_MultipleSets(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Add multiple resource sets
	ranch.resourceSets["set-1"] = &ResourceSet{
		Type:        "set-1",
		MemberTypes: []string{"type-a"},
	}
	ranch.resourceSets["set-2"] = &ResourceSet{
		Type:        "set-2",
		MemberTypes: []string{"type-b", "type-c"},
	}
	ranch.resourceSets["set-3"] = &ResourceSet{
		Type:        "set-3",
		MemberTypes: []string{"type-d", "type-e", "type-f"},
	}

	// Verify IsResourceSet for all sets
	if !ranch.IsResourceSet("set-1") {
		t.Error("Expected set-1 to be a resource set")
	}
	if !ranch.IsResourceSet("set-2") {
		t.Error("Expected set-2 to be a resource set")
	}
	if !ranch.IsResourceSet("set-3") {
		t.Error("Expected set-3 to be a resource set")
	}

	// Verify GetResourceSetMembers for all sets
	members1, err := ranch.GetResourceSetMembers("set-1")
	if err != nil || len(members1) != 1 {
		t.Errorf("Expected 1 member in set-1, got %d", len(members1))
	}

	members2, err := ranch.GetResourceSetMembers("set-2")
	if err != nil || len(members2) != 2 {
		t.Errorf("Expected 2 members in set-2, got %d", len(members2))
	}

	members3, err := ranch.GetResourceSetMembers("set-3")
	if err != nil || len(members3) != 3 {
		t.Errorf("Expected 3 members in set-3, got %d", len(members3))
	}

	// Verify non-existent set
	if ranch.IsResourceSet("set-4") {
		t.Error("Expected set-4 to not be a resource set")
	}
}

// TestHelpers_AfterSyncConfig verifies helpers work after config sync
func TestHelpers_AfterSyncConfig(t *testing.T) {
	configContent := `
resources:
  - type: type-a
    state: free
    names: ["res-a1"]
  - type: type-b
    state: free
    names: ["res-b1"]

resource_sets:
  - type: config-set
    resources:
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

	// Sync config
	if err := ranch.SyncConfig(configPath); err != nil {
		t.Fatalf("SyncConfig failed: %v", err)
	}

	// Verify helpers work with loaded config
	if !ranch.IsResourceSet("config-set") {
		t.Error("Expected config-set to be a resource set after sync")
	}

	members, err := ranch.GetResourceSetMembers("config-set")
	if err != nil {
		t.Fatalf("GetResourceSetMembers failed: %v", err)
	}

	expectedMembers := []string{"type-a", "type-b"}
	if len(members) != len(expectedMembers) {
		t.Errorf("Expected %d members, got %d", len(expectedMembers), len(members))
	}
}
