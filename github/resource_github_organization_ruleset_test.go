package github

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/google/go-github/v92/github"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccGithubOrganizationRuleset(t *testing.T) {
	t.Parallel()

	t.Run("create_branch_ruleset", func(t *testing.T) {
		t.Parallel()

		skipUnlessHasPaidOrgs(t)

		randomID := acctest.RandString(testRandomIDLength)
		rulesetName := fmt.Sprintf("%s-branch-ruleset-%s", testResourcePrefix, randomID)

		workflowFilePath := ".github/workflows/echo.yaml"
		workflowContent := `name: Echo Workflow

on: [pull_request]

jobs:
  echo:
    runs-on: ubuntu-latest
    steps:
      - run: echo "Hello, world!"
`

		repo := mustCreateTestRepository(t, func(r *github.Repository) {
			r.Visibility = new("private")
		})
		mustCreateTestRepositoryFile(t, repo, workflowFilePath, workflowContent)

		config := fmt.Sprintf(`
resource "github_actions_repository_access_level" "test" {
	repository   = "%[1]s"
	access_level = "organization"
}

resource "github_organization_ruleset" "test" {
	name        = "%[2]s"
	target      = "branch"
	enforcement = "active"

	bypass_actors {
		actor_type = "DeployKey"
		bypass_mode = "always"
	}

	bypass_actors {
		actor_id    = 5
		actor_type  = "RepositoryRole"
		bypass_mode = "always"
	}

	bypass_actors {
		actor_type  = "OrganizationAdmin"
		bypass_mode = "always"
	}

	conditions {
		repository_name {
			include = ["~ALL"]
			exclude = []
		}

		ref_name {
			include = ["~ALL"]
			exclude = []
		}
	}

	rules {
		creation = true

		update = true

		deletion                = true
		required_linear_history = true

		required_signatures = false

		pull_request {
			required_approving_review_count   = 2
			required_review_thread_resolution = true
			require_code_owner_review         = true
			dismiss_stale_reviews_on_push     = true
			require_last_push_approval        = true
		}

		copilot_code_review {
			review_on_push             = true
			review_draft_pull_requests = false
		}

		required_status_checks {

			required_check {
				context = "ci"
			}

			strict_required_status_checks_policy = true
			do_not_enforce_on_create             = true
		}

		required_workflows {
			do_not_enforce_on_create = true
			required_workflow {
				path          = "%[3]s"
				repository_id = %[4]d
				ref           = "%[5]s"
			}
		}

		required_code_scanning {
			required_code_scanning_tool {
			alerts_threshold = "errors"
			security_alerts_threshold = "high_or_higher"
			tool = "CodeQL"
			}
		}

		branch_name_pattern {
			name     = "test"
			negate   = false
			operator = "starts_with"
			pattern  = "test"
		}

		non_fast_forward = true
	}
}
`, repo.GetName(), rulesetName, workflowFilePath, repo.GetID(), repo.GetDefaultBranch())

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("name"), knownvalue.StringExact(rulesetName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("target"), knownvalue.StringExact("branch")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("enforcement"), knownvalue.StringExact("active")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors"), knownvalue.ListSizeExact(3)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(0).AtMapKey("actor_type"), knownvalue.StringExact("DeployKey")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(0).AtMapKey("bypass_mode"), knownvalue.StringExact("always")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(1).AtMapKey("actor_id"), knownvalue.Int64Exact(5)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(1).AtMapKey("actor_type"), knownvalue.StringExact("RepositoryRole")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(1).AtMapKey("bypass_mode"), knownvalue.StringExact("always")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(2).AtMapKey("actor_type"), knownvalue.StringExact("OrganizationAdmin")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(2).AtMapKey("bypass_mode"), knownvalue.StringExact("always")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("pull_request").AtSliceIndex(0).AtMapKey("allowed_merge_methods"), knownvalue.ListSizeExact(3)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("required_workflows").AtSliceIndex(0).AtMapKey("do_not_enforce_on_create"), knownvalue.Bool(true)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("required_workflows").AtSliceIndex(0).AtMapKey("required_workflow").AtSliceIndex(0).AtMapKey("path"), knownvalue.StringExact(workflowFilePath)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("required_code_scanning").AtSliceIndex(0).AtMapKey("required_code_scanning_tool").AtSliceIndex(0).AtMapKey("alerts_threshold"), knownvalue.StringExact("errors")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("required_code_scanning").AtSliceIndex(0).AtMapKey("required_code_scanning_tool").AtSliceIndex(0).AtMapKey("security_alerts_threshold"), knownvalue.StringExact("high_or_higher")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("required_code_scanning").AtSliceIndex(0).AtMapKey("required_code_scanning_tool").AtSliceIndex(0).AtMapKey("tool"), knownvalue.StringExact("CodeQL")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("copilot_code_review").AtSliceIndex(0).AtMapKey("review_on_push"), knownvalue.Bool(true)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("copilot_code_review").AtSliceIndex(0).AtMapKey("review_draft_pull_requests"), knownvalue.Bool(false)),
					},
				},
			},
		})
	})

	t.Run("create_ruleset_with_repository_property", func(t *testing.T) {
		t.Parallel()

		skipUnlessHasPaidOrgs(t)

		randomID := acctest.RandString(testRandomIDLength)
		rulesetName := fmt.Sprintf("%s-repo-prop-ruleset-%s", testResourcePrefix, randomID)
		prop := mustCreateTestOrganizationRepositoryCustomProperty(t, "single_select", []string{"blue", "red", "backend", "platform"})
		propName := prop.GetPropertyName()

		config := fmt.Sprintf(`
resource "github_organization_ruleset" "test" {
	name        = "%[1]s"
	target      = "branch"
	enforcement = "active"

	conditions {
		repository_property {
			include = [{
				name            = "%[2]s"
				source          = "custom"
				property_values = ["blue"]
			}]
			exclude = []
		}

		ref_name {
			include = ["~DEFAULT_BRANCH"]
			exclude = []
		}
	}

	rules {
		creation                = true
		update                  = true
		deletion                = true
		required_linear_history = true
	}
}
`, rulesetName, propName)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("name"), knownvalue.StringExact(rulesetName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("target"), knownvalue.StringExact("branch")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("enforcement"), knownvalue.StringExact("active")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(0).AtMapKey("name"), knownvalue.StringExact(propName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(0).AtMapKey("source"), knownvalue.StringExact("custom")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(0).AtMapKey("property_values").AtSliceIndex(0), knownvalue.StringExact("blue")),
					},
				},
			},
		})
	})

	t.Run("create_ruleset_with_repository_property_exclude", func(t *testing.T) {
		t.Parallel()

		skipUnlessHasPaidOrgs(t)

		randomID := acctest.RandString(testRandomIDLength)
		rulesetName := fmt.Sprintf("%s-repo-prop-exclude-ruleset-%s", testResourcePrefix, randomID)
		prop := mustCreateTestOrganizationRepositoryCustomProperty(t, "single_select", []string{"blue", "red", "backend", "platform"})
		propName := prop.GetPropertyName()

		config := fmt.Sprintf(`
resource "github_organization_ruleset" "test" {
	name        = "%[1]s"
	target      = "branch"
	enforcement = "active"

	conditions {
		repository_property {
			include = []
			exclude = [{
				name            = "%[2]s"
				source          = "custom"
				property_values = ["red"]
			}]
		}

		ref_name {
			include = ["~DEFAULT_BRANCH"]
			exclude = []
		}
	}

	rules {
		required_linear_history = true
	}
}
`, rulesetName, propName)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("name"), knownvalue.StringExact(rulesetName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("exclude").AtSliceIndex(0).AtMapKey("name"), knownvalue.StringExact(propName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("exclude").AtSliceIndex(0).AtMapKey("source"), knownvalue.StringExact("custom")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("exclude").AtSliceIndex(0).AtMapKey("property_values").AtSliceIndex(0), knownvalue.StringExact("red")),
					},
				},
			},
		})
	})

	t.Run("create_ruleset_with_multiple_repository_properties", func(t *testing.T) {
		t.Parallel()

		skipUnlessHasPaidOrgs(t)

		randomID := acctest.RandString(testRandomIDLength)
		rulesetName := fmt.Sprintf("%s-repo-prop-multiple-%s", testResourcePrefix, randomID)
		propEnvironment := mustCreateTestOrganizationRepositoryCustomProperty(t, "single_select", []string{"production", "staging"})
		propTier := mustCreateTestOrganizationRepositoryCustomProperty(t, "single_select", []string{"premium", "enterprise"})
		propEnvironmentName := propEnvironment.GetPropertyName()
		propTierName := propTier.GetPropertyName()

		config := fmt.Sprintf(`
resource "github_organization_ruleset" "test" {
	name        = "%[1]s"
	target      = "branch"
	enforcement = "active"

	conditions {
		repository_property {
			include = [
				{
					name            = "%[2]s"
					source          = "custom"
					property_values = ["production"]
				},
				{
					name            = "%[3]s"
					source          = "custom"
					property_values = ["premium", "enterprise"]
				}
			]
			exclude = []
		}

		ref_name {
			include = ["~DEFAULT_BRANCH"]
			exclude = []
		}
	}

	rules {
		required_signatures = true
	}
}
`, rulesetName, propEnvironmentName, propTierName)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("name"), knownvalue.StringExact(rulesetName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(0).AtMapKey("name"), knownvalue.StringExact(propEnvironmentName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(0).AtMapKey("source"), knownvalue.StringExact("custom")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(0).AtMapKey("property_values").AtSliceIndex(0), knownvalue.StringExact("production")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(1).AtMapKey("name"), knownvalue.StringExact(propTierName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(1).AtMapKey("source"), knownvalue.StringExact("custom")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(1).AtMapKey("property_values").AtSliceIndex(0), knownvalue.StringExact("premium")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(1).AtMapKey("property_values").AtSliceIndex(1), knownvalue.StringExact("enterprise")),
					},
				},
			},
		})
	})

	t.Run("update_repository_property", func(t *testing.T) {
		t.Parallel()

		skipUnlessHasPaidOrgs(t)

		randomID := acctest.RandString(testRandomIDLength)
		rulesetName := fmt.Sprintf("%s-repo-prop-update-%s", testResourcePrefix, randomID)
		prop := mustCreateTestOrganizationRepositoryCustomProperty(t, "single_select", []string{"blue", "red", "backend", "platform"})
		propName := prop.GetPropertyName()

		config := fmt.Sprintf(`
resource "github_organization_ruleset" "test" {
	name        = "%[1]s"
	target      = "branch"
	enforcement = "active"

	conditions {
		repository_property {
			include = [{
				name            = "%[2]s"
				source          = "custom"
				property_values = ["blue"]
			}]
			exclude = []
		}

		ref_name {
			include = ["~DEFAULT_BRANCH"]
			exclude = []
		}
	}

	rules {
		creation = true
	}
}
`, rulesetName, propName)

		configUpdated := fmt.Sprintf(`
resource "github_organization_ruleset" "test" {
	name        = "%[1]s"
	target      = "branch"
	enforcement = "active"

	conditions {
		repository_property {
			include = [{
				name            = "%[2]s"
				source          = "custom"
				property_values = ["backend", "platform"]
			}]
			exclude = []
		}

		ref_name {
			include = ["~DEFAULT_BRANCH"]
			exclude = []
		}
	}

	rules {
		creation = true
		update   = true
	}
}
`, rulesetName, propName)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("name"), knownvalue.StringExact(rulesetName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(0).AtMapKey("property_values").AtSliceIndex(0), knownvalue.StringExact("blue")),
					},
				},
				{
					Config: configUpdated,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("name"), knownvalue.StringExact(rulesetName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(0).AtMapKey("property_values").AtSliceIndex(0), knownvalue.StringExact("backend")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(0).AtMapKey("property_values").AtSliceIndex(1), knownvalue.StringExact("platform")),
					},
				},
			},
		})
	})

	t.Run("create_push_ruleset", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		rulesetName := fmt.Sprintf("%s-push-ruleset-%s", testResourcePrefix, randomID)

		config := fmt.Sprintf(`
resource "github_organization_ruleset" "test" {
	name        = "%s"
	target      = "push"
	enforcement = "active"

	bypass_actors {
		actor_type = "DeployKey"
		bypass_mode = "always"
	}

	bypass_actors {
		actor_id    = 5
		actor_type  = "RepositoryRole"
		bypass_mode = "always"
	}

	bypass_actors {
		actor_type  = "OrganizationAdmin"
		bypass_mode = "always"
	}

	conditions {
		repository_name {
			include = ["~ALL"]
			exclude = []
		}
	}

	rules {
		file_path_restriction {
			restricted_file_paths = ["test.txt"]
		}

		max_file_size {
			max_file_size = 99
		}

		file_extension_restriction {
			restricted_file_extensions = ["*.zip"]
		}
	}
}
`, rulesetName)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("name"), knownvalue.StringExact(rulesetName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("target"), knownvalue.StringExact("push")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("enforcement"), knownvalue.StringExact("active")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors"), knownvalue.ListSizeExact(3)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(0).AtMapKey("actor_type"), knownvalue.StringExact("DeployKey")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(0).AtMapKey("bypass_mode"), knownvalue.StringExact("always")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(1).AtMapKey("actor_id"), knownvalue.Int64Exact(5)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(1).AtMapKey("actor_type"), knownvalue.StringExact("RepositoryRole")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(1).AtMapKey("bypass_mode"), knownvalue.StringExact("always")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(2).AtMapKey("actor_type"), knownvalue.StringExact("OrganizationAdmin")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(2).AtMapKey("bypass_mode"), knownvalue.StringExact("always")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("file_path_restriction").AtSliceIndex(0).AtMapKey("restricted_file_paths").AtSliceIndex(0), knownvalue.StringExact("test.txt")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("max_file_size").AtSliceIndex(0).AtMapKey("max_file_size"), knownvalue.Int64Exact(99)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("file_extension_restriction").AtSliceIndex(0).AtMapKey("restricted_file_extensions").AtSliceIndex(0), knownvalue.StringExact("*.zip")),
					},
				},
			},
		})
	})

	t.Run("update_ruleset_name", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		name := fmt.Sprintf("test-acc-ruleset-%s", randomID)
		nameUpdated := fmt.Sprintf("test-acc-ruleset-updated-%s", randomID)

		config := `
resource "github_organization_ruleset" "test" {
	name        = "%s"
	target      = "branch"
	enforcement = "active"

	conditions {
		repository_name {
			include = ["~ALL"]
			exclude = []
		}

		ref_name {
			include = ["~ALL"]
			exclude = []
		}
	}

	rules {
		creation = true
	}
}
`

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, name),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("name"), knownvalue.StringExact(name)),
					},
				},
				{
					Config: fmt.Sprintf(config, nameUpdated),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction("github_organization_ruleset.test", plancheck.ResourceActionUpdate),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("name"), knownvalue.StringExact(nameUpdated)),
					},
				},
			},
		})
	})

	t.Run("update_clear_bypass_actors", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		rulesetName := fmt.Sprintf("%s-bypass-ruleset-%s", testResourcePrefix, randomID)

		config := fmt.Sprintf(`
resource "github_organization_ruleset" "test" {
	name        = "%s"
	target      = "branch"
	enforcement = "active"

	bypass_actors {
		actor_type = "DeployKey"
		bypass_mode = "always"
	}

	bypass_actors {
		actor_id    = 5
		actor_type  = "RepositoryRole"
		bypass_mode = "always"
	}

	bypass_actors {
		actor_type  = "OrganizationAdmin"
		bypass_mode = "always"
	}

	conditions {
		repository_name {
			include = ["~ALL"]
			exclude = []
		}

		ref_name {
			include = ["~ALL"]
			exclude = []
		}
	}

	rules {
		creation = true
	}
}
`, rulesetName)

		configUpdated := fmt.Sprintf(`
resource "github_organization_ruleset" "test" {
	name        = "%s"
	target      = "branch"
	enforcement = "active"

	conditions {
		repository_name {
			include = ["~ALL"]
			exclude = []
		}

		ref_name {
			include = ["~ALL"]
			exclude = []
		}
	}

	rules {
		creation = true
	}
}
`, rulesetName)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors"), knownvalue.ListSizeExact(3)),
					},
				},
				{
					Config: configUpdated,
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction("github_organization_ruleset.test", plancheck.ResourceActionUpdate),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors"), knownvalue.ListSizeExact(0)),
					},
				},
			},
		})
	})

	t.Run("update_bypass_mode", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)

		bypassMode := "always"
		bypassModeUpdated := "exempt"

		config := `
resource "github_organization_ruleset" "test" {
	name        = "test-bypass-update-%s"
	target      = "branch"
	enforcement = "active"

	bypass_actors {
		actor_type  = "OrganizationAdmin"
		bypass_mode = "%s"
	}

	conditions {

		repository_name {
			include = ["~ALL"]
			exclude = []
		}

		ref_name {
			include = ["~ALL"]
			exclude = []
		}
	}

	rules {
		creation = true
	}
}
`

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, randomID, bypassMode),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(0).AtMapKey("bypass_mode"), knownvalue.StringExact(bypassMode)),
					},
				},
				{
					Config: fmt.Sprintf(config, randomID, bypassModeUpdated),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction("github_organization_ruleset.test", plancheck.ResourceActionUpdate),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(0).AtMapKey("bypass_mode"), knownvalue.StringExact(bypassModeUpdated)),
					},
				},
			},
		})
	})

	t.Run("import", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)

		config := fmt.Sprintf(`
	resource "github_organization_ruleset" "test" {
		name        = "test-%s"
		target      = "branch"
		enforcement = "active"

		conditions {
			repository_name {
				include = ["~ALL"]
				exclude = []
			}

			ref_name {
				include = ["~ALL"]
				exclude = []
			}
		}

		rules {
			creation = true
		}
	}
`, randomID)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
				},
				{
					ResourceName:            "github_organization_ruleset.test",
					ImportState:             true,
					ImportStateVerify:       true,
					ImportStateVerifyIgnore: []string{"etag"},
				},
			},
		})
	})

	t.Run("validates_branch_target_requires_ref_name_condition", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		config := fmt.Sprintf(`
			resource "github_organization_ruleset" "test" {
				name        = "test-validation-%s"
				target      = "branch"
				enforcement = "active"

				conditions {
					repository_name {
						include = ["~ALL"]
						exclude = []
					}
				}

				rules {
					creation = true
				}
			}
		`, randomID)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config:      config,
					ExpectError: regexp.MustCompile("ref_name must be set for branch target"),
				},
			},
		})
	})

	t.Run("validates_tag_target_requires_ref_name_condition", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		config := fmt.Sprintf(`
			resource "github_organization_ruleset" "test" {
				name        = "test-tag-no-conditions-%s"
				target      = "tag"
				enforcement = "active"

				conditions {
					repository_name {
						include = ["~ALL"]
						exclude = []
					}
				}

				rules {
					creation = true
				}
			}
		`, randomID)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config:      config,
					ExpectError: regexp.MustCompile("ref_name must be set for tag target"),
				},
			},
		})
	})

	t.Run("validates_push_target_rejects_ref_name_condition", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		resourceName := "test-push-reject-ref-name"
		config := fmt.Sprintf(`
			resource "github_organization_ruleset" "%s" {
				name        = "test-push-with-ref-%s"
				target      = "push"
				enforcement = "active"

				conditions {
					ref_name {
						include = ["~ALL"]
						exclude = []
					}
					repository_name {
						include = ["~ALL"]
						exclude = []
					}
				}

				rules {
					# Push rulesets only support push-specific rules
					max_file_size {
						max_file_size = 100
					}
				}
			}
		`, resourceName, randomID)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config:      config,
					ExpectError: regexp.MustCompile("ref_name must not be set for push target"),
				},
			},
		})
	})

	t.Run("validates_push_target_rejects_branch_or_tag_rules", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		resourceName := "test-push-reject-branch-rules"
		config := fmt.Sprintf(`
			resource "github_organization_ruleset" "%s" {
				name        = "test-push-branch-rule-%s"
				target      = "push"
				enforcement = "active"

				conditions {
					repository_name {
						include = ["~ALL"]
						exclude = []
					}
				}

				rules {
					# 'creation' is a branch/tag rule, not valid for push target
					creation = true
				}
			}
		`, resourceName, randomID)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config:      config,
					ExpectError: regexp.MustCompile("rule .* is not valid for push target"),
				},
			},
		})
	})

	t.Run("validates_branch_target_rejects_push-only_rules", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		resourceName := "test-branch-reject-push-rules"
		config := fmt.Sprintf(`
			resource "github_organization_ruleset" "%s" {
				name        = "test-branch-push-rule-%s"
				target      = "branch"
				enforcement = "active"

				conditions {
					ref_name {
						include = ["~ALL"]
						exclude = []
					}
					repository_name {
						include = ["~ALL"]
						exclude = []
					}
				}

				rules {
					# 'max_file_size' is a push-only rule, not valid for branch target
					max_file_size {
						max_file_size = 100
					}
				}
			}
		`, resourceName, randomID)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config:      config,
					ExpectError: regexp.MustCompile("rule .* is not valid for branch target"),
				},
			},
		})
	})

	t.Run("validates_conditions_require_exactly_one_repository_targeting", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		resourceName := "test-multiple-repo-targeting"
		config := fmt.Sprintf(`
			resource "github_organization_ruleset" "%s" {
				name        = "test-multiple-targeting-%s"
				target      = "branch"
				enforcement = "active"

				conditions {
					ref_name {
						include = ["~ALL"]
						exclude = []
					}
					repository_name {
						include = ["~ALL"]
						exclude = []
					}
					repository_id = [123]
				}

				rules {
					creation = true
				}
			}
		`, resourceName, randomID)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config:      config,
					ExpectError: regexp.MustCompile(`(?s)Conflicting configuration arguments.*conditions\.0\.repository_(name|id|property).*conflicts with`),
				},
			},
		})
	})

	t.Run("validates_conditions_require_at_least_one_repository_targeting", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		resourceName := "test-no-repo-targeting"
		config := fmt.Sprintf(`
			resource "github_organization_ruleset" "%s" {
				name        = "test-no-targeting-%s"
				target      = "branch"
				enforcement = "active"

				conditions {
					ref_name {
						include = ["~ALL"]
						exclude = []
					}
				}

				rules {
					creation = true
				}
			}
		`, resourceName, randomID)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config:      config,
					ExpectError: regexp.MustCompile(`(?s)one of.*conditions\.0\.repository_id.*conditions\.0\.repository_name.*conditions\.0\.repository_property.*must be specified`),
				},
			},
		})
	})

	t.Run("validates_repository_property_works_as_single_targeting_option", func(t *testing.T) {
		t.Parallel()

		skipUnlessHasPaidOrgs(t)

		randomID := acctest.RandString(testRandomIDLength)
		rulesetName := fmt.Sprintf("%s-repo-prop-only-%s", testResourcePrefix, randomID)
		prop := mustCreateTestOrganizationRepositoryCustomProperty(t, "single_select", []string{"production", "staging"})
		propName := prop.GetPropertyName()

		config := fmt.Sprintf(`
resource "github_organization_ruleset" "test" {
	name        = "%[1]s"
	target      = "branch"
	enforcement = "active"

	conditions {
		repository_property {
			include = [{
				name            = "%[2]s"
				source          = "custom"
				property_values = ["production", "staging"]
			}]
			exclude = []
		}

		ref_name {
			include = ["~DEFAULT_BRANCH"]
			exclude = []
		}
	}

	rules {
		creation = true
		update   = true
	}
}
`, rulesetName, propName)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("name"), knownvalue.StringExact(rulesetName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("target"), knownvalue.StringExact("branch")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("enforcement"), knownvalue.StringExact("active")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(0).AtMapKey("name"), knownvalue.StringExact(propName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(0).AtMapKey("source"), knownvalue.StringExact("custom")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(0).AtMapKey("property_values").AtSliceIndex(0), knownvalue.StringExact("production")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("conditions").AtSliceIndex(0).AtMapKey("repository_property").AtSliceIndex(0).AtMapKey("include").AtSliceIndex(0).AtMapKey("property_values").AtSliceIndex(1), knownvalue.StringExact("staging")),
					},
				},
			},
		})
	})

	t.Run("creates_push_ruleset", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		rulesetName := fmt.Sprintf("%stest-push-%s", testResourcePrefix, randomID)
		resourceName := "test-push-ruleset"
		resourceFullName := fmt.Sprintf("github_organization_ruleset.%s", resourceName)
		config := fmt.Sprintf(`
			resource "github_organization_ruleset" "%s" {
				name        = "%s"
				target      = "push"
				enforcement = "active"

				conditions {
					repository_name {
						include = ["~ALL"]
						exclude = []
					}
				}

				rules {
					# Push rulesets only support push-specific rules:
					# file_path_restriction, max_file_path_length, file_extension_restriction, max_file_size
					max_file_size {
						max_file_size = 100
					}
				}
			}
		`, resourceName, rulesetName)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue(resourceFullName, tfjsonpath.New("name"), knownvalue.StringExact(rulesetName)),
						statecheck.ExpectKnownValue(resourceFullName, tfjsonpath.New("target"), knownvalue.StringExact("push")),
						statecheck.ExpectKnownValue(resourceFullName, tfjsonpath.New("enforcement"), knownvalue.StringExact("active")),
						statecheck.ExpectKnownValue(resourceFullName, tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("max_file_size").AtSliceIndex(0).AtMapKey("max_file_size"), knownvalue.Int64Exact(100)),
					},
				},
			},
		})
	})

	t.Run("validates_rules__required_status_checks_block", func(t *testing.T) {
		t.Parallel()

		t.Run("required_check__context_block_should_not_be_empty", func(t *testing.T) {
			t.Parallel()

			resourceName := "test-required-status-checks-context-is-not-empty"
			randomID := acctest.RandString(5)
			config := fmt.Sprintf(`
			resource "github_organization_ruleset" "%s" {
				name        = "test-context-is-not-empty-%s"
				target      = "branch"
				enforcement = "active"

				conditions {
					ref_name {
						include = ["~ALL"]
						exclude = []
					}
					repository_name {
						include = ["~ALL"]
						exclude = []
					}
				}

				rules {
					required_status_checks {
						required_check {
							context = ""
						}
					}
				}
			}
		`, resourceName, randomID)

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
				ProviderFactories: providerFactories,
				Steps: []resource.TestStep{
					{
						Config:      config,
						ExpectError: regexp.MustCompile("expected \"context\" to not be an empty string"),
					},
				},
			})
		})

		t.Run("required_check_should_be_required_when_strict_required_status_checks_policy_is_set", func(t *testing.T) {
			t.Parallel()

			resourceName := "test-required-check-is-required"
			randomID := acctest.RandString(5)
			config := fmt.Sprintf(`
			resource "github_organization_ruleset" "%s" {
				name        = "test-required-with-%s"
				target      = "branch"
				enforcement = "active"

				conditions {
					ref_name {
						include = ["~ALL"]
						exclude = []
					}
					repository_name {
						include = ["~ALL"]
						exclude = []
					}
				}

				rules {
					required_status_checks {
						strict_required_status_checks_policy = true
					}
				}
			}
		`, resourceName, randomID)

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { skipUnlessHasPaidOrgs(t) },
				ProviderFactories: providerFactories,
				Steps: []resource.TestStep{
					{
						Config:      config,
						ExpectError: regexp.MustCompile("Insufficient required_check blocks"),
					},
				},
			})
		})
	})

	t.Run("updates_required_reviewers", func(t *testing.T) {
		t.Parallel()

		skipUnlessHasPaidOrgs(t)

		randomID := acctest.RandString(testRandomIDLength)
		rulesetName := fmt.Sprintf("%s-ruleset-req-rev-%s", testResourcePrefix, randomID)
		team := mustCreateTestTeam(t)

		config := `
resource "github_organization_ruleset" "test" {
	name        = "%s"
	target      = "branch"
	enforcement = "active"

	conditions {
		repository_name {
			include = ["~ALL"]
			exclude = []
		}

		ref_name {
			include = ["~ALL"]
			exclude = []
		}
	}

	rules {
		pull_request {
			allowed_merge_methods = ["merge", "squash"]
			required_approving_review_count = 1

			required_reviewers {
				reviewer {
					id   = %d
					type = "Team"
				}
				file_patterns     = ["*.go", "src/**/*.ts"]
				minimum_approvals = %d
			}
		}
	}
}
`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, rulesetName, team.GetID(), 1),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("name"), knownvalue.StringExact(rulesetName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("target"), knownvalue.StringExact("branch")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("enforcement"), knownvalue.StringExact("active")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("pull_request").AtSliceIndex(0).AtMapKey("required_reviewers"), knownvalue.ListSizeExact(1)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("pull_request").AtSliceIndex(0).AtMapKey("required_reviewers").AtSliceIndex(0).AtMapKey("minimum_approvals"), knownvalue.Int64Exact(1)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("pull_request").AtSliceIndex(0).AtMapKey("required_reviewers").AtSliceIndex(0).AtMapKey("file_patterns"), knownvalue.ListSizeExact(2)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("pull_request").AtSliceIndex(0).AtMapKey("required_reviewers").AtSliceIndex(0).AtMapKey("file_patterns").AtSliceIndex(0), knownvalue.StringExact("*.go")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("pull_request").AtSliceIndex(0).AtMapKey("required_reviewers").AtSliceIndex(0).AtMapKey("file_patterns").AtSliceIndex(1), knownvalue.StringExact("src/**/*.ts")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("pull_request").AtSliceIndex(0).AtMapKey("required_reviewers").AtSliceIndex(0).AtMapKey("reviewer").AtSliceIndex(0).AtMapKey("type"), knownvalue.StringExact("Team")),
					},
				},
				{
					Config: fmt.Sprintf(config, rulesetName, team.GetID(), 2),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction("github_organization_ruleset.test", plancheck.ResourceActionUpdate),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("pull_request").AtSliceIndex(0).AtMapKey("required_reviewers").AtSliceIndex(0).AtMapKey("minimum_approvals"), knownvalue.Int64Exact(2)),
					},
				},
				{
					ResourceName:      "github_organization_ruleset.test",
					ImportState:       true,
					ImportStateVerify: true,
				},
			},
		})
	})

	t.Run("creates_rule_with_multiple_required_reviewers", func(t *testing.T) {
		t.Parallel()

		skipUnlessHasPaidOrgs(t)

		randomID := acctest.RandString(testRandomIDLength)
		rulesetName := fmt.Sprintf("%s-ruleset-multi-rev-%s", testResourcePrefix, randomID)
		team1 := mustCreateTestTeam(t)
		team2 := mustCreateTestTeam(t)

		config := fmt.Sprintf(`
resource "github_organization_ruleset" "test" {
	name        = "%s"
	target      = "branch"
	enforcement = "active"

	conditions {
		repository_name {
			include = ["~ALL"]
			exclude = []
		}

		ref_name {
			include = ["~ALL"]
			exclude = []
		}
	}

	rules {
		pull_request {
			allowed_merge_methods = ["merge", "squash"]
			required_approving_review_count = 1

			required_reviewers {
				reviewer {
					id   = %d
					type = "Team"
				}
				file_patterns     = ["*.go"]
				minimum_approvals = 1
			}

			required_reviewers {
				reviewer {
					id   = %d
					type = "Team"
				}
				file_patterns     = ["*.md", "docs/**/*"]
				minimum_approvals = 1
			}
		}
	}
}
`, rulesetName, team1.GetID(), team2.GetID())

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("name"), knownvalue.StringExact(rulesetName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("target"), knownvalue.StringExact("branch")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("enforcement"), knownvalue.StringExact("active")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("pull_request").AtSliceIndex(0).AtMapKey("required_reviewers"), knownvalue.ListSizeExact(2)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("pull_request").AtSliceIndex(0).AtMapKey("required_reviewers").AtSliceIndex(0).AtMapKey("minimum_approvals"), knownvalue.Int64Exact(1)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("pull_request").AtSliceIndex(0).AtMapKey("required_reviewers").AtSliceIndex(0).AtMapKey("file_patterns"), knownvalue.ListSizeExact(1)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("pull_request").AtSliceIndex(0).AtMapKey("required_reviewers").AtSliceIndex(0).AtMapKey("file_patterns").AtSliceIndex(0), knownvalue.StringExact("*.go")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("pull_request").AtSliceIndex(0).AtMapKey("required_reviewers").AtSliceIndex(1).AtMapKey("minimum_approvals"), knownvalue.Int64Exact(1)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("pull_request").AtSliceIndex(0).AtMapKey("required_reviewers").AtSliceIndex(1).AtMapKey("file_patterns"), knownvalue.ListSizeExact(2)),
					},
				},
			},
		})
	})

	t.Run("create_branch_ruleset_with_enterprise_owner_bypass", func(t *testing.T) {
		t.Parallel()

		skipUnlessEnterprise(t)

		randomID := acctest.RandString(testRandomIDLength)
		rulesetName := fmt.Sprintf("%s-branch-ruleset-%s", testResourcePrefix, randomID)
		repo := mustCreateTestRepository(t)

		config := fmt.Sprintf(`
resource "github_organization_ruleset" "test" {
	name        = "%[1]s"
	target      = "branch"
	enforcement = "active"

	conditions {
		ref_name {
			include = ["~ALL"]
			exclude = []
		}

		// Scoped to a single repository: an org-wide branch_name_pattern would
		// block pushes to repositories that other parallel tests create.
		repository_name {
			include = ["%[2]s"]
			exclude = []
		}
	}

	bypass_actors {
		actor_type  = "EnterpriseOwner"
		bypass_mode = "always"
	}

	rules {
		branch_name_pattern {
			name     = "test"
			negate   = false
			operator = "starts_with"
			pattern  = "test"
		}
	}
}
`, rulesetName, repo.GetName())

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("name"), knownvalue.StringExact(rulesetName)),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("enforcement"), knownvalue.StringExact("active")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(0).AtMapKey("actor_type"), knownvalue.StringExact("EnterpriseOwner")),
						statecheck.ExpectKnownValue("github_organization_ruleset.test", tfjsonpath.New("bypass_actors").AtSliceIndex(0).AtMapKey("bypass_mode"), knownvalue.StringExact("always")),
					},
				},
			},
		})
	})
}

func TestOrganizationPushRulesetSupport(t *testing.T) {
	t.Parallel()

	// Test that organization push rulesets support all push-specific rules
	// This is a unit test since it only validates the expand/flatten functionality

	rulesMap := map[string]any{
		"file_path_restriction": []any{
			map[string]any{
				"restricted_file_paths": []any{"secrets/", "*.key", "private/"},
			},
		},
		"max_file_size": []any{
			map[string]any{
				"max_file_size": 100, // 100MB
			},
		},
		"max_file_path_length": []any{
			map[string]any{
				"max_file_path_length": 250,
			},
		},
		"file_extension_restriction": []any{
			map[string]any{
				"restricted_file_extensions": schema.NewSet(schema.HashString, []any{".exe", ".bat", ".sh", ".ps1"}),
			},
		},
	}

	input := []any{rulesMap}

	// Test expand functionality (organization rulesets use org=true)
	expandedRules := expandRules(input, true)

	if expandedRules == nil {
		t.Fatalf("expected expanded rules to not be nil")
	}

	// Verify we have all expected push rule types
	ruleCount := 0
	if expandedRules.FilePathRestriction != nil {
		ruleCount++
		filePathRule := rulesMap["file_path_restriction"].([]any)[0].(map[string]any)
		expectedFilePaths := len(filePathRule["restricted_file_paths"].([]any))
		if len(expandedRules.FilePathRestriction.RestrictedFilePaths) != expectedFilePaths {
			t.Errorf("Expected %d restricted file paths, got %d", expectedFilePaths, len(expandedRules.FilePathRestriction.RestrictedFilePaths))
		}
	}
	if expandedRules.MaxFileSize != nil {
		ruleCount++
		maxFileSizeRule := rulesMap["max_file_size"].([]any)[0].(map[string]any)
		expectedMaxFileSize := int64(maxFileSizeRule["max_file_size"].(int))
		if expandedRules.MaxFileSize.MaxFileSize != expectedMaxFileSize {
			t.Errorf("Expected max file size to be %d, got %d", expectedMaxFileSize, expandedRules.MaxFileSize.MaxFileSize)
		}
	}
	if expandedRules.MaxFilePathLength != nil {
		ruleCount++
		maxPathLengthRule := rulesMap["max_file_path_length"].([]any)[0].(map[string]any)
		expectedMaxPathLength := maxPathLengthRule["max_file_path_length"].(int)
		if expandedRules.MaxFilePathLength.MaxFilePathLength != expectedMaxPathLength {
			t.Errorf("Expected max file path length to be %d, got %d", expectedMaxPathLength, expandedRules.MaxFilePathLength.MaxFilePathLength)
		}
	}
	if expandedRules.FileExtensionRestriction != nil {
		ruleCount++
		fileExtRule := rulesMap["file_extension_restriction"].([]any)[0].(map[string]any)
		expectedExtensions := fileExtRule["restricted_file_extensions"].(*schema.Set).Len()
		if len(expandedRules.FileExtensionRestriction.RestrictedFileExtensions) != expectedExtensions {
			t.Errorf("Expected %d restricted file extensions, got %d", expectedExtensions, len(expandedRules.FileExtensionRestriction.RestrictedFileExtensions))
		}
	}

	expectedRuleCount := len(rulesMap)
	if ruleCount != expectedRuleCount {
		t.Fatalf("Expected %d expanded rules for organization push ruleset, got %d", expectedRuleCount, ruleCount)
	}

	// Test flatten functionality (organization rulesets use org=true)
	flattenedResult := flattenRules(t.Context(), expandedRules, true)

	if len(flattenedResult) != 1 {
		t.Fatalf("Expected 1 flattened result, got %d", len(flattenedResult))
	}

	flattenedRulesMap := flattenedResult[0].(map[string]any)

	// Verify file_path_restriction
	filePathRules := flattenedRulesMap["file_path_restriction"].([]map[string]any)
	if len(filePathRules) != 1 {
		t.Fatalf("Expected 1 file_path_restriction rule, got %d", len(filePathRules))
	}
	restrictedPaths := filePathRules[0]["restricted_file_paths"].([]string)
	if len(restrictedPaths) != 3 {
		t.Errorf("Expected 3 restricted file paths, got %d", len(restrictedPaths))
	}

	// Verify max_file_size
	maxFileSizeRules := flattenedRulesMap["max_file_size"].([]map[string]any)
	if len(maxFileSizeRules) != 1 {
		t.Fatalf("Expected 1 max_file_size rule, got %d", len(maxFileSizeRules))
	}
	if maxFileSizeRules[0]["max_file_size"] != int64(100) {
		t.Errorf("Expected max_file_size to be 100, got %v", maxFileSizeRules[0]["max_file_size"])
	}

	// Verify max_file_path_length
	maxFilePathLengthRules := flattenedRulesMap["max_file_path_length"].([]map[string]any)
	if len(maxFilePathLengthRules) != 1 {
		t.Fatalf("Expected 1 max_file_path_length rule, got %d", len(maxFilePathLengthRules))
	}
	if maxFilePathLengthRules[0]["max_file_path_length"] != 250 {
		t.Errorf("Expected max_file_path_length to be 250, got %v", maxFilePathLengthRules[0]["max_file_path_length"])
	}

	// Verify file_extension_restriction
	fileExtRules := flattenedRulesMap["file_extension_restriction"].([]map[string]any)
	if len(fileExtRules) != 1 {
		t.Fatalf("Expected 1 file_extension_restriction rule, got %d", len(fileExtRules))
	}
	restrictedExts := fileExtRules[0]["restricted_file_extensions"].([]string)
	if len(restrictedExts) != 4 {
		t.Errorf("Expected 4 restricted file extensions, got %d", len(restrictedExts))
	}
}
