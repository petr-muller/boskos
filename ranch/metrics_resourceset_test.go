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

// TestMetric_ResourceSetType_NotFound verifies resource set types don't have metrics
func TestMetric_ResourceSetType_NotFound(t *testing.T) {
	now := metav1.Now()

	// Create resources with member types, not set type
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
		*crds.NewResource("res-b1", "type-b", "busy", "user1", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a", "type-b"})

	// Try to get metrics for the resource set type
	_, err := ranch.Metric("test-set")

	// Should return ResourceNotFound since no resources have type "test-set"
	if err == nil {
		t.Error("Expected error for resource set type metrics, got nil")
	}

	if _, ok := err.(*ResourceNotFound); !ok {
		t.Errorf("Expected ResourceNotFound error, got %T", err)
	}
}

// TestMetric_MemberType_Works verifies member types have normal metrics
func TestMetric_MemberType_Works(t *testing.T) {
	now := metav1.Now()

	// Create resources with member types
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
		*crds.NewResource("res-a2", "type-a", "busy", "user1", now),
		*crds.NewResource("res-b1", "type-b", "free", "", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a", "type-b"})

	// Get metrics for member type
	metric, err := ranch.Metric("type-a")
	if err != nil {
		t.Fatalf("Metric failed: %v", err)
	}

	// Verify metrics
	if metric.Type != "type-a" {
		t.Errorf("Expected metric type 'type-a', got '%s'", metric.Type)
	}

	if metric.Current["free"] != 1 {
		t.Errorf("Expected 1 free resource, got %d", metric.Current["free"])
	}

	if metric.Current["busy"] != 1 {
		t.Errorf("Expected 1 busy resource, got %d", metric.Current["busy"])
	}

	if metric.Owners["user1"] != 1 {
		t.Errorf("Expected 1 resource owned by user1, got %d", metric.Owners["user1"])
	}
}

// TestAllMetrics_ExcludesResourceSets verifies resource sets don't appear in AllMetrics
func TestAllMetrics_ExcludesResourceSets(t *testing.T) {
	now := metav1.Now()

	// Create resources with member types
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
		*crds.NewResource("res-b1", "type-b", "free", "", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a", "type-b"})

	// Get all metrics
	metrics, err := ranch.AllMetrics()
	if err != nil {
		t.Fatalf("AllMetrics failed: %v", err)
	}

	// Should have metrics for type-a and type-b, but NOT test-set
	foundTypes := make(map[string]bool)
	for _, m := range metrics {
		foundTypes[m.Type] = true
	}

	if !foundTypes["type-a"] {
		t.Error("Expected type-a in metrics")
	}

	if !foundTypes["type-b"] {
		t.Error("Expected type-b in metrics")
	}

	if foundTypes["test-set"] {
		t.Error("Resource set type should not appear in AllMetrics")
	}

	// Should have exactly 2 metric entries
	if len(metrics) != 2 {
		t.Errorf("Expected 2 metric entries, got %d", len(metrics))
	}
}

// TestAcquisition_IncrementsMetrics_ForMemberType verifies acquisition from set tracks member metrics
func TestAcquisition_IncrementsMetrics_ForMemberType(t *testing.T) {
	now := metav1.Now()

	// Create resources: type-a has higher utilization, type-b should be selected
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "busy", "existing", now),
		*crds.NewResource("res-a2", "type-a", "free", "", now),
		*crds.NewResource("res-b1", "type-b", "free", "", now),
		*crds.NewResource("res-b2", "type-b", "free", "", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a", "type-b"})

	// Get initial metrics for type-b
	metricBefore, err := ranch.Metric("type-b")
	if err != nil {
		t.Fatalf("Initial Metric failed: %v", err)
	}

	initialFree := metricBefore.Current["free"]
	initialBusy := metricBefore.Current["busy"]

	// Acquire from resource set (should select type-b due to lower utilization)
	res, _, err := ranch.Acquire("test-set", "free", "busy", "user1", "")
	if err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}

	// Verify it acquired from type-b
	if res.Spec.Type != "type-b" {
		t.Errorf("Expected type-b to be selected, got %s", res.Spec.Type)
	}

	// Get updated metrics for type-b
	metricAfter, err := ranch.Metric("type-b")
	if err != nil {
		t.Fatalf("Post-acquire Metric failed: %v", err)
	}

	// Verify metrics changed for type-b (member type), not test-set
	if metricAfter.Current["free"] != initialFree-1 {
		t.Errorf("Expected free count to decrease by 1, was %d, now %d", initialFree, metricAfter.Current["free"])
	}

	if metricAfter.Current["busy"] != initialBusy+1 {
		t.Errorf("Expected busy count to increase by 1, was %d, now %d", initialBusy, metricAfter.Current["busy"])
	}

	if metricAfter.Owners["user1"] != 1 {
		t.Errorf("Expected 1 resource owned by user1, got %d", metricAfter.Owners["user1"])
	}
}

// TestMetrics_MultipleAcquisitions_TracksMemberTypes verifies metrics track actual member acquisitions
func TestMetrics_MultipleAcquisitions_TracksMemberTypes(t *testing.T) {
	now := metav1.Now()

	// Create balanced resources
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
		*crds.NewResource("res-a2", "type-a", "free", "", now),
		*crds.NewResource("res-b1", "type-b", "free", "", now),
		*crds.NewResource("res-b2", "type-b", "free", "", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a", "type-b"})

	// Acquire all resources from set
	for i := 0; i < 4; i++ {
		_, _, err := ranch.Acquire("test-set", "free", "busy", "user", "")
		if err != nil {
			t.Fatalf("Acquire %d failed: %v", i, err)
		}
	}

	// Get metrics for both member types
	metricA, err := ranch.Metric("type-a")
	if err != nil {
		t.Fatalf("Metric for type-a failed: %v", err)
	}

	metricB, err := ranch.Metric("type-b")
	if err != nil {
		t.Fatalf("Metric for type-b failed: %v", err)
	}

	// All resources should now be busy
	if metricA.Current["busy"] != 2 {
		t.Errorf("Expected 2 busy resources in type-a, got %d", metricA.Current["busy"])
	}

	if metricB.Current["busy"] != 2 {
		t.Errorf("Expected 2 busy resources in type-b, got %d", metricB.Current["busy"])
	}

	// AllMetrics should reflect the member types
	allMetrics, err := ranch.AllMetrics()
	if err != nil {
		t.Fatalf("AllMetrics failed: %v", err)
	}

	// Verify total busy count across all types
	totalBusy := 0
	for _, m := range allMetrics {
		totalBusy += m.Current["busy"]
	}

	if totalBusy != 4 {
		t.Errorf("Expected 4 total busy resources, got %d", totalBusy)
	}
}

// TestMetrics_ResourceSetNotInAllMetrics verifies resource sets never appear even after acquisitions
func TestMetrics_ResourceSetNotInAllMetrics(t *testing.T) {
	now := metav1.Now()

	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
	}

	ranch := setupRanchWithResourceSet(t, resources, "test-set", []string{"type-a"})

	// Acquire from resource set
	_, _, err := ranch.Acquire("test-set", "free", "busy", "user1", "")
	if err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}

	// Get all metrics
	allMetrics, err := ranch.AllMetrics()
	if err != nil {
		t.Fatalf("AllMetrics failed: %v", err)
	}

	// Verify test-set is not in metrics
	for _, m := range allMetrics {
		if m.Type == "test-set" {
			t.Error("Resource set type should never appear in AllMetrics, even after acquisitions")
		}
	}

	// Verify only type-a appears
	if len(allMetrics) != 1 {
		t.Errorf("Expected 1 metric entry (type-a), got %d", len(allMetrics))
	}

	if allMetrics[0].Type != "type-a" {
		t.Errorf("Expected metric for type-a, got %s", allMetrics[0].Type)
	}
}

// TestMetrics_MultipleSets_OnlyMemberTypesTracked verifies multiple sets don't pollute metrics
func TestMetrics_MultipleSets_OnlyMemberTypesTracked(t *testing.T) {
	now := metav1.Now()

	// Create resources for multiple sets
	resources := []crds.ResourceObject{
		*crds.NewResource("res-a1", "type-a", "free", "", now),
		*crds.NewResource("res-b1", "type-b", "free", "", now),
		*crds.NewResource("res-c1", "type-c", "free", "", now),
	}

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

	// Create multiple resource sets
	ranch.resourceSets["set-1"] = &ResourceSet{
		Type:              "set-1",
		MemberTypes:       []string{"type-a", "type-b"},
		selectionStrategy: &LowestUtilizationStrategy{},
	}
	ranch.resourceSets["set-2"] = &ResourceSet{
		Type:              "set-2",
		MemberTypes:       []string{"type-b", "type-c"},
		selectionStrategy: &LowestUtilizationStrategy{},
	}

	// Get all metrics
	allMetrics, err := ranch.AllMetrics()
	if err != nil {
		t.Fatalf("AllMetrics failed: %v", err)
	}

	// Should only have member types, not set types
	foundTypes := make(map[string]bool)
	for _, m := range allMetrics {
		foundTypes[m.Type] = true
	}

	// Verify member types present
	if !foundTypes["type-a"] || !foundTypes["type-b"] || !foundTypes["type-c"] {
		t.Error("Expected all member types in metrics")
	}

	// Verify set types NOT present
	if foundTypes["set-1"] || foundTypes["set-2"] {
		t.Error("Resource set types should not appear in metrics")
	}

	// Should have exactly 3 entries (the member types)
	if len(allMetrics) != 3 {
		t.Errorf("Expected 3 metric entries (member types), got %d", len(allMetrics))
	}
}
