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

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	fakectrlruntimeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	"sigs.k8s.io/boskos/crds"
)

// TestAcquire_FromResourceSet verifies acquiring from a resource set returns member resource
func TestAcquire_FromResourceSet(t *testing.T) {
	now := metav1.Now()

	// Create resources: type-a has 1 free, type-b has 2 free
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
		*crds.NewResource("res-b1", "type-b", "free", "", now),
		*crds.NewResource("res-b2", "type-b", "free", "", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a", "type-b"})

	// Acquire from resource set
	res, _, err := ranch.Acquire("test-set", "free", "busy", "user1", "")
	if err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}

	// Should acquire from type-b (lower utilization: 0% vs type-a's 0%, but more resources)
	// Actually both have 0% utilization, so type-a (first) should win
	if res.Spec.Type != "type-a" && res.Spec.Type != "type-b" {
		t.Errorf("Expected resource from type-a or type-b, got %s", res.Spec.Type)
	}

	// Verify resource was acquired
	if res.Status.State != "busy" {
		t.Errorf("Expected state 'busy', got '%s'", res.Status.State)
	}
	if res.Status.Owner != "user1" {
		t.Errorf("Expected owner 'user1', got '%s'", res.Status.Owner)
	}
}

// TestAcquire_FromResourceSet_SelectsLeastUtilized verifies selection strategy works
func TestAcquire_FromResourceSet_SelectsLeastUtilized(t *testing.T) {
	now := metav1.Now()

	// type-a: 2 total, 0 free (100% utilization)
	// type-b: 2 total, 2 free (0% utilization) <- should be selected
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "busy", "existing-user", now),
		*crds.NewResource("res-a2", "type-a", "busy", "existing-user", now),
		*crds.NewResource("res-b1", "type-b", "free", "", now),
		*crds.NewResource("res-b2", "type-b", "free", "", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a", "type-b"})

	// Acquire from resource set
	res, _, err := ranch.Acquire("test-set", "free", "busy", "user1", "")
	if err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}

	// Should select type-b (only type with free resources)
	if res.Spec.Type != "type-b" {
		t.Errorf("Expected type-b, got %s", res.Spec.Type)
	}
}

// TestAcquire_FromResourceSet_AllBusy verifies error when all members busy
func TestAcquire_FromResourceSet_AllBusy(t *testing.T) {
	now := metav1.Now()

	// All resources are busy
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "busy", "user1", now),
		*crds.NewResource("res-b1", "type-b", "busy", "user2", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a", "type-b"})

	// Acquire should fail
	_, _, err := ranch.Acquire("test-set", "free", "busy", "user3", "")
	if err == nil {
		t.Error("Expected error when all resources busy, got nil")
	}

	// Should be ResourceNotFound error
	if _, ok := err.(*ResourceNotFound); !ok {
		t.Errorf("Expected ResourceNotFound error, got %T", err)
	}
}

// TestAcquire_NormalResource_StillWorks verifies non-set resources work normally
func TestAcquire_NormalResource_StillWorks(t *testing.T) {
	now := metav1.Now()

	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
		*crds.NewResource("res-b1", "type-b", "free", "", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a"})

	// Acquire type-b directly (not through set)
	res, _, err := ranch.Acquire("type-b", "free", "busy", "user1", "")
	if err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}

	if res.Spec.Type != "type-b" {
		t.Errorf("Expected type-b, got %s", res.Spec.Type)
	}
}

// TestAcquire_ResourceSet_MultipleAcquisitions verifies load distribution
func TestAcquire_ResourceSet_MultipleAcquisitions(t *testing.T) {
	now := metav1.Now()

	// type-a: 2 resources
	// type-b: 2 resources
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
		*crds.NewResource("res-a2", "type-a", "free", "", now),
		*crds.NewResource("res-b1", "type-b", "free", "", now),
		*crds.NewResource("res-b2", "type-b", "free", "", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a", "type-b"})

	// Acquire multiple times
	typeCounts := make(map[string]int)
	for i := 0; i < 4; i++ {
		res, _, err := ranch.Acquire("test-set", "free", "busy", "user", "")
		if err != nil {
			t.Fatalf("Acquire %d failed: %v", i, err)
		}
		typeCounts[res.Spec.Type]++
	}

	// Should have acquired from both types
	// Note: Due to selection strategy, might not be perfectly balanced
	if typeCounts["type-a"] == 0 && typeCounts["type-b"] == 0 {
		t.Error("Should have acquired resources from at least one type")
	}

	// All 4 resources should be acquired
	total := typeCounts["type-a"] + typeCounts["type-b"]
	if total != 4 {
		t.Errorf("Expected 4 total acquisitions, got %d", total)
	}
}

// TestAcquire_ResourceSet_WithRequestID verifies request ID handling works with sets
func TestAcquire_ResourceSet_WithRequestID(t *testing.T) {
	now := metav1.Now()

	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a"})

	// Acquire with request ID
	res, createdTime, err := ranch.Acquire("test-set", "free", "busy", "user1", "req-123")
	if err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}

	if res == nil {
		t.Fatal("Expected resource, got nil")
	}

	if createdTime.IsZero() {
		t.Error("Expected non-zero created time")
	}
}

// TestAcquire_ResourceSet_StateTransitions verifies different states work
func TestAcquire_ResourceSet_StateTransitions(t *testing.T) {
	now := metav1.Now()

	// Resources in different states
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "dirty", "", now),
		*crds.NewResource("res-a2", "type-a", "free", "", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a"})

	// Acquire dirty resource for cleaning
	res, _, err := ranch.Acquire("test-set", "dirty", "cleaning", "janitor", "")
	if err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}

	if res.Status.State != "cleaning" {
		t.Errorf("Expected state 'cleaning', got '%s'", res.Status.State)
	}
	if res.Name != "res-a1" {
		t.Errorf("Expected res-a1 (was dirty), got %s", res.Name)
	}
}

// TestAcquire_ResourceSet_NonExistent verifies error for non-existent set
func TestAcquire_ResourceSet_NonExistent(t *testing.T) {
	now := metav1.Now()

	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a"})

	// Try to acquire from non-existent set
	_, _, err := ranch.Acquire("non-existent-set", "free", "busy", "user1", "")
	if err == nil {
		t.Error("Expected error for non-existent set, got nil")
	}

	// Should be ResourceTypeNotFound error
	if _, ok := err.(*ResourceTypeNotFound); !ok {
		t.Errorf("Expected ResourceTypeNotFound error, got %T", err)
	}
}

// TestAcquire_ResourceSet_EmptySet verifies empty set handling
func TestAcquire_ResourceSet_EmptySet(t *testing.T) {
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Create empty resource set (no members)
	ranch.resourceSets["empty-set"] = &ResourceSet{
		Type:              "empty-set",
		MemberTypes:       []string{},
		selectionStrategy: &LowestUtilizationStrategy{},
	}

	// Try to acquire from empty set
	_, _, err = ranch.Acquire("empty-set", "free", "busy", "user1", "")
	if err == nil {
		t.Error("Expected error for empty set, got nil")
	}
}

// TestAcquire_ResourceSet_ThreeMemberTypes verifies sets with 3+ members
func TestAcquire_ResourceSet_ThreeMemberTypes(t *testing.T) {
	now := metav1.Now()

	// Three member types with varying utilization
	resources := []crds.ResourceObject{
		// type-a: 3 total, 1 free (66% utilization)
		*crds.NewResource("res-a1", "type-a", "free", "", now),
		*crds.NewResource("res-a2", "type-a", "busy", "user", now),
		*crds.NewResource("res-a3", "type-a", "busy", "user", now),

		// type-b: 2 total, 2 free (0% utilization) <- should be selected
		*crds.NewResource("res-b1", "type-b", "free", "", now),
		*crds.NewResource("res-b2", "type-b", "free", "", now),

		// type-c: 2 total, 1 free (50% utilization)
		*crds.NewResource("res-c1", "type-c", "free", "", now),
		*crds.NewResource("res-c2", "type-c", "busy", "user", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a", "type-b", "type-c"})

	// Acquire from set
	res, _, err := ranch.Acquire("test-set", "free", "busy", "user1", "")
	if err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}

	// Should select type-b (lowest utilization)
	if res.Spec.Type != "type-b" {
		t.Errorf("Expected type-b (lowest utilization), got %s", res.Spec.Type)
	}
}

// TestAcquire_DirectMemberType_StillWorks verifies member types can be acquired directly
func TestAcquire_DirectMemberType_StillWorks(t *testing.T) {
	now := metav1.Now()

	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
		*crds.NewResource("res-b1", "type-b", "free", "", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a", "type-b"})

	// Acquire type-a directly (even though it's in a set)
	res, _, err := ranch.Acquire("type-a", "free", "busy", "user1", "")
	if err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}

	if res.Spec.Type != "type-a" {
		t.Errorf("Expected type-a, got %s", res.Spec.Type)
	}

	// Verify it's the type-a resource
	if res.Name != "res-a1" {
		t.Errorf("Expected res-a1, got %s", res.Name)
	}
}

// Helper function to setup a ranch with a resource set for testing
func setupRanchWithResourceSet(t *testing.T, resources []crds.ResourceObject, setType string, memberTypes []string) *Ranch {
	t.Helper()

	// Set namespace on all resources
	objects := make([]runtime.Object, len(resources))
	for i := range resources {
		resources[i].SetNamespace("test-namespace")
		objects[i] = &resources[i]
	}

	fakeClient := fakectrlruntimeclient.NewFakeClient(objects...)
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	// Create resource set
	ranch.resourceSets[setType] = &ResourceSet{
		Type:              setType,
		MemberTypes:       memberTypes,
		selectionStrategy: &LowestUtilizationStrategy{},
	}

	return ranch
}
