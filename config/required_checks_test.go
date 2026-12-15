// SPDX-License-Identifier: Apache-2.0

package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ghodss/yaml"
)

// App IDs come from successful complyctl check runs, not installation IDs.
const (
	githubActionsAppID = 15368
	packitAppID        = 29076
)

type requiredStatusCheck struct {
	Context       string `json:"context"`
	IntegrationID int    `json:"integration_id"`
}

func TestComplyctlRequiredChecks_Configuration(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(safeSettingsDir, "repos", "complyctl.yml"))
	if err != nil {
		t.Fatal(err)
	}

	var override struct {
		Rulesets []struct {
			Target      string `json:"target"`
			Enforcement string `json:"enforcement"`
			Conditions  struct {
				RefName struct {
					Include []string `json:"include"`
					Exclude []string `json:"exclude"`
				} `json:"ref_name"`
			} `json:"conditions"`
			Rules []struct {
				Type       string `json:"type"`
				Parameters struct {
					StrictChecks bool                  `json:"strict_required_status_checks_policy"`
					Checks       []requiredStatusCheck `json:"required_status_checks"`
				} `json:"parameters"`
			} `json:"rules"`
		} `json:"rulesets"`
	}
	if err := yaml.Unmarshal(data, &override); err != nil {
		t.Fatal(err)
	}
	checks := make(map[string]int)
	packitSuites := map[string]bool{"rpm-smoke": false, "filesystem": false}
	for _, ruleset := range override.Rulesets {
		refs := ruleset.Conditions.RefName
		if ruleset.Target != "branch" || ruleset.Enforcement != "active" ||
			!slices.Contains(refs.Include, "~DEFAULT_BRANCH") || len(refs.Exclude) != 0 {
			continue
		}
		for _, rule := range ruleset.Rules {
			if rule.Type != "required_status_checks" {
				continue
			}
			if !rule.Parameters.StrictChecks {
				t.Error("required checks must require an up-to-date branch")
			}
			seen := make(map[string]bool)
			for _, check := range rule.Parameters.Checks {
				if seen[check.Context] {
					t.Errorf("duplicate required check %q", check.Context)
				}
				seen[check.Context] = true
				if appID, exists := checks[check.Context]; exists && appID != check.IntegrationID {
					t.Errorf("conflicting app IDs for required check %q", check.Context)
				}
				checks[check.Context] = check.IntegrationID
				if strings.HasPrefix(check.Context, "testing-farm:") {
					if check.IntegrationID != packitAppID {
						t.Errorf("Packit check %q must be bound to app %d",
							check.Context, packitAppID)
					}
					for suite := range packitSuites {
						if strings.HasSuffix(check.Context, ":"+suite) {
							packitSuites[suite] = true
						}
					}
				}
			}
		}
	}
	for _, context := range []string{"api-compatibility", "unit-test"} {
		if checks[context] != githubActionsAppID {
			t.Errorf("required check %q must be bound to app %d", context, githubActionsAppID)
		}
	}
	for suite, found := range packitSuites {
		if !found {
			t.Errorf("default branch must require Packit %s checks", suite)
		}
	}
}
