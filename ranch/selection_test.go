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

// TestLowestUtilizationStrategy_SelectsLeastUtilized verifies the strategy picks the type with most availability
func TestLowestUtilizationStrategy_SelectsLeastUtilized(t *testing.T) {
	now := metav1.Now()

	// Create test resources:
	// type-a: 3 total, 1 free (66% utilization)
	// type-b: 4 total, 3 free (25% utilization) <- should be selected
	// type-c: 2 total, 1 free (50% utilization)
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
		*crds.NewResource("res-a2", "type-a", "busy", "user1", now),
		*crds.NewResource("res-a3", "type-a", "busy", "user2", now),

		*crds.NewResource("res-b1", "type-b", "free", "", now),
		*crds.NewResource("res-b2", "type-b", "free", "", now),
		*crds.NewResource("res-b3", "type-b", "free", "", now),
		*crds.NewResource("res-b4", "type-b", "busy", "user3", now),

		*crds.NewResource("res-c1", "type-c", "free", "", now),
		*crds.NewResource("res-c2", "type-c", "busy", "user4", now),
	}

	fakeClient := fakectrlruntimeclient.NewFakeClient(toClientObjects(resources)...)
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	strategy := &LowestUtilizationStrategy{}
	memberTypes := []string{"type-a", "type-b", "type-c"}

	selected, err := strategy.Select(ranch, memberTypes, "free")
	if err != nil {
		t.Fatalf("Select failed: %v", err)
	}

	if selected != "type-b" {
		t.Errorf("Expected type-b (25%% utilization), got %s", selected)
	}
}

// TestLowestUtilizationStrategy_AllBusy verifies error when no resources available
func TestLowestUtilizationStrategy_AllBusy(t *testing.T) {
	now := metav1.Now()

	// All resources are busy
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "busy", "user1", now),
		*crds.NewResource("res-a2", "type-a", "busy", "user2", now),
		*crds.NewResource("res-b1", "type-b", "busy", "user3", now),
	}

	fakeClient := fakectrlruntimeclient.NewFakeClient(toClientObjects(resources)...)
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	strategy := &LowestUtilizationStrategy{}
	memberTypes := []string{"type-a", "type-b"}

	_, err = strategy.Select(ranch, memberTypes, "free")
	if err == nil {
		t.Error("Expected error when all resources busy, got nil")
	}
}

// TestLowestUtilizationStrategy_OnlyOneTypeAvailable verifies selection when only one type has resources
func TestLowestUtilizationStrategy_OnlyOneTypeAvailable(t *testing.T) {
	now := metav1.Now()

	// Only type-a has free resources
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
		*crds.NewResource("res-b1", "type-b", "busy", "user1", now),
		*crds.NewResource("res-c1", "type-c", "dirty", "", now),
	}

	fakeClient := fakectrlruntimeclient.NewFakeClient(toClientObjects(resources)...)
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	strategy := &LowestUtilizationStrategy{}
	memberTypes := []string{"type-a", "type-b", "type-c"}

	selected, err := strategy.Select(ranch, memberTypes, "free")
	if err != nil {
		t.Fatalf("Select failed: %v", err)
	}

	if selected != "type-a" {
		t.Errorf("Expected type-a (only type with free resources), got %s", selected)
	}
}

// TestLowestUtilizationStrategy_TieBreaking verifies first type wins when utilizations are equal
func TestLowestUtilizationStrategy_TieBreaking(t *testing.T) {
	now := metav1.Now()

	// Both types have same utilization (50%)
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
		*crds.NewResource("res-a2", "type-a", "busy", "user1", now),

		*crds.NewResource("res-b1", "type-b", "free", "", now),
		*crds.NewResource("res-b2", "type-b", "busy", "user2", now),
	}

	fakeClient := fakectrlruntimeclient.NewFakeClient(toClientObjects(resources)...)
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	strategy := &LowestUtilizationStrategy{}
	memberTypes := []string{"type-a", "type-b"}

	selected, err := strategy.Select(ranch, memberTypes, "free")
	if err != nil {
		t.Fatalf("Select failed: %v", err)
	}

	// Should select type-a (first in list)
	if selected != "type-a" {
		t.Errorf("Expected type-a (first with equal utilization), got %s", selected)
	}
}

// TestLowestUtilizationStrategy_NonExistentMemberTypes verifies handling of types with no resources
func TestLowestUtilizationStrategy_NonExistentMemberTypes(t *testing.T) {
	now := metav1.Now()

	// Only type-a exists, type-b and type-c don't have any resources
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
	}

	fakeClient := fakectrlruntimeclient.NewFakeClient(toClientObjects(resources)...)
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	strategy := &LowestUtilizationStrategy{}
	memberTypes := []string{"type-a", "type-b", "type-c"}

	selected, err := strategy.Select(ranch, memberTypes, "free")
	if err != nil {
		t.Fatalf("Select failed: %v", err)
	}

	if selected != "type-a" {
		t.Errorf("Expected type-a (only existing type), got %s", selected)
	}
}

// TestLowestUtilizationStrategy_EmptyMemberTypes verifies error when no member types provided
func TestLowestUtilizationStrategy_EmptyMemberTypes(t *testing.T) {
	now := metav1.Now()

	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
	}

	fakeClient := fakectrlruntimeclient.NewFakeClient(toClientObjects(resources)...)
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	strategy := &LowestUtilizationStrategy{}
	memberTypes := []string{}

	_, err = strategy.Select(ranch, memberTypes, "free")
	if err == nil {
		t.Error("Expected error when memberTypes is empty, got nil")
	}
}

// TestLowestUtilizationStrategy_StateFiltering verifies only resources in requested state are considered
func TestLowestUtilizationStrategy_StateFiltering(t *testing.T) {
	now := metav1.Now()

	// type-a: 3 total, 2 dirty, 1 busy (0% free utilization - 0 free)
	// type-b: 2 total, 1 dirty, 1 free (50% dirty utilization - should be selected for dirty state)
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "dirty", "", now),
		*crds.NewResource("res-a2", "type-a", "dirty", "", now),
		*crds.NewResource("res-a3", "type-a", "busy", "user1", now),

		*crds.NewResource("res-b1", "type-b", "dirty", "", now),
		*crds.NewResource("res-b2", "type-b", "free", "", now),
	}

	fakeClient := fakectrlruntimeclient.NewFakeClient(toClientObjects(resources)...)
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	strategy := &LowestUtilizationStrategy{}
	memberTypes := []string{"type-a", "type-b"}

	// Request dirty state
	selected, err := strategy.Select(ranch, memberTypes, "dirty")
	if err != nil {
		t.Fatalf("Select failed: %v", err)
	}

	// type-a has 2 dirty (66% dirty availability), type-b has 1 dirty (50% dirty availability)
	// type-a should be selected for dirty state
	if selected != "type-a" {
		t.Errorf("Expected type-a (more dirty resources), got %s", selected)
	}
}

// TestLowestUtilizationStrategy_IgnoresOwnedResources verifies owned resources not counted as available
func TestLowestUtilizationStrategy_IgnoresOwnedResources(t *testing.T) {
	now := metav1.Now()

	// type-a: 2 total, 1 free with owner, 1 free without owner (50% available)
	// type-b: 2 total, 2 free without owner (100% available) <- should be selected
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
		*crds.NewResource("res-a2", "type-a", "free", "user1", now), // Has owner, not available

		*crds.NewResource("res-b1", "type-b", "free", "", now),
		*crds.NewResource("res-b2", "type-b", "free", "", now),
	}

	fakeClient := fakectrlruntimeclient.NewFakeClient(toClientObjects(resources)...)
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	strategy := &LowestUtilizationStrategy{}
	memberTypes := []string{"type-a", "type-b"}

	selected, err := strategy.Select(ranch, memberTypes, "free")
	if err != nil {
		t.Fatalf("Select failed: %v", err)
	}

	if selected != "type-b" {
		t.Errorf("Expected type-b (more unowned free resources), got %s", selected)
	}
}

// TestLowestUtilizationStrategy_MultipleStates verifies strategy works with different states
func TestLowestUtilizationStrategy_MultipleStates(t *testing.T) {
	now := metav1.Now()

	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "cleaning", "", now),
		*crds.NewResource("res-a2", "type-a", "dirty", "", now),

		*crds.NewResource("res-b1", "type-b", "cleaning", "", now),
		*crds.NewResource("res-b2", "type-b", "cleaning", "", now),
		*crds.NewResource("res-b3", "type-b", "dirty", "", now),
	}

	fakeClient := fakectrlruntimeclient.NewFakeClient(toClientObjects(resources)...)
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	strategy := &LowestUtilizationStrategy{}
	memberTypes := []string{"type-a", "type-b"}

	// Request cleaning state
	selected, err := strategy.Select(ranch, memberTypes, "cleaning")
	if err != nil {
		t.Fatalf("Select failed: %v", err)
	}

	// type-b has more cleaning resources
	if selected != "type-b" {
		t.Errorf("Expected type-b (more cleaning resources), got %s", selected)
	}
}

// Helper function to convert ResourceObject slice to runtime.Object slice for fake client
func toClientObjects(resources []crds.ResourceObject) []runtime.Object {
	objects := make([]runtime.Object, len(resources))
	for i := range resources {
		// Set namespace to match what Storage expects
		resources[i].SetNamespace("test-namespace")
		objects[i] = &resources[i]
	}
	return objects
}
