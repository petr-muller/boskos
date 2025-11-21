/*
Copyright 2020 The Kubernetes Authors.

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

package common

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"sigs.k8s.io/yaml"
)

func TestValidateConfig(t *testing.T) {
	testCases := []struct {
		name           string
		in             *BoskosConfig
		expectedErrMsg string
	}{
		{
			name: "Resource name has uppercase letters",
			in: &BoskosConfig{Resources: []ResourceEntry{
				{
					Names: []string{"openstack-OSUOSL-01", "openstack-OSUOSL-02", "openstack-OSUOSL-03"},
					State: "free",
					Type:  "openstack",
				},
			}},
			expectedErrMsg: `[.0.names.0(openstack-OSUOSL-01) is invalid: [a lowercase RFC 1123 subdomain must consist of lower case alphanumeric characters, '-' or '.', and must start and end with an alphanumeric character (e.g. 'example.com', regex used for validation is '[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*')], .0.names.1(openstack-OSUOSL-02) is invalid: [a lowercase RFC 1123 subdomain must consist of lower case alphanumeric characters, '-' or '.', and must start and end with an alphanumeric character (e.g. 'example.com', regex used for validation is '[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*')], .0.names.2(openstack-OSUOSL-03) is invalid: [a lowercase RFC 1123 subdomain must consist of lower case alphanumeric characters, '-' or '.', and must start and end with an alphanumeric character (e.g. 'example.com', regex used for validation is '[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*')]]`,
		},
		{
			name: "Duplicate resource",
			in: &BoskosConfig{Resources: []ResourceEntry{
				{
					Names: []string{"openstack-01", "openstack-01"},
					State: "free",
					Type:  "openstack",
				},
			}},
			expectedErrMsg: ".0.names.1(openstack-01) is a duplicate",
		},
		{
			name: "Empty type",
			in: &BoskosConfig{Resources: []ResourceEntry{
				{
					Names: []string{"openstack-01"},
					State: "free",
				},
			}},
			expectedErrMsg: ".0.type: must be set",
		},
		{
			name: "Max count is zero",
			in: &BoskosConfig{Resources: []ResourceEntry{
				{
					State:    "free",
					MaxCount: 0,
				},
			}},
			expectedErrMsg: "[.0.type: must be set, .0.max-count: must be >0]",
		},
		{
			name: "Min is < max",
			in: &BoskosConfig{Resources: []ResourceEntry{
				{
					State:    "free",
					MaxCount: 1,
					MinCount: 2,
				},
			}},
			expectedErrMsg: "[.0.type: must be set, .0.min-count: must be <= .0.max-count]",
		},
		{
			name: "Resource is both static and dynamic",
			in: &BoskosConfig{Resources: []ResourceEntry{{
				State:    "free",
				Type:     "some-type",
				MaxCount: 1,
				MinCount: 1,
				Names:    []string{"my-resource"},
			}}},
			expectedErrMsg: "[.0.min-count must be unset when the names property is set, .0.max-count must be unset when the names property is set]",
		},
		{
			name: "Resource set type not set",
			in: &BoskosConfig{
				Resources: []ResourceEntry{{
					Type:  "test-type",
					Names: []string{"resource-1"},
					State: "free",
				}},
				ResourceSets: []ResourceSet{{
					Resources: []ResourceRef{{Name: "test-type"}},
				}},
			},
			expectedErrMsg: "resource_sets[0].type: must be set",
		},
		{
			name: "Duplicate resource set type",
			in: &BoskosConfig{
				Resources: []ResourceEntry{{
					Type:  "test-type",
					Names: []string{"resource-1"},
					State: "free",
				}},
				ResourceSets: []ResourceSet{
					{
						Type:      "test-set",
						Resources: []ResourceRef{{Name: "test-type"}},
					},
					{
						Type:      "test-set",
						Resources: []ResourceRef{{Name: "test-type"}},
					},
				},
			},
			expectedErrMsg: "resource_sets[1].type(test-set): already exists",
		},
		{
			name: "Resource set type conflicts with resource type",
			in: &BoskosConfig{
				Resources: []ResourceEntry{{
					Type:  "test-set",
					Names: []string{"resource-1"},
					State: "free",
				}},
				ResourceSets: []ResourceSet{{
					Type:      "test-set",
					Resources: []ResourceRef{{Name: "test-set"}},
				}},
			},
			expectedErrMsg: "resource_sets[0].type(test-set): conflicts with resource type",
		},
		{
			name: "Empty member resources",
			in: &BoskosConfig{
				Resources: []ResourceEntry{{
					Type:  "test-type",
					Names: []string{"resource-1"},
					State: "free",
				}},
				ResourceSets: []ResourceSet{{
					Type:      "test-set",
					Resources: []ResourceRef{},
				}},
			},
			expectedErrMsg: "resource_sets[0].resources: must not be empty",
		},
		{
			name: "Missing member name",
			in: &BoskosConfig{
				Resources: []ResourceEntry{{
					Type:  "test-type",
					Names: []string{"resource-1"},
					State: "free",
				}},
				ResourceSets: []ResourceSet{{
					Type:      "test-set",
					Resources: []ResourceRef{{Name: ""}},
				}},
			},
			expectedErrMsg: "resource_sets[0].resources[0].name: must be set",
		},
		{
			name: "Duplicate members in set",
			in: &BoskosConfig{
				Resources: []ResourceEntry{{
					Type:  "test-type",
					Names: []string{"resource-1"},
					State: "free",
				}},
				ResourceSets: []ResourceSet{{
					Type: "test-set",
					Resources: []ResourceRef{
						{Name: "test-type"},
						{Name: "test-type"},
					},
				}},
			},
			expectedErrMsg: "resource_sets[0].resources[1].name(test-type): duplicate member",
		},
		{
			name: "Non-existent member resource type",
			in: &BoskosConfig{
				Resources: []ResourceEntry{{
					Type:  "test-type",
					Names: []string{"resource-1"},
					State: "free",
				}},
				ResourceSets: []ResourceSet{{
					Type: "test-set",
					Resources: []ResourceRef{
						{Name: "non-existent-type"},
					},
				}},
			},
			expectedErrMsg: "resource_sets[0].resources[0].name(non-existent-type): references non-existent resource type",
		},
		{
			name: "Dynamic resource in set",
			in: &BoskosConfig{
				Resources: []ResourceEntry{{
					Type:     "dynamic-type",
					State:    "free",
					MaxCount: 5,
					MinCount: 1,
				}},
				ResourceSets: []ResourceSet{{
					Type: "test-set",
					Resources: []ResourceRef{
						{Name: "dynamic-type"},
					},
				}},
			},
			expectedErrMsg: "resource_sets[0].resources[0].name(dynamic-type): dynamic resources not supported in sets",
		},
	}

	for _, tc := range testCases {
		// appease the linter
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			var errMsg string
			if err := ValidateConfig(tc.in); err != nil {
				errMsg = err.Error()
			}

			if diff := cmp.Diff(tc.expectedErrMsg, errMsg); diff != "" {
				t.Errorf("actual error doesn't match expected: %s", diff)
			}
		})
	}
}

func TestParseConfigWithResourceSets(t *testing.T) {
	testCases := []struct {
		name     string
		yaml     string
		expected *BoskosConfig
		wantErr  bool
	}{
		{
			name: "Valid config with resource sets",
			yaml: `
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
`,
			expected: &BoskosConfig{
				ResourceSets: []ResourceSet{
					{
						Type: "test-set",
						Resources: []ResourceRef{
							{Name: "test-type-1"},
							{Name: "test-type-2"},
						},
					},
				},
				Resources: []ResourceEntry{
					{
						Type:  "test-type-1",
						Names: []string{"resource-1-a", "resource-1-b"},
						State: "free",
					},
					{
						Type:  "test-type-2",
						Names: []string{"resource-2-a", "resource-2-b", "resource-2-c"},
						State: "free",
					},
				},
			},
			wantErr: false,
		},
		{
			name: "Config with resources only (no sets)",
			yaml: `
resources:
  - type: test-type-1
    names:
      - resource-1-a
    state: free
`,
			expected: &BoskosConfig{
				Resources: []ResourceEntry{
					{
						Type:  "test-type-1",
						Names: []string{"resource-1-a"},
						State: "free",
					},
				},
			},
			wantErr: false,
		},
		{
			name: "Empty config",
			yaml: ``,
			expected: &BoskosConfig{},
			wantErr:  false,
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			var config BoskosConfig
			err := yaml.Unmarshal([]byte(tc.yaml), &config)

			if (err != nil) != tc.wantErr {
				t.Errorf("yaml.Unmarshal() error = %v, wantErr %v", err, tc.wantErr)
				return
			}

			if !tc.wantErr {
				if diff := cmp.Diff(tc.expected, &config); diff != "" {
					t.Errorf("parsed config doesn't match expected (-want +got):\n%s", diff)
				}
			}
		})
	}
}
