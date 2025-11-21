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
	"testing"
	"time"

	fakectrlruntimeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// TestNewRanchInitializesResourceSets verifies that NewRanch properly initializes the resourceSets map
func TestNewRanchInitializesResourceSets(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")

	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	if ranch.resourceSets == nil {
		t.Error("resourceSets map was not initialized")
	}

	if len(ranch.resourceSets) != 0 {
		t.Errorf("resourceSets should be empty initially, got %d entries", len(ranch.resourceSets))
	}
}

// TestResourceSetDataStructure verifies the ResourceSet struct can hold expected data
func TestResourceSetDataStructure(t *testing.T) {
	// Create a mock selection strategy
	mockStrategy := &mockSelectionStrategy{}

	// Create a ResourceSet
	rs := &ResourceSet{
		Type:              "test-set",
		MemberTypes:       []string{"type-1", "type-2", "type-3"},
		selectionStrategy: mockStrategy,
	}

	// Verify fields
	if rs.Type != "test-set" {
		t.Errorf("Expected Type 'test-set', got '%s'", rs.Type)
	}

	if len(rs.MemberTypes) != 3 {
		t.Errorf("Expected 3 member types, got %d", len(rs.MemberTypes))
	}

	expectedMembers := []string{"type-1", "type-2", "type-3"}
	for i, member := range rs.MemberTypes {
		if member != expectedMembers[i] {
			t.Errorf("Member %d: expected '%s', got '%s'", i, expectedMembers[i], member)
		}
	}

	if rs.selectionStrategy == nil {
		t.Error("selectionStrategy should not be nil")
	}
}

// TestResourceSetsMapOperations verifies basic map operations work correctly
func TestResourceSetsMapOperations(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")

	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Add resource sets to the map
	ranch.resourceSets["set-1"] = &ResourceSet{
		Type:        "set-1",
		MemberTypes: []string{"type-a", "type-b"},
	}

	ranch.resourceSets["set-2"] = &ResourceSet{
		Type:        "set-2",
		MemberTypes: []string{"type-c", "type-d", "type-e"},
	}

	// Verify retrieval
	set1, exists := ranch.resourceSets["set-1"]
	if !exists {
		t.Error("set-1 should exist in resourceSets map")
	}
	if set1.Type != "set-1" {
		t.Errorf("Expected set-1, got %s", set1.Type)
	}
	if len(set1.MemberTypes) != 2 {
		t.Errorf("Expected 2 members in set-1, got %d", len(set1.MemberTypes))
	}

	set2, exists := ranch.resourceSets["set-2"]
	if !exists {
		t.Error("set-2 should exist in resourceSets map")
	}
	if len(set2.MemberTypes) != 3 {
		t.Errorf("Expected 3 members in set-2, got %d", len(set2.MemberTypes))
	}

	// Verify non-existent set
	_, exists = ranch.resourceSets["non-existent"]
	if exists {
		t.Error("non-existent set should not exist in resourceSets map")
	}
}

// mockSelectionStrategy is a test implementation of SelectionStrategy
type mockSelectionStrategy struct {
	selectCalled   bool
	returnType     string
	returnError    error
	lastRanch      *Ranch
	lastMembers    []string
	lastState      string
}

func (m *mockSelectionStrategy) Select(ranch *Ranch, memberTypes []string, state string) (string, error) {
	m.selectCalled = true
	m.lastRanch = ranch
	m.lastMembers = memberTypes
	m.lastState = state
	return m.returnType, m.returnError
}

// TestSelectionStrategyInterface verifies the SelectionStrategy interface contract
func TestSelectionStrategyInterface(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")

	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Create mock strategy
	mockStrategy := &mockSelectionStrategy{
		returnType:  "selected-type",
		returnError: nil,
	}

	// Create ResourceSet with the strategy
	rs := &ResourceSet{
		Type:              "test-set",
		MemberTypes:       []string{"type-1", "type-2"},
		selectionStrategy: mockStrategy,
	}

	// Call the strategy
	selectedType, err := rs.selectionStrategy.Select(ranch, rs.MemberTypes, "free")

	// Verify the call was made
	if !mockStrategy.selectCalled {
		t.Error("Select method was not called")
	}

	// Verify parameters passed
	if mockStrategy.lastRanch != ranch {
		t.Error("Ranch parameter was not passed correctly")
	}

	if len(mockStrategy.lastMembers) != 2 {
		t.Errorf("Expected 2 member types passed, got %d", len(mockStrategy.lastMembers))
	}

	if mockStrategy.lastState != "free" {
		t.Errorf("Expected state 'free', got '%s'", mockStrategy.lastState)
	}

	// Verify return values
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	if selectedType != "selected-type" {
		t.Errorf("Expected 'selected-type', got '%s'", selectedType)
	}
}

// TestResourceSetInMemoryOnly verifies that resource sets are truly in-memory only
func TestResourceSetInMemoryOnly(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")

	// Create first ranch and add a resource set
	ranch1, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	ranch1.resourceSets["ephemeral-set"] = &ResourceSet{
		Type:        "ephemeral-set",
		MemberTypes: []string{"type-1"},
	}

	// Verify the set exists in ranch1
	if _, exists := ranch1.resourceSets["ephemeral-set"]; !exists {
		t.Error("Set should exist in ranch1")
	}

	// Create second ranch with same storage
	ranch2, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Verify the set does NOT exist in ranch2 (proving it's not persisted)
	if _, exists := ranch2.resourceSets["ephemeral-set"]; exists {
		t.Error("Set should not exist in ranch2 - resource sets should not be persisted")
	}

	// Verify ranch2 has an empty but initialized map
	if ranch2.resourceSets == nil {
		t.Error("ranch2.resourceSets should be initialized")
	}

	if len(ranch2.resourceSets) != 0 {
		t.Error("ranch2.resourceSets should be empty")
	}
}

// TestResourceSetModification verifies resource sets can be modified in-memory
func TestResourceSetModification(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")

	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Add a resource set
	ranch.resourceSets["mutable-set"] = &ResourceSet{
		Type:        "mutable-set",
		MemberTypes: []string{"type-1"},
	}

	// Modify the resource set
	rs := ranch.resourceSets["mutable-set"]
	rs.MemberTypes = append(rs.MemberTypes, "type-2", "type-3")

	// Verify modification persisted in memory
	if len(ranch.resourceSets["mutable-set"].MemberTypes) != 3 {
		t.Errorf("Expected 3 members after modification, got %d", len(ranch.resourceSets["mutable-set"].MemberTypes))
	}

	// Delete a resource set
	delete(ranch.resourceSets, "mutable-set")

	// Verify deletion
	if _, exists := ranch.resourceSets["mutable-set"]; exists {
		t.Error("Set should be deleted from map")
	}
}

// TestResourceSetWithNilStrategy verifies ResourceSet can be created without a strategy
func TestResourceSetWithNilStrategy(t *testing.T) {
	// This is valid - strategy will be assigned later during config sync
	rs := &ResourceSet{
		Type:              "incomplete-set",
		MemberTypes:       []string{"type-1"},
		selectionStrategy: nil,
	}

	if rs.selectionStrategy != nil {
		t.Error("Strategy should be nil for incomplete resource set")
	}

	// Later, strategy can be assigned
	rs.selectionStrategy = &mockSelectionStrategy{returnType: "type-1"}

	if rs.selectionStrategy == nil {
		t.Error("Strategy should now be assigned")
	}
}

// TestRanchNowFunction verifies that now() function is properly initialized
func TestRanchNowFunction(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")

	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Verify now function is initialized
	if ranch.now == nil {
		t.Error("now function should be initialized")
	}

	// Call now() and verify it returns a valid time
	now := ranch.now()
	if now.Time.IsZero() {
		t.Error("now() should return non-zero time")
	}
}

// BenchmarkResourceSetMapAccess benchmarks resource set lookups
func BenchmarkResourceSetMapAccess(b *testing.B) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")

	ranch, _ := NewRanch("", storage, time.Minute)

	// Populate with some resource sets
	for i := 0; i < 100; i++ {
		ranch.resourceSets[string(rune(i))] = &ResourceSet{
			Type:        string(rune(i)),
			MemberTypes: []string{"type-1", "type-2"},
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ranch.resourceSets["50"]
	}
}
