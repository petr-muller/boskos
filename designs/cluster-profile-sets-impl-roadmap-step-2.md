# Cluster Profile Sets - Step 2 Implementation Plan

## Overview

This document outlines the implementation plan for **Step 2: Introduce Cluster Profile Sets via Resource Sets in Boskos** from the [cluster-profile-sets design document](cluster-profile-sets.md).

## Goal

Extend Boskos with a simple `resource_sets` concept where:
- A resource set is a list of individual `resources` items
- Clients can acquire a resource from a set transparently (same API as acquiring individual resources)
- Boskos returns a lease from one of the available member resource types
- Initial selection strategy: return a lease from the type with the lowest relative utilization

## Key Architectural Note: Resource Sets are Configuration, Not State

**Resource sets are purely in-memory configuration metadata:**
- Loaded from config file on startup and during periodic config reloads
- **No persistence required** - no CRDs, no Storage operations for sets themselves
- Only individual resources (the members) are persisted with their states

**On Boskos restart:**
1. Parse config file `resource_sets` section
2. Build in-memory `Ranch.resourceSets` map
3. Query actual member resources from Storage to determine availability
4. Ready to serve acquire requests

This design keeps resource sets lightweight and aligned with the transparency principle - they're just metadata about how to group existing resources.

## Config File Format Extension

Add support for `resource_sets` in the config file:

```yaml
resource_sets:
  - type: aws-cps
    resources:
      - name: aws-1-quota
      - name: aws-2-quota
resources:
  - type: aws-1-quota
    names:
      - aws-1-slice
    state: free
  - type: aws-2-quota
    names:
      - aws-2-slice
    state: free
```

## Implementation Steps

### 1. Extend Config File Structure

**File:** `common/config.go`

Add `ResourceSet` struct:

```go
// ResourceSet defines a set of resource types that can be acquired as a group
type ResourceSet struct {
    Type      string         `json:"type"`
    Resources []ResourceRef  `json:"resources"`
}

// ResourceRef references a resource type in a set
type ResourceRef struct {
    Name string `json:"name"`
}
```

Update `BoskosConfig` struct:

```go
type BoskosConfig struct {
    Resources    []ConfigType    `json:"resources,omitempty"`
    ResourceSets []ResourceSet   `json:"resource_sets,omitempty"`
}
```

Add validation:
- Resource set type must be unique
- Member resource types must exist in the `resources` section
- Member resource types must not be dynamic resources (initially)
- No circular references between sets

### 2. Ranch Data Structures

**File:** `ranch/ranch.go`

Add in-memory field to Ranch struct to track resource sets (configuration only, not persisted):

```go
type Ranch struct {
    Storage           Storage
    requestMgr        *requestManager
    resourcesTypeInfo map[string]typeInfo
    resourceSets      map[string]*ResourceSet  // New field - in-memory config only
    // ... existing fields
}

// ResourceSet tracks a set and its member types (configuration metadata)
// This is NOT persisted - it's rebuilt from config file on each reload
type ResourceSet struct {
    Type              string
    MemberTypes       []string
    selectionStrategy SelectionStrategy
}

// SelectionStrategy determines which member type to provide
// Queries actual resource states from Storage at selection time
type SelectionStrategy interface {
    Select(ranch *Ranch, memberTypes []string, state string) (string, error)
}
```

### 3. Selection Strategy Implementation

**File:** `ranch/selection.go` (new file)

Implement the initial selection strategy: lowest relative utilization

```go
package ranch

import (
    "fmt"
)

// LowestUtilizationStrategy selects the member type with lowest relative utilization
type LowestUtilizationStrategy struct{}

func (s *LowestUtilizationStrategy) Select(ranch *Ranch, memberTypes []string, state string) (string, error) {
    var bestType string
    var lowestUtilization float64 = 1.0 // 100%

    for _, memberType := range memberTypes {
        info, exists := ranch.resourcesTypeInfo[memberType]
        if !exists {
            continue
        }

        total := info.count
        if total == 0 {
            continue
        }

        // Count resources in the requested state
        available := 0
        resources, err := ranch.Storage.GetResources()
        if err != nil {
            return "", err
        }

        for _, res := range resources {
            if res.Type == memberType && res.State == state {
                available++
            }
        }

        // Calculate utilization (resources NOT in requested state / total)
        utilization := float64(total - available) / float64(total)

        // Select type with lowest utilization (most availability)
        if available > 0 && utilization < lowestUtilization {
            lowestUtilization = utilization
            bestType = memberType
        }
    }

    if bestType == "" {
        return "", fmt.Errorf("no available resources in any member type")
    }

    return bestType, nil
}
```

### 4. Modify SyncConfig

**File:** `ranch/ranch.go`

Update `SyncConfig` to parse and validate resource sets:

```go
func (r *Ranch) SyncConfig(configPath string) error {
    // ... existing config loading ...

    // Parse resource sets
    resourceSets := make(map[string]*ResourceSet)
    for _, setConfig := range config.ResourceSets {
        // Validate member types exist
        var memberTypes []string
        for _, ref := range setConfig.Resources {
            if _, exists := r.resourcesTypeInfo[ref.Name]; !exists {
                return fmt.Errorf("resource set %s references non-existent type %s",
                    setConfig.Type, ref.Name)
            }
            memberTypes = append(memberTypes, ref.Name)
        }

        resourceSets[setConfig.Type] = &ResourceSet{
            Type:              setConfig.Type,
            MemberTypes:       memberTypes,
            selectionStrategy: &LowestUtilizationStrategy{},
        }
    }

    r.resourceSets = resourceSets

    // ... rest of existing logic ...
}
```

### 5. Modify Acquire Logic

**File:** `ranch/ranch.go`

Update `Acquire` method to handle resource sets transparently:

```go
func (r *Ranch) Acquire(rtype, state, dest, owner, requestID string) (*crds.ResourceObject, metav1.Time, error) {
    logger := logrus.WithFields(logrus.Fields{
        "type":       rtype,
        "state":      state,
        "dest":       dest,
        "owner":      owner,
        "identifier": requestID,
    })

    // Check if rtype is a resource set
    if set, isSet := r.resourceSets[rtype]; isSet {
        logger.Debug("Acquiring from resource set")

        // Use selection strategy to pick member type
        selectedType, err := set.selectionStrategy.Select(r, set.MemberTypes, state)
        if err != nil {
            return nil, metav1.Time{}, &ResourceNotFound{rtype}
        }

        logger.WithField("selected_type", selectedType).Debug("Selected member type from set")

        // Acquire from the selected type
        return r.acquireResource(selectedType, state, dest, owner, requestID)
    }

    // Normal resource acquisition
    return r.acquireResource(rtype, state, dest, owner, requestID)
}

// Extract existing Acquire logic into this helper
func (r *Ranch) acquireResource(rtype, state, dest, owner, requestID string) (*crds.ResourceObject, metav1.Time, error) {
    // ... existing Acquire logic ...
}
```

### 6. Helper Methods

Add helper methods for resource set queries:

```go
// IsResourceSet returns true if the given type is a resource set
func (r *Ranch) IsResourceSet(rtype string) bool {
    _, exists := r.resourceSets[rtype]
    return exists
}

// GetResourceSetMembers returns member types for a resource set
func (r *Ranch) GetResourceSetMembers(rtype string) ([]string, error) {
    set, exists := r.resourceSets[rtype]
    if !exists {
        return nil, fmt.Errorf("resource set %s not found", rtype)
    }
    return set.MemberTypes, nil
}
```

### 7. Update Resource Type Tracking

Ensure resource sets are tracked separately from individual resource types:

- Keep `resourcesTypeInfo` map for actual resource types only
- Add `resourceSets` map for tracking sets
- Resource set types should NOT appear in metrics as individual types
- Resource set acquisition should increment metrics for the selected member type

## Testing Strategy

### Unit Tests

**File:** `ranch/ranch_test.go`

1. **Config Parsing Tests:**
   - Test valid resource set config parsing
   - Test validation (non-existent member types, circular refs, etc.)
   - Test empty resource sets
   - Test duplicate resource set types

2. **Selection Strategy Tests:**
   - Test selection with varying utilization levels
   - Test selection when all resources busy
   - Test selection with multiple available types
   - Test selection with only one member type available

3. **Acquire Tests:**
   - Test acquiring from resource set returns correct member type
   - Test acquiring from resource set when all members busy
   - Test acquiring from resource set vs normal resource
   - Test response contains member type (not set type)
   - Test that acquire request for set type succeeds
   - Test that acquire request for member type directly still works

### Integration Tests

**File:** `ranch/ranch_integration_test.go`

1. **End-to-End Flow:**
   - Create config with resource set
   - Acquire resources from set
   - Verify correct type returned
   - Release and verify state transitions
   - Verify metrics track member types correctly

2. **Selection Strategy Verification:**
   - Set up scenario with varying utilization
   - Acquire multiple times
   - Verify selection favors least utilized types
   - Verify fair distribution over time

### Example Test Config

```yaml
resource_sets:
  - type: test-set
    resources:
      - name: test-type-1
      - name: test-type-2

resources:
  - type: test-type-1
    names:
      - resource-1-a
      - resource-1-b
    state: free

  - type: test-type-2
    names:
      - resource-2-a
      - resource-2-b
      - resource-2-c
    state: free
```

## Migration Path

1. **Backward Compatibility:**
   - Config files without `resource_sets` continue to work
   - Existing resource acquisition unchanged
   - No changes to API surface

2. **Opt-in:**
   - Users explicitly add `resource_sets` to config
   - Clients explicitly request resource set types
   - Normal resource types unaffected

3. **Testing in Production:**
   - Deploy with resource sets config
   - Monitor metrics for member types
   - Verify selection strategy behavior
   - Gradually migrate clients to use sets

## Key Implementation Notes

1. **In-Memory Configuration Only:** Resource sets are NOT persisted - they're rebuilt from config file on startup and during periodic reloads. Only individual resources (members) are persisted via Storage/CRDs.
2. **Transparency:** Clients don't need to know they're acquiring from a set - the API remains the same
3. **Type in Response:** The acquired resource response will contain the actual member type (e.g., `aws-1-quota`), NOT the set type (e.g., `aws-cps`)
4. **No Recursive Sets:** Initially, resource sets can only contain individual resource types, not other sets
5. **Simple Strategy First:** Implement only the lowest-utilization strategy; more sophisticated strategies can be added later
6. **Metrics:** Track acquisition metrics by actual member type acquired, not by set type requested
7. **Release Operations:** Release operations continue to work with the actual resource type (the member type that was acquired)

## Future Extensions (Out of Scope for Step 2)

- Advanced selection strategies (priority-based, weighted, etc.)
- Dynamic adjustment of member types based on health signals
- Resource sets containing other resource sets
- Selection strategy configuration in config file
- Per-set selection strategy configuration

## Success Criteria

- [ ] Config file can define resource sets
- [ ] Validation prevents invalid resource set configurations
- [ ] Acquire request for set type returns resource of member type
- [ ] Selection strategy chooses least utilized member type
- [ ] All existing tests pass
- [ ] New unit tests cover resource set functionality
- [ ] Integration tests verify end-to-end flow
- [ ] Documentation updated
- [ ] No breaking changes to existing API
