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
	"fmt"

	"github.com/sirupsen/logrus"
)

// LowestUtilizationStrategy selects the member type with lowest relative utilization.
// Utilization is calculated as (total - available) / total for each type.
// This strategy queries actual resource states from Storage at selection time.
type LowestUtilizationStrategy struct{}

// Select chooses the member type with the lowest utilization from the provided list.
// It queries Storage in real-time to determine current resource availability.
//
// Algorithm:
// 1. For each member type, count total resources and available resources (in requested state)
// 2. Calculate utilization ratio: (total - available) / total
// 3. Return the type with lowest utilization (most relative availability)
// 4. If multiple types tie, return the first one encountered
//
// Returns error if no resources are available in the requested state for any member type.
func (s *LowestUtilizationStrategy) Select(ranch *Ranch, memberTypes []string, state string) (string, error) {
	logger := logrus.WithFields(logrus.Fields{
		"member_types": memberTypes,
		"state":        state,
	})
	logger.Debug("Selecting member type using lowest utilization strategy")

	// Get all resources from storage
	resources, err := ranch.Storage.GetResources()
	if err != nil {
		logger.WithError(err).Error("Failed to get resources from storage")
		return "", fmt.Errorf("failed to query resources: %w", err)
	}

	// Count total and available resources for each member type
	typeCounts := make(map[string]struct {
		total     int
		available int
	})

	for idx := range resources.Items {
		res := &resources.Items[idx]
		// Only count resources that belong to one of our member types
		if !contains(memberTypes, res.Spec.Type) {
			continue
		}

		counts := typeCounts[res.Spec.Type]
		counts.total++
		// Count as available if in requested state and not owned
		if res.Status.State == state && res.Status.Owner == "" {
			counts.available++
		}
		typeCounts[res.Spec.Type] = counts
	}

	// Find the type with lowest utilization
	var bestType string
	lowestUtilization := 1.1 // Start above 100% to ensure we find a valid type

	for _, memberType := range memberTypes {
		counts, exists := typeCounts[memberType]
		if !exists || counts.total == 0 {
			logger.WithField("type", memberType).Debug("No resources found for member type")
			continue
		}

		// Only consider types that have available resources
		if counts.available == 0 {
			logger.WithFields(logrus.Fields{
				"type":  memberType,
				"total": counts.total,
			}).Debug("No available resources for member type")
			continue
		}

		// Calculate utilization: (total - available) / total
		utilization := float64(counts.total-counts.available) / float64(counts.total)

		logger.WithFields(logrus.Fields{
			"type":        memberType,
			"total":       counts.total,
			"available":   counts.available,
			"utilization": utilization,
		}).Debug("Calculated utilization for member type")

		// Select type with lowest utilization
		if utilization < lowestUtilization {
			lowestUtilization = utilization
			bestType = memberType
		}
	}

	if bestType == "" {
		logger.Warn("No available resources in any member type")
		return "", fmt.Errorf("no available resources in any member type")
	}

	logger.WithFields(logrus.Fields{
		"selected_type": bestType,
		"utilization":   lowestUtilization,
	}).Debug("Selected member type")

	return bestType, nil
}

// contains checks if a string slice contains a specific string
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}
