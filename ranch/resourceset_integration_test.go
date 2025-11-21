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

// TestResourceSet_EndToEnd_CompleteFlow verifies full resource set lifecycle
func TestResourceSet_EndToEnd_CompleteFlow(t *testing.T) {
	// Step 1: Create config with resource set
	configContent := `
resources:
  - type: aws-1-quota
    state: free
    names:
      - aws-1-slice-1
      - aws-1-slice-2
  - type: aws-2-quota
    state: free
    names:
      - aws-2-slice-1
      - aws-2-slice-2
      - aws-2-slice-3

resource_sets:
  - type: aws-cps
    resources:
      - name: aws-1-quota
      - name: aws-2-quota
`
	configPath := createTempConfigFile(t, configContent)
	defer os.Remove(configPath)

	// Step 2: Initialize Ranch and sync config
	fakeClient := fakectrlruntimeclient.NewFakeClient()
	storage := NewStorage(context.Background(), fakeClient, "test-namespace")
	ranch, err := NewRanch("", storage, time.Minute)
	if err != nil {
		t.Fatalf("NewRanch failed: %v", err)
	}

	if err := ranch.SyncConfig(configPath); err != nil {
		t.Fatalf("SyncConfig failed: %v", err)
	}

	// Step 3: Verify resource set was loaded
	if !ranch.IsResourceSet("aws-cps") {
		t.Fatal("Resource set 'aws-cps' should exist after config sync")
	}

	members, err := ranch.GetResourceSetMembers("aws-cps")
	if err != nil {
		t.Fatalf("GetResourceSetMembers failed: %v", err)
	}

	expectedMembers := []string{"aws-1-quota", "aws-2-quota"}
	if len(members) != len(expectedMembers) {
		t.Errorf("Expected %d members, got %d", len(expectedMembers), len(members))
	}

	// Step 4: Verify metrics show member types, not set type
	allMetrics, err := ranch.AllMetrics()
	if err != nil {
		t.Fatalf("AllMetrics failed: %v", err)
	}

	foundSetType := false
	foundMemberTypes := 0
	for _, m := range allMetrics {
		if m.Type == "aws-cps" {
			foundSetType = true
		}
		if m.Type == "aws-1-quota" || m.Type == "aws-2-quota" {
			foundMemberTypes++
		}
	}

	if foundSetType {
		t.Error("Resource set type should not appear in metrics")
	}

	if foundMemberTypes != 2 {
		t.Errorf("Expected 2 member types in metrics, found %d", foundMemberTypes)
	}

	// Step 5: Acquire from resource set
	// Should select aws-2-quota (lower utilization: 0% vs aws-1-quota's 0%, but more resources)
	res1, _, err := ranch.Acquire("aws-cps", "free", "busy", "test-job-1", "")
	if err != nil {
		t.Fatalf("First acquire failed: %v", err)
	}

	// Verify we got a member type, not the set type
	if res1.Spec.Type != "aws-1-quota" && res1.Spec.Type != "aws-2-quota" {
		t.Errorf("Expected member type, got %s", res1.Spec.Type)
	}

	// Verify resource state
	if res1.Status.State != "busy" {
		t.Errorf("Expected state 'busy', got '%s'", res1.Status.State)
	}
	if res1.Status.Owner != "test-job-1" {
		t.Errorf("Expected owner 'test-job-1', got '%s'", res1.Status.Owner)
	}

	// Step 6: Acquire multiple times to see load distribution
	acquiredTypes := make(map[string]int)
	acquiredTypes[res1.Spec.Type]++

	// Acquire 4 more resources (5 total, should get from both types)
	for i := 2; i <= 5; i++ {
		res, _, err := ranch.Acquire("aws-cps", "free", "busy", "test-job", "")
		if err != nil {
			t.Fatalf("Acquire %d failed: %v", i, err)
		}
		acquiredTypes[res.Spec.Type]++
	}

	// Should have acquired from both types
	if len(acquiredTypes) != 2 {
		t.Errorf("Expected acquisitions from 2 types, got %d", len(acquiredTypes))
	}

	// Step 7: Verify metrics reflect actual acquisitions
	metric1, err := ranch.Metric("aws-1-quota")
	if err != nil {
		t.Fatalf("Metric for aws-1-quota failed: %v", err)
	}

	metric2, err := ranch.Metric("aws-2-quota")
	if err != nil {
		t.Fatalf("Metric for aws-2-quota failed: %v", err)
	}

	// All aws-1-quota resources should be busy (2 total)
	if metric1.Current["busy"] != 2 {
		t.Errorf("Expected all 2 aws-1-quota resources busy, got %d", metric1.Current["busy"])
	}

	// 3 out of 3 aws-2-quota resources should be busy
	if metric2.Current["busy"] != 3 {
		t.Errorf("Expected 3 aws-2-quota resources busy, got %d", metric2.Current["busy"])
	}

	// Step 8: Release a resource
	err = ranch.Release(res1.Name, "dirty", "test-job-1")
	if err != nil {
		t.Fatalf("Release failed: %v", err)
	}

	// Step 9: Verify resource state changed
	released, err := ranch.Storage.GetResource(res1.Name)
	if err != nil {
		t.Fatalf("GetResource after release failed: %v", err)
	}

	if released.Status.State != "dirty" {
		t.Errorf("Expected state 'dirty' after release, got '%s'", released.Status.State)
	}

	if released.Status.Owner != "" {
		t.Errorf("Expected empty owner after release, got '%s'", released.Status.Owner)
	}

	// Step 10: Acquire from set with different state
	dirtyRes, _, err := ranch.Acquire("aws-cps", "dirty", "cleaning", "janitor", "")
	if err != nil {
		t.Fatalf("Acquire dirty resource failed: %v", err)
	}

	if dirtyRes.Name != res1.Name {
		t.Errorf("Expected to acquire the dirty resource we just released")
	}

	if dirtyRes.Status.State != "cleaning" {
		t.Errorf("Expected state 'cleaning', got '%s'", dirtyRes.Status.State)
	}

	// Step 11: Verify direct member type acquisition still works
	// This verifies backward compatibility - member types can be acquired directly
	// Release the cleaning resource back to free first
	err = ranch.Release(dirtyRes.Name, "free", "janitor")
	if err != nil {
		t.Fatalf("Release cleaning resource failed: %v", err)
	}

	// Now acquire aws-1-quota directly (one resource should be free)
	directRes, _, err := ranch.Acquire("aws-1-quota", "free", "busy", "direct-user", "")
	if err != nil {
		t.Fatalf("Direct member type acquire failed: %v", err)
	}

	if directRes.Spec.Type != "aws-1-quota" {
		t.Errorf("Expected type aws-1-quota from direct acquire, got %s", directRes.Spec.Type)
	}
}

// TestResourceSet_EndToEnd_ConfigReload verifies config reload updates resource sets
func TestResourceSet_EndToEnd_ConfigReload(t *testing.T) {
	// Initial config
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
		t.Fatalf("Initial sync failed: %v", err)
	}

	// Acquire from old-set
	res1, _, err := ranch.Acquire("old-set", "free", "busy", "user1", "")
	if err != nil {
		t.Fatalf("Acquire from old-set failed: %v", err)
	}

	if res1.Spec.Type != "type-a" {
		t.Errorf("Expected type-a from old-set, got %s", res1.Spec.Type)
	}

	// Update config file with new set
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
		t.Fatalf("Failed to update config: %v", err)
	}

	// Reload config
	if err := ranch.SyncConfig(configPath); err != nil {
		t.Fatalf("Config reload failed: %v", err)
	}

	// Verify old-set is gone
	if ranch.IsResourceSet("old-set") {
		t.Error("old-set should not exist after reload")
	}

	// Verify new-set exists
	if !ranch.IsResourceSet("new-set") {
		t.Error("new-set should exist after reload")
	}

	// Acquire from new-set should work
	// Note: res-a1 is still busy, so should get res-b1
	res2, _, err := ranch.Acquire("new-set", "free", "busy", "user2", "")
	if err != nil {
		t.Fatalf("Acquire from new-set failed: %v", err)
	}

	if res2.Spec.Type != "type-b" {
		t.Errorf("Expected type-b from new-set (type-a busy), got %s", res2.Spec.Type)
	}
}

// TestResourceSet_EndToEnd_SelectionStrategy verifies strategy selects least utilized
func TestResourceSet_EndToEnd_SelectionStrategy(t *testing.T) {
	configContent := `
resources:
  - type: high-util
    state: free
    names:
      - high-1
      - high-2
      - high-3
  - type: low-util
    state: free
    names:
      - low-1
      - low-2
      - low-3
      - low-4
      - low-5

resource_sets:
  - type: balanced-set
    resources:
      - name: high-util
      - name: low-util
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

	// Acquire 2 resources from high-util directly to create imbalance
	_, _, err = ranch.Acquire("high-util", "free", "busy", "pre-user", "")
	if err != nil {
		t.Fatalf("Pre-acquire 1 failed: %v", err)
	}
	_, _, err = ranch.Acquire("high-util", "free", "busy", "pre-user", "")
	if err != nil {
		t.Fatalf("Pre-acquire 2 failed: %v", err)
	}

	// Now high-util is 66% utilized (2/3 busy)
	// low-util is 0% utilized (0/5 busy)

	// Acquire from set - should select low-util
	res, _, err := ranch.Acquire("balanced-set", "free", "busy", "user", "")
	if err != nil {
		t.Fatalf("Acquire from set failed: %v", err)
	}

	if res.Spec.Type != "low-util" {
		t.Errorf("Expected low-util (lower utilization), got %s", res.Spec.Type)
	}

	// Acquire more to fill up resources
	// After first acquire: high-util 2/3 (66%), low-util 1/5 (20%)
	// Strategy will prefer low-util until its utilization exceeds high-util's
	for i := 0; i < 7; i++ {
		_, _, err := ranch.Acquire("balanced-set", "free", "busy", "user", "")
		if err != nil {
			// All resources exhausted
			break
		}
	}

	// Now all resources should be busy (8 total: 3 high-util + 5 low-util)
	// Verify all resources are acquired
	metric1, err := ranch.Metric("high-util")
	if err != nil {
		t.Fatalf("Metric for high-util failed: %v", err)
	}

	metric2, err := ranch.Metric("low-util")
	if err != nil {
		t.Fatalf("Metric for low-util failed: %v", err)
	}

	if metric1.Current["busy"] != 3 {
		t.Errorf("Expected all 3 high-util resources busy, got %d", metric1.Current["busy"])
	}

	if metric2.Current["busy"] != 5 {
		t.Errorf("Expected all 5 low-util resources busy, got %d", metric2.Current["busy"])
	}

	// Try to acquire when all resources are busy - should fail
	_, _, err = ranch.Acquire("balanced-set", "free", "busy", "user", "")
	if err == nil {
		t.Error("Expected error when all resources busy, got nil")
	}
}
