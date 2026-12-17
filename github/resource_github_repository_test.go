package github

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-github/v92/github"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccGithubRepository(t *testing.T) {
	t.Parallel()
	skipUnauthenticated(t)

	t.Run("creates_and_updates_repositories_without_error", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%screate-%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
			resource "github_repository" "test" {

				name                        = "%s"
				description                 = "Terraform acceptance tests %[1]s"
				has_discussions             = true
				has_issues                  = true
				has_wiki                    = true
				allow_merge_commit          = true
				allow_squash_merge          = false
				allow_rebase_merge          = false
				allow_auto_merge            = true
				merge_commit_title          = "MERGE_MESSAGE"
				merge_commit_message        = "PR_TITLE"
				auto_init                   = false
				web_commit_signoff_required = true
				visibility                  = "%s"
			}
		`, testRepoName, testAccConf.testRepositoryVisibility)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("has_issues"), knownvalue.Bool(true)),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("has_discussions"), knownvalue.Bool(true)),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("allow_auto_merge"), knownvalue.Bool(true)),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("merge_commit_title"), knownvalue.StringExact("MERGE_MESSAGE")),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("web_commit_signoff_required"), knownvalue.Bool(true)),
					},
				},
			},
		})
	})

	t.Run("updates_a_repositories_name_without_error", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		oldName := fmt.Sprintf(`%srename-%s`, testResourcePrefix, randomID)
		newName := fmt.Sprintf(`%s-renamed`, oldName)

		config := `
			resource "github_repository" "test" {
				name         = "%[1]s"
				description  = "Terraform acceptance tests %[2]s"
				visibility   = "%s"
			}
		`

		nameDiffer := statecheck.CompareValue(compare.ValuesDiffer())
		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, oldName, randomID, testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("name"), knownvalue.StringExact(oldName)),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("full_name"), knownvalue.StringRegexp(regexp.MustCompile(regexp.QuoteMeta(oldName)))),
						nameDiffer.AddStateValue("github_repository.test", tfjsonpath.New("name")),
					},
				},
				{
					Config: fmt.Sprintf(config, newName, randomID, testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("name"), knownvalue.StringExact(newName)),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("full_name"), knownvalue.StringRegexp(regexp.MustCompile(regexp.QuoteMeta(newName)))),
						nameDiffer.AddStateValue("github_repository.test", tfjsonpath.New("name")),
					},
				},
			},
		})
	})

	t.Run("imports_repositories_without_error", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
			resource "github_repository" "test" {
				name         = "%s"
				description  = "Terraform acceptance tests %[1]s"
				auto_init 	 = false
				visibility   = "%s"
			}
		`, testRepoName, testAccConf.testRepositoryVisibility)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("name"), knownvalue.NotNull()),
					},
				},
				{
					ResourceName:            "github_repository.test",
					ImportState:             true,
					ImportStateVerify:       true,
					ImportStateVerifyIgnore: []string{"auto_init", "etag", "vulnerability_alerts", "ignore_vulnerability_alerts_during_read"},
				},
			},
		})
	})

	t.Run("archives_and_unarchives_repositories_without_error", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)

		config := `
resource "github_repository" "test" {
	name         = "%s"
	archived     = %s
	visibility   = "%s"
}
`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, "false", testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("archived"), knownvalue.Bool(false)),
					},
				},
				{
					Config: fmt.Sprintf(config, testRepoName, "true", testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("archived"), knownvalue.Bool(true)),
					},
				},
				{
					Config: fmt.Sprintf(config, testRepoName, "false", testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("archived"), knownvalue.Bool(false)),
					},
				},
			},
		})
	})

	t.Run("applies_other_changes_when_archiving", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)

		config := `
resource "github_repository" "test" {
	name         = "%s"
	description  = "%s"
	archived     = %s
	visibility   = "%s"
}
`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, "before", "false", testAccConf.testRepositoryVisibility),
				},
				{
					// The repository is read-only once archived, so the description must be applied first
					Config: fmt.Sprintf(config, testRepoName, "after", "true", testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("description"), knownvalue.StringExact("after")),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("archived"), knownvalue.Bool(true)),
					},
				},
			},
		})
	})

	t.Run("reads_merge_settings_of_archived_repositories_without_diff", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)

		// Non-default values, so that zero values read back for an archived repository would show up as a diff.
		config := `
resource "github_repository" "test" {
	name                   = "%s"
	archived               = %s
	visibility             = "%s"
	allow_merge_commit     = false
	allow_rebase_merge     = false
	allow_squash_merge     = true
	allow_update_branch    = true
	delete_branch_on_merge = true
}
`

		archivedChecks := []statecheck.StateCheck{
			statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("archived"), knownvalue.Bool(true)),
			statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("allow_merge_commit"), knownvalue.Bool(false)),
			statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("allow_rebase_merge"), knownvalue.Bool(false)),
			statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("allow_squash_merge"), knownvalue.Bool(true)),
			statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("allow_update_branch"), knownvalue.Bool(true)),
			statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("delete_branch_on_merge"), knownvalue.Bool(true)),
		}

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, "false", testAccConf.testRepositoryVisibility),
				},
				{
					Config:            fmt.Sprintf(config, testRepoName, "true", testAccConf.testRepositoryVisibility),
					ConfigStateChecks: archivedChecks,
				},
				{
					// Refreshing an archived repository must not change the merge settings in state
					Config:             fmt.Sprintf(config, testRepoName, "true", testAccConf.testRepositoryVisibility),
					PlanOnly:           true,
					ExpectNonEmptyPlan: false,
				},
			},
		})
	})

	t.Run("manages_the_project_feature_for_a_repository", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%sproject-%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
			resource "github_repository" "test" {
				name         = "%s"
				description  = "Terraform acceptance tests %[1]s"
				has_projects = false
				visibility   = "%s"
			}
		`, testRepoName, testAccConf.testRepositoryVisibility)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("has_projects"), knownvalue.Bool(false)),
					},
				},
				{
					Config: strings.Replace(config,
						`has_projects = false`,
						`has_projects = true`, 1),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("has_projects"), knownvalue.Bool(true)),
					},
				},
			},
		})
	})

	t.Run("manages_the_default_branch_feature_for_a_repository", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%sbranch-%s", testResourcePrefix, randomID)
		config := `
			resource "github_repository" "test" {
				name           = "%s"
				description    = "Terraform acceptance tests %[1]s"
				default_branch = "%s"
				auto_init      = true
				visibility     = "%s"
			}

			resource "github_branch" "default" {
				repository = github_repository.test.name
				branch     = "default"
			}
		`

		defaultBranchChangeCheck := statecheck.CompareValue(compare.ValuesDiffer())
		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, "main", testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						defaultBranchChangeCheck.AddStateValue("github_repository.test", tfjsonpath.New("default_branch")),
					},
				},
				{
					Config: fmt.Sprintf(config, testRepoName, "default", testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						defaultBranchChangeCheck.AddStateValue("github_repository.test", tfjsonpath.New("default_branch")),
					},
				},
				{
					Config: fmt.Sprintf(config, testRepoName, "main", testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						defaultBranchChangeCheck.AddStateValue("github_repository.test", tfjsonpath.New("default_branch")),
					},
				},
			},
		})
	})

	t.Run("updates_default_branch_on_an_empty_repository_without_error", func(t *testing.T) {
		t.Parallel()
		// Although default_branch is deprecated, for backwards compatibility
		// we allow setting it to "main".

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%sempty-%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
			resource "github_repository" "test" {
				name           = "%s"
				description    = "Terraform acceptance tests %[1]s"
				default_branch = "main"
				visibility     = "%s"
			}
		`, testRepoName, testAccConf.testRepositoryVisibility)

		defaultBranchChangeCheck := statecheck.CompareValue(compare.ValuesSame())
		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("default_branch"), knownvalue.StringExact("main")),
						defaultBranchChangeCheck.AddStateValue("github_repository.test", tfjsonpath.New("default_branch")),
					},
				},
				{
					Config: strings.Replace(config,
						`acceptance tests`,
						`acceptance test`, 1),
					ConfigStateChecks: []statecheck.StateCheck{
						defaultBranchChangeCheck.AddStateValue("github_repository.test", tfjsonpath.New("default_branch")),
					},
				},
			},
		})
	})

	t.Run("manages_the_license_and_gitignore_feature_for_a_repository", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%slicense-%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
			resource "github_repository" "test" {
				name           = "%s"
				description    = "Terraform acceptance tests %[1]s"
				license_template   = "ms-pl"
				gitignore_template = "C++"
				visibility         = "%s"
			}
		`, testRepoName, testAccConf.testRepositoryVisibility)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("license_template"), knownvalue.StringExact("ms-pl")),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("gitignore_template"), knownvalue.StringExact("C++")),
					},
				},
			},
		})
	})

	t.Run("configures_topics_for_a_repository", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%stopic-%s", testResourcePrefix, randomID)
		topicsBefore := `["terraform", "testing"]`
		topicsAfter := `["terraform", "testing", "extra-topic"]`
		config := `
			resource "github_repository" "test" {
				name        = "%s"
				description = "Terraform acceptance tests %[1]s"
				topics			= %s
				visibility     = "%s"
			}
		`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, topicsBefore, testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("topics"), knownvalue.SetSizeExact(2)),
					},
				},
				{
					Config: fmt.Sprintf(config, testRepoName, topicsAfter, testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("topics"), knownvalue.SetSizeExact(3)),
					},
				},
			},
		})
	})

	t.Run("creates_a_repository_using_a_public_template", func(t *testing.T) {
		t.Parallel()
		skipIfEMUEnterprise(t)

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%stemplate-%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
			resource "github_repository" "test" {
				name        = "%s"
				description = "Terraform acceptance tests %[1]s"
				visibility  = "%s"
				template {
					owner = "%s"
					repository = "%s"
				}

			}
		`, testRepoName, testAccConf.testRepositoryVisibility, testAccConf.testPublicTemplateRepositoryOwner, testAccConf.testPublicTemplateRepository)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("is_template"), knownvalue.Bool(false)),
					},
				},
			},
		})
	})

	t.Run("creates_a_repository_using_an_org_template", func(t *testing.T) {
		t.Parallel()
		skipUnlessHasOrgs(t)

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)
		templateRepo := mustCreateTestRepository(t, withAsTemplate())

		config := fmt.Sprintf(`
resource "github_repository" "test" {
  name        = "%s"
  description = "Terraform acceptance tests"
  visibility  = "%s"

  template {
    owner      = "%s"
    repository = "%s"
  }
}
`, testRepoName, testAccConf.testRepositoryVisibility, testAccConf.owner, templateRepo.GetName())

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
				},
			},
		})
	})

	t.Run("archives_repositories_on_destroy", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)

		config := `
resource "github_repository" "test" {
	name               = "%s"
	auto_init          = true
	archive_on_destroy = true
	archived           = %s
	visibility         = "%s"
}
`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, "false", testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("archived"), knownvalue.Bool(false)),
					},
				},
				{
					Config: fmt.Sprintf(config, testRepoName, "true", testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("archived"), knownvalue.Bool(true)),
					},
				},
			},
		})
	})

	t.Run("create_private_with_forking", func(t *testing.T) {
		t.Parallel()
		skipUnlessHasOrgs(t)
		t.Skip("Skipping: the test organization does not allow private repository forking, revisit once this can be configured")

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		repoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)

		config := fmt.Sprintf(`
resource "github_repository" "test" {
	name       = "%s"
	visibility = "private"

	allow_forking = true
}
`, repoName)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("allow_forking"), knownvalue.Bool(true)),
					},
				},
			},
		})
	})

	t.Run("create_private_without_forking", func(t *testing.T) {
		t.Parallel()
		skipUnlessHasOrgs(t)
		t.Skip("Skipping: the test organization does not allow private repository forking, revisit once this can be configured")

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		repoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)

		config := fmt.Sprintf(`
		resource "github_repository" "test" {
			name       = "%s"
			visibility = "private"

			allow_forking = false
		}
		`, repoName)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("allow_forking"), knownvalue.Bool(false)),
					},
				},
			},
		})
	})

	t.Run("create_private_with_forking_unset", func(t *testing.T) {
		t.Parallel()
		skipUnlessHasOrgs(t)

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		repoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)

		config := fmt.Sprintf(`
resource "github_repository" "test" {
	name       = "%s"
	visibility = "private"
}
`, repoName)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("allow_forking"), knownvalue.NotNull()),
					},
				},
			},
		})
	})

	t.Run("update_public_to_private_allow_forking", func(t *testing.T) {
		t.Parallel()
		skipIfEMUEnterprise(t)
		t.Skip("Skipping: the test organization does not allow private repository forking, revisit once this can be configured")

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%svisibility-%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
			resource "github_repository" "test" {
				name       = "%s"
				visibility = "public"
			}
		`, testRepoName)

		configPrivate := fmt.Sprintf(`
			resource "github_repository" "test" {
				name          = "%s"
				visibility    = "private"
				allow_forking = false
			}
		`, testRepoName)

		configPrivateForking := fmt.Sprintf(`
			resource "github_repository" "test" {
				name          = "%s"
				visibility    = "private"
				allow_forking = true
			}
		`, testRepoName)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("visibility"), knownvalue.StringExact("public")),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("allow_forking"), knownvalue.Bool(true)),
					},
				},
				{
					Config: configPrivate,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("allow_forking"), knownvalue.Bool(false)),
					},
				},
				{
					Config: configPrivateForking,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("allow_forking"), knownvalue.Bool(true)),
					},
				},
			},
		})
	})

	t.Run("create_with_vulnerability_alerts", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		repoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)

		config := fmt.Sprintf(`
		resource "github_repository" "test" {
			name       = "%s"
			visibility = "%s"

			vulnerability_alerts = true
		}
		`, repoName, testAccConf.testRepositoryVisibility)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("vulnerability_alerts"), knownvalue.Bool(true)),
					},
				},
			},
		})
	})

	t.Run("create_without_vulnerability_alerts", func(t *testing.T) {
		t.Parallel()
		t.Skip("Legacy repository vulnerability_alerts API behavior is covered by github_repository_vulnerability_alerts acceptance tests.")

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		repoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)

		config := fmt.Sprintf(`
		resource "github_repository" "test" {
			name       = "%s"
			visibility = "%s"

			vulnerability_alerts = false
		}
		`, repoName, testAccConf.testRepositoryVisibility)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("vulnerability_alerts"), knownvalue.Bool(false)),
					},
				},
			},
		})
	})

	t.Run("create_with_vulnerability_alerts_unset", func(t *testing.T) {
		t.Parallel()
		t.Skip("The GitHub API returns vulnerability_alerts even when the legacy argument is unset.")

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		repoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)

		config := fmt.Sprintf(`
		resource "github_repository" "test" {
			name       = "%s"
			visibility = "%s"
		}
		`, repoName, testAccConf.testRepositoryVisibility)

		// NOTE: terraform-plugin-testing does not support asserting the nonexistence of a value
		// (no equivalent to the legacy TestCheckNoResourceAttr). We only verify creation succeeds.
		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectUnknownValue("github_repository.test", tfjsonpath.New("vulnerability_alerts")),
						},
					},
				},
			},
		})
	})

	t.Run("update_vulnerability_alerts", func(t *testing.T) {
		t.Parallel()
		t.Skip("Skipping: the test organization automatically enables Dependabot alerts on new repositories, so vulnerability_alerts cannot be disabled; revisit once this can be configured")

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		repoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)

		config := `
		resource "github_repository" "test" {
			name       = "%s"
			visibility = "%s"

			vulnerability_alerts = %t
		}
		`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, repoName, testAccConf.testRepositoryVisibility, false),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("vulnerability_alerts"), knownvalue.Bool(false)),
					},
				},
				{
					Config: fmt.Sprintf(config, repoName, testAccConf.testRepositoryVisibility, true),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("vulnerability_alerts"), knownvalue.Bool(true)),
					},
				},
			},
		})
	})

	t.Run("create_and_modify_merge_commit_strategy_without_error", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%smodify-co-str-%s", testResourcePrefix, randomID)
		mergeCommitTitle := "PR_TITLE"
		mergeCommitMessage := "BLANK"
		updatedMergeCommitTitle := "MERGE_MESSAGE"
		updatedMergeCommitMessage := "PR_TITLE"
		config := `
resource "github_repository" "test" {

		name                 = "%[1]s"
		allow_merge_commit   = true
		merge_commit_title   = "%s"
		merge_commit_message = "%s"
		visibility           = "%s"
}
`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, mergeCommitTitle, mergeCommitMessage, testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("merge_commit_title"), knownvalue.StringExact(mergeCommitTitle)),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("merge_commit_message"), knownvalue.StringExact(mergeCommitMessage)),
					},
				},
				{
					Config: fmt.Sprintf(config, testRepoName, updatedMergeCommitTitle, updatedMergeCommitMessage, testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("merge_commit_title"), knownvalue.StringExact(updatedMergeCommitTitle)),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("merge_commit_message"), knownvalue.StringExact(updatedMergeCommitMessage)),
					},
				},
			},
		})
	})

	t.Run("validate_required_fields_for_squash_merge_commit_strategy", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%smodify-sq-str-%s", testResourcePrefix, randomID)

		config := `
		resource "github_repository" "test" {
				name                        = "%s"
				squash_merge_commit_title   = "PR_TITLE"
				squash_merge_commit_message = "PR_BODY"
				visibility                  = "%s"
				%s
		}
`
		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config:      fmt.Sprintf(config, testRepoName, testAccConf.testRepositoryVisibility, "allow_squash_merge = false"),
					ExpectError: regexp.MustCompile("allow_squash_merge is required.*"),
				},
				{
					Config: fmt.Sprintf(config, testRepoName, testAccConf.testRepositoryVisibility, ""),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("allow_squash_merge"), knownvalue.Bool(true)),
					},
				},
			},
		},
		)
	})

	t.Run("validate_required_fields_for_merge_commit_strategy", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%smodify-sq-str-%s", testResourcePrefix, randomID)

		config := `
		resource "github_repository" "test" {
				name                        = "%s"
				merge_commit_title   = "PR_TITLE"
				merge_commit_message = "PR_BODY"
				visibility                  = "%s"
				%s
		}
`
		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config:      fmt.Sprintf(config, testRepoName, testAccConf.testRepositoryVisibility, "allow_merge_commit = false"),
					ExpectError: regexp.MustCompile("allow_merge_commit is required.*"),
				},
				{
					Config: fmt.Sprintf(config, testRepoName, testAccConf.testRepositoryVisibility, ""),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("allow_merge_commit"), knownvalue.Bool(true)),
					},
				},
			},
		},
		)
	})

	for _, strategy := range []struct{ allow, prefix string }{
		{allow: "allow_squash_merge", prefix: "squash_merge"},
		{allow: "allow_merge_commit", prefix: "merge"},
	} {
		t.Run(fmt.Sprintf("accepts_unknown_%s_commit_title_when_disabled", strategy.prefix), func(t *testing.T) {
			t.Parallel()

			randomID := acctest.RandString(testRandomIDLength)
			testRepoName := fmt.Sprintf("%sunknown-title-%s", testResourcePrefix, randomID)

			// terraform_data's output is unknown until apply, where it resolves the title to null
			config := fmt.Sprintf(`
			resource "terraform_data" "title" {
				input = "unused"
			}

			resource "github_repository" "test" {
				name                   = "%s"
				visibility             = "%s"
				%s                     = false
				%s_commit_title        = terraform_data.title.output == "" ? "PR_TITLE" : null
			}
`, testRepoName, testAccConf.testRepositoryVisibility, strategy.allow, strategy.prefix)

			resource.Test(t, resource.TestCase{
				ProviderFactories: providerFactories,
				Steps: []resource.TestStep{
					{
						Config: config,
						ConfigStateChecks: []statecheck.StateCheck{
							statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New(strategy.allow), knownvalue.Bool(false)),
						},
					},
				},
			})
		})
	}

	t.Run("create_and_modify_squash_merge_commit_strategy_without_error", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%smodify-sq-str-%s", testResourcePrefix, randomID)
		testRepoNameAfter := fmt.Sprintf("%s-modified", testRepoName)
		squashMergeCommitTitle := "PR_TITLE"
		squashMergeCommitMessage := "PR_BODY"
		updatedSquashMergeCommitTitle := "COMMIT_OR_PR_TITLE"
		updatedSquashMergeCommitMessage := "COMMIT_MESSAGES"

		config := `
		resource "github_repository" "test" {
				name                        = "%s"
				allow_squash_merge          = true
				squash_merge_commit_title   = "%s"
				squash_merge_commit_message = "%s"
				visibility                  = "%s"
		}
`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, squashMergeCommitTitle, squashMergeCommitMessage, testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("squash_merge_commit_title"), knownvalue.StringExact(squashMergeCommitTitle)),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("squash_merge_commit_message"), knownvalue.StringExact(squashMergeCommitMessage)),
					},
				},
				{
					Config: fmt.Sprintf(config, testRepoNameAfter, updatedSquashMergeCommitTitle, updatedSquashMergeCommitMessage, testAccConf.testRepositoryVisibility),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("squash_merge_commit_title"), knownvalue.StringExact(updatedSquashMergeCommitTitle)),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("squash_merge_commit_message"), knownvalue.StringExact(updatedSquashMergeCommitMessage)),
					},
				},
			},
		})
	})

	t.Run("manages_the_legacy_pages_feature_for_a_repository", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%slegacy-pages-%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
			resource "github_repository" "test" {
				name         = "%s"
				auto_init    = true
				visibility   = "%s"
				pages {
					build_type = "legacy"

					source {
						branch = "main"
					}
				}
			}
			`, testRepoName, testAccConf.testRepositoryVisibility)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test",
							tfjsonpath.New("pages").AtSliceIndex(0).AtMapKey("source").AtSliceIndex(0).AtMapKey("branch"),
							knownvalue.StringExact("main")),
						statecheck.ExpectKnownValue("github_repository.test",
							tfjsonpath.New("pages").AtSliceIndex(0).AtMapKey("source").AtSliceIndex(0).AtMapKey("path"),
							knownvalue.StringExact("/")),
					},
				},
			},
		})
	})

	t.Run("manages_the_pages_from_workflow_feature_for_a_repository", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%sworkflow-pages-%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
		resource "github_repository" "test" {
			name         = "%s"
			auto_init    = true
			visibility   = "%s"
			pages {
				build_type = "workflow"
			}
		}
		`, testRepoName, testAccConf.testRepositoryVisibility)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					// NOTE: terraform-plugin-testing does not support asserting the nonexistence of a value;
					// TypeList nil is represented as empty slice in JSON state
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test",
							tfjsonpath.New("pages").AtSliceIndex(0).AtMapKey("source"),
							knownvalue.ListSizeExact(0)),
					},
				},
			},
		})
	})

	t.Run("manages_the_security_feature_for_a_private_repository", func(t *testing.T) {
		t.Parallel()

		if !testAccConf.testAdvancedSecurity {
			t.Skip("Advanced Security is not enabled for this account")
		}

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%ssecurity-private-%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
			resource "github_repository" "test" {
				name        = "%s"
				description = "A repository created by Terraform to test security features"
				visibility  = "private"
				security_and_analysis {
					advanced_security {
						status = "enabled"
					}
					code_security {
						status = "enabled"
					}
					secret_scanning {
						status = "enabled"
					}
					secret_scanning_push_protection {
						status = "enabled"
					}
					secret_scanning_ai_detection {
						status = "enabled"
					}
					secret_scanning_non_provider_patterns {
						status = "enabled"
					}
				}
			}
			`, testRepoName)

		securityPath := tfjsonpath.New("security_and_analysis").AtSliceIndex(0)
		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", securityPath.AtMapKey("advanced_security").AtSliceIndex(0).AtMapKey("status"), knownvalue.StringExact("enabled")),
						statecheck.ExpectKnownValue("github_repository.test", securityPath.AtMapKey("code_security").AtSliceIndex(0).AtMapKey("status"), knownvalue.StringExact("enabled")),
						statecheck.ExpectKnownValue("github_repository.test", securityPath.AtMapKey("secret_scanning").AtSliceIndex(0).AtMapKey("status"), knownvalue.StringExact("enabled")),
						statecheck.ExpectKnownValue("github_repository.test", securityPath.AtMapKey("secret_scanning_push_protection").AtSliceIndex(0).AtMapKey("status"), knownvalue.StringExact("enabled")),
						statecheck.ExpectKnownValue("github_repository.test", securityPath.AtMapKey("secret_scanning_ai_detection").AtSliceIndex(0).AtMapKey("status"), knownvalue.StringExact("enabled")),
						statecheck.ExpectKnownValue("github_repository.test", securityPath.AtMapKey("secret_scanning_non_provider_patterns").AtSliceIndex(0).AtMapKey("status"), knownvalue.StringExact("enabled")),
					},
				},
			},
		})
	})

	t.Run("manages_the_security_feature_for_a_public_repository", func(t *testing.T) {
		t.Parallel()
		skipIfEMUEnterprise(t)
		t.Skip("Skipping: the test organization automatically enables secret scanning push protection on new public repositories, so it cannot be disabled; revisit once this can be configured")

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%ssecurity-public-%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
			resource "github_repository" "test" {
				name        = "%s"
				description = "A repository created by Terraform to test security features"
				visibility  = "public"
				security_and_analysis {
					secret_scanning {
						status = "enabled"
					}
					# seems like it can only be "enabled" for an organization that has purchased GHAS
					secret_scanning_push_protection {
						 status = "disabled"
					}
				}
			}
			`, testRepoName)

		securityPath := tfjsonpath.New("security_and_analysis").AtSliceIndex(0)
		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", securityPath.AtMapKey("secret_scanning").AtSliceIndex(0).AtMapKey("status"), knownvalue.StringExact("enabled")),
						statecheck.ExpectKnownValue("github_repository.test", securityPath.AtMapKey("secret_scanning_push_protection").AtSliceIndex(0).AtMapKey("status"), knownvalue.StringExact("disabled")),
					},
				},
			},
		})
	})

	t.Run("creates_repos_with_private_visibility", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%svisibility-private-%s", testResourcePrefix, randomID)
		config := `
			resource "github_repository" "private" {
				name       = "%s"
				visibility = "private"
			}
		`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.private", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
					},
				},
			},
		})
	})

	t.Run("creates_repos_with_internal_visibility", func(t *testing.T) {
		t.Parallel()
		skipUnlessEnterprise(t)

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%svisibility-internal-%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
			resource "github_repository" "test" {
				name       = "%s"
				visibility = "internal"
			}
		`, testRepoName)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("visibility"), knownvalue.StringExact("internal")),
					},
				},
			},
		})
	})

	t.Run("updates_repos_to_private_visibility", func(t *testing.T) {
		t.Parallel()
		skipIfEMUEnterprise(t)
		t.Skip("Skipping: the test organization automatically enables Dependabot alerts on new repositories, so vulnerability_alerts cannot be disabled; revisit once this can be configured")

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%svisibility-public-%s", testResourcePrefix, randomID)
		config := `
			resource "github_repository" "public" {
				name       = "%s"
				visibility = "%s"
				vulnerability_alerts = false
			}
		`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, "public"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.public", tfjsonpath.New("visibility"), knownvalue.StringExact("public")),
					},
				},
				{
					Config: fmt.Sprintf(config, testRepoName, "private"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.public", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
					},
				},
			},
		})
	})

	t.Run("updates_repos_to_public_visibility", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%spublic-vuln-%s", testResourcePrefix, randomID)
		config := `
resource "github_repository" "test" {
  name       = "%s"
  visibility = "%s"
}
`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, "private"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction("github_repository.test", plancheck.ResourceActionCreate),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
					},
				},
				{
					Config: fmt.Sprintf(config, testRepoName, "public"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction("github_repository.test", plancheck.ResourceActionUpdate),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("visibility"), knownvalue.StringExact("public")),
					},
				},
			},
		})
	})

	t.Run("updates_repos_to_internal_visibility", func(t *testing.T) {
		t.Parallel()
		skipUnlessEnterprise(t)
		t.Skip("Skipping: the test organization automatically enables Dependabot alerts on new repositories, so vulnerability_alerts is always set; revisit once this can be configured")

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%sinternal-vuln-%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
			resource "github_repository" "test" {
				name       = "%s"
				visibility = "private"
			}
		`, testRepoName)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					Check:  resource.TestCheckNoResourceAttr("github_repository.test", "vulnerability_alerts"),
				},
				{
					Config: strings.Replace(config,
						`}`,
						"vulnerability_alerts = true\n}", 1),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("github_repository.test", "vulnerability_alerts", "true"),
						resource.TestCheckResourceAttr("github_repository.test", "visibility", "private"),
					),
				},
			},
		})
	})

	t.Run("sets_private_visibility_for_repositories_created_by_a_template", func(t *testing.T) {
		t.Parallel()
		skipIfEMUEnterprise(t)

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%stemplate-visibility-private-%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
			resource "github_repository" "private" {
				name       = "%s"
				visibility = "private"
				template {
					owner      = "%s"
					repository = "%s"
				}
			}
		`, testRepoName, testAccConf.testPublicTemplateRepositoryOwner, testAccConf.testPublicTemplateRepository)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.private", tfjsonpath.New("visibility"), knownvalue.StringExact("private")),
						statecheck.ExpectKnownValue("github_repository.private", tfjsonpath.New("private"), knownvalue.Bool(true)),
					},
				},
			},
		})
	})

	t.Run("create_internal_repo_from_template", func(t *testing.T) {
		t.Parallel()
		skipUnlessEnterprise(t)
		skipIfEMUEnterprise(t)

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
			resource "github_repository" "test" {
				name       = "%s"
				visibility = "internal"
				template {
					owner      = "%s"
					repository = "%s"
				}
			}
		`, testRepoName, testAccConf.testPublicTemplateRepositoryOwner, testAccConf.testPublicTemplateRepository)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("visibility"), knownvalue.StringExact("internal")),
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("private"), knownvalue.Bool(true)),
					},
				},
			},
		})
	})

	t.Run("check_web_commit_signoff_required_enabled", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%scommit-signoff-%s", testResourcePrefix, randomID)
		config := `
			resource "github_repository" "test" {
				name                        = "%s"
				auto_init                   = true
				web_commit_signoff_required = %s
			}
		`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, "true"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("web_commit_signoff_required"), knownvalue.Bool(true)),
					},
				},
			},
		})
	})

	t.Run("check_web_commit_signoff_required_disabled", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%scommit-signoff-%s", testResourcePrefix, randomID)
		config := `
			resource "github_repository" "test" {
				name                        = "%s"
				auto_init                   = true
				web_commit_signoff_required = %s
			}
		`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, "false"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("web_commit_signoff_required"), knownvalue.Bool(false)),
					},
				},
			},
		})
	})

	t.Run("check_web_commit_signoff_required_not_set", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%scommit-signoff-%s", testResourcePrefix, randomID)
		config := `
			resource "github_repository" "test" {
				name                        = "%s"
				auto_init                   = true
			}
		`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("web_commit_signoff_required"), knownvalue.Bool(false)),
					},
				},
			},
		})
	})

	// TODO: Delete test when removing deprecated vulnerability_alerts attribute.
	t.Run("check_vulnerability_alerts_not_set", func(t *testing.T) {
		t.Parallel()

		t.Skip("This test should be run manually after confirming that the test organization has been correctly configured to disable setting vulnerability alerts at the repo level.")

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)

		config := `
resource "github_repository" "private" {
	name        = "%s"
	description = "%s"
	visibility  = "public"
}
`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, "foo"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.private", tfjsonpath.New("vulnerability_alerts"), knownvalue.Bool(true)),
					},
				},
				{
					Config: fmt.Sprintf(config, testRepoName, "bar"),
				},
			},
		})
	})

	t.Run("forks_a_repository_without_error", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%sfork-%s", testResourcePrefix, randomID)
		config := fmt.Sprintf(`
				resource "github_repository" "forked" {
					name         = "%s"
					description  = "Terraform acceptance test - forked repository %[1]s"
					fork         = true
					source_owner = "integrations"
					source_repo  = "terraform-provider-github"
				}
		 	`, testRepoName)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.forked", tfjsonpath.New("fork"), knownvalue.StringExact("true")),
						statecheck.ExpectKnownValue("github_repository.forked", tfjsonpath.New("html_url"), knownvalue.NotNull()),
						statecheck.ExpectKnownValue("github_repository.forked", tfjsonpath.New("ssh_clone_url"), knownvalue.NotNull()),
						statecheck.ExpectKnownValue("github_repository.forked", tfjsonpath.New("git_clone_url"), knownvalue.NotNull()),
						statecheck.ExpectKnownValue("github_repository.forked", tfjsonpath.New("http_clone_url"), knownvalue.NotNull()),
					},
				},
			},
		})
	})

	t.Run("can_update_forked_repository_properties", func(t *testing.T) {
		t.Parallel()

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%sfork-update-%s", testResourcePrefix, randomID)
		initialConfig := fmt.Sprintf(`
				resource "github_repository" "forked_update" {
					name         = "%s"
					description  = "Initial description for forked repo"
					fork         = true
					source_owner = "integrations"
					source_repo  = "terraform-provider-github"
					has_wiki     = true
					has_issues   = false
				}
		 `, testRepoName)

		updatedConfig := fmt.Sprintf(`
				resource "github_repository" "forked_update" {
					name         = "%s"
					description  = "Updated description for forked repo"
					fork         = true
					source_owner = "integrations"
					source_repo  = "terraform-provider-github"
					has_wiki     = false
					has_issues   = true
				}
		 `, testRepoName)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: initialConfig,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.forked_update", tfjsonpath.New("description"), knownvalue.StringExact("Initial description for forked repo")),
						statecheck.ExpectKnownValue("github_repository.forked_update", tfjsonpath.New("has_wiki"), knownvalue.Bool(true)),
						statecheck.ExpectKnownValue("github_repository.forked_update", tfjsonpath.New("has_issues"), knownvalue.Bool(false)),
					},
				},
				{
					Config: updatedConfig,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.forked_update", tfjsonpath.New("description"), knownvalue.StringExact("Updated description for forked repo")),
						statecheck.ExpectKnownValue("github_repository.forked_update", tfjsonpath.New("has_wiki"), knownvalue.Bool(false)),
						statecheck.ExpectKnownValue("github_repository.forked_update", tfjsonpath.New("has_issues"), knownvalue.Bool(true)),
					},
				},
				{
					ResourceName:      "github_repository.forked_update",
					ImportState:       true,
					ImportStateVerify: true,
					// The organization enables secret scanning on new repositories asynchronously, so the imported value can differ from the value read straight after creation.
					ImportStateVerifyIgnore: []string{"auto_init", "etag", "vulnerability_alerts", "ignore_vulnerability_alerts_during_read", "security_and_analysis"},
				},
			},
		})
	})
}

// TestAccGithubRepositoryOrgSettings must not call t.Parallel(), neither here nor in its subtests: the tests
// temporarily change organization-wide settings, and Go only resumes parallel tests once every serial top-level
// test has finished, so nothing else touches the organization while these run.
func TestAccGithubRepositoryOrgSettings(t *testing.T) {
	skipUnauthenticated(t)

	t.Run("check_web_commit_signoff_required_organization_enabled_but_not_set", func(t *testing.T) {
		skipUnlessHasOrgs(t)
		mustRequireWebCommitSignoffForOrganization(t, testAccConf.owner)

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%scommit-signoff-%s", testResourcePrefix, randomID)

		config := `
			resource "github_repository" "test" {
				name        = "%s"
				description = "%s"
				visibility  = "private"
			}
		`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, "foo"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.test", tfjsonpath.New("web_commit_signoff_required"), knownvalue.Bool(true)),
					},
				},
				{
					Config: fmt.Sprintf(config, testRepoName, "bar"),
				},
			},
		})
	})

	t.Run("check_allow_forking_not_set", func(t *testing.T) {
		skipUnlessHasOrgs(t)
		mustDisableForkingForOrganization(t, testAccConf.owner)

		randomID := acctest.RandStringFromCharSet(5, acctest.CharSetAlphaNum)
		testRepoName := fmt.Sprintf("%s%s", testResourcePrefix, randomID)

		config := `
resource "github_repository" "private" {
	name        = "%s"
	description = "%s"
	visibility  = "private"
}
`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, testRepoName, "foo"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.private", tfjsonpath.New("allow_forking"), knownvalue.Bool(false)),
					},
				},
				{
					// Updating an unrelated field must not send allow_forking when the organization disables it
					Config: fmt.Sprintf(config, testRepoName, "bar"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository.private", tfjsonpath.New("description"), knownvalue.StringExact("bar")),
						statecheck.ExpectKnownValue("github_repository.private", tfjsonpath.New("allow_forking"), knownvalue.Bool(false)),
					},
				},
			},
		})
	})
}

func Test_expandPages(t *testing.T) {
	t.Parallel()

	t.Run("expand_pages_configuration_with_workflow", func(t *testing.T) {
		t.Parallel()

		input := []any{map[string]any{
			"build_type": "workflow",
			"source":     []any{map[string]any{}},
		}}

		pages := expandPages(input)
		if pages == nil {
			t.Fatal("pages is nil")
		}
		if pages.GetBuildType() != "workflow" {
			t.Errorf("got %q; want %q", pages.GetBuildType(), "workflow")
		}
		if pages.GetSource().GetBranch() != "main" {
			t.Errorf("got %q; want %q", pages.GetSource().GetBranch(), "main")
		}
	})

	t.Run("expand_pages_configuration_with_source", func(t *testing.T) {
		t.Parallel()

		input := []any{map[string]any{
			"build_type": "legacy",
			"source": []any{map[string]any{
				"branch": "main",
				"path":   "/docs",
			}},
		}}

		pages := expandPages(input)
		if pages == nil {
			t.Fatal("pages is nil")
		}
		if pages.GetBuildType() != "legacy" {
			t.Errorf("got %q; want %q", pages.GetBuildType(), "legacy")
		}
		if pages.GetSource().GetBranch() != "main" {
			t.Errorf("got %q; want %q", pages.GetSource().GetBranch(), "main")
		}
		if pages.GetSource().GetPath() != "/docs" {
			t.Errorf("got %q; want %q", pages.GetSource().GetPath(), "/docs")
		}
	})
}

// recordRequests serves respond as a GitHub API and records
// "METHOD path body" for every request in order.
func recordRequests(t *testing.T, respond http.HandlerFunc) (*httptest.Server, func() []string) {
	t.Helper()

	var mu sync.Mutex
	var requests []string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		requests = append(requests, fmt.Sprintf("%s %s %s", r.Method, r.URL.Path, strings.TrimSpace(string(body))))
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		respond(w, r)
	}))
	t.Cleanup(ts.Close)

	return ts, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), requests...)
	}
}

// recordRepositoryRequests serves a minimal GitHub API that answers every
// PATCH with an archived internal repository.
func recordRepositoryRequests(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()

	return recordRequests(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPatch:
			fmt.Fprint(w, `{"name":"repo","visibility":"internal","archived":true}`)
		case strings.HasSuffix(r.URL.Path, "/vulnerability-alerts"):
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"Not Found"}`)
		}
	})
}

// patchRequests returns the PATCH requests among requests.
func patchRequests(requests []string) []string {
	var patches []string
	for _, r := range requests {
		if strings.HasPrefix(r, "PATCH ") {
			patches = append(patches, r)
		}
	}
	return patches
}

func TestGithubRepositoryUpdateArchivesLast(t *testing.T) {
	t.Parallel()

	ts, requests := recordRepositoryRequests(t)
	meta := &Owner{name: "owner", v3client: mustCreateTestGitHubClient(t, ts.URL)}

	d := schema.TestResourceDataRaw(t, resourceGithubRepository().Schema, map[string]any{
		"name":       "repo",
		"visibility": "private",
		"archived":   true,
	})
	d.SetId("repo")

	if diags := resourceGithubRepositoryUpdate(t.Context(), d, meta); diags.HasError() {
		t.Fatalf("expected no error, got: %v", diags)
	}

	var patches []string
	for _, r := range requests() {
		if strings.HasPrefix(r, "PATCH ") {
			patches = append(patches, r)
		}
	}
	if len(patches) < 2 {
		t.Fatalf("expected a general, a visibility and an archive PATCH, got: %v", patches)
	}

	last := patches[len(patches)-1]
	if want := `PATCH /repos/owner/repo {"archived":true}`; last != want {
		t.Errorf("expected the last PATCH to archive with a minimal payload\nwant: %s\n got: %s", want, last)
	}
	for _, p := range patches[:len(patches)-1] {
		if strings.Contains(p, `"archived":true`) {
			t.Errorf("repository archived before the other updates were applied: %s", p)
		}
	}
	if !strings.Contains(strings.Join(patches[:len(patches)-1], "\n"), `"visibility":"private"`) {
		t.Errorf("expected the visibility PATCH before the archive PATCH, got: %v", patches)
	}
}

func TestGithubRepositoryUpdateUnarchivesFirst(t *testing.T) {
	t.Parallel()

	ts, requests := recordRepositoryRequests(t)
	meta := &Owner{name: "owner", v3client: mustCreateTestGitHubClient(t, ts.URL)}

	r := resourceGithubRepository()
	r.CustomizeDiff = nil // needs raw plan data, which the test cannot provide
	prior := schema.TestResourceDataRaw(t, r.Schema, map[string]any{
		"name":        "repo",
		"description": "before",
		"archived":    true,
	})
	prior.SetId("repo")
	state := prior.State()
	diff, err := r.Diff(t.Context(), state, terraform.NewResourceConfigRaw(map[string]any{
		"name":        "repo",
		"description": "after",
		"archived":    false,
	}), meta)
	if err != nil {
		t.Fatal(err)
	}
	d, err := schema.InternalMap(r.Schema).Data(state, diff)
	if err != nil {
		t.Fatal(err)
	}

	if diags := resourceGithubRepositoryUpdate(t.Context(), d, meta); diags.HasError() {
		t.Fatalf("expected no error, got: %v", diags)
	}

	var patches []string
	for _, req := range requests() {
		if strings.HasPrefix(req, "PATCH ") {
			patches = append(patches, req)
		}
	}
	if len(patches) < 2 {
		t.Fatalf("expected an unarchive PATCH followed by the update, got: %v", patches)
	}
	if want := `PATCH /repos/owner/repo {"archived":false}`; patches[0] != want {
		t.Errorf("expected the first PATCH to unarchive with a minimal payload\nwant: %s\n got: %s", want, patches[0])
	}
	if !strings.Contains(patches[1], `"description":"after"`) {
		t.Errorf("expected the second PATCH to apply the other changes, got: %s", patches[1])
	}
}

func TestGithubRepositoryDeleteArchivesWithMinimalPayload(t *testing.T) {
	t.Parallel()

	ts, requests := recordRepositoryRequests(t)
	meta := &Owner{name: "owner", v3client: mustCreateTestGitHubClient(t, ts.URL)}

	d := schema.TestResourceDataRaw(t, resourceGithubRepository().Schema, map[string]any{
		"name":               "repo",
		"archive_on_destroy": true,
		"archived":           false,
		"security_and_analysis": []any{
			map[string]any{
				"advanced_security": []any{map[string]any{"status": "enabled"}},
			},
		},
	})
	d.SetId("repo")

	if diags := resourceGithubRepositoryDelete(t.Context(), d, meta); diags.HasError() {
		t.Fatalf("expected no error, got: %v", diags)
	}

	got := requests()
	want := []string{`PATCH /repos/owner/repo {"archived":true}`}
	if len(got) != 1 || got[0] != want[0] {
		t.Errorf("want %v, got %v", want, got)
	}
}

// respondWithPrivateRepository answers every request with a private repository,
// as GitHub does right after creating one.
func respondWithPrivateRepository(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		w.WriteHeader(http.StatusCreated)
	}
	fmt.Fprint(w, `{"name":"repo","visibility":"private"}`)
}

func TestGithubRepositoryCreateSendsVisibilityOnlyWhenItDiffers(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		visibility     string
		wantVisibility bool
	}{
		{visibility: "private", wantVisibility: false},
		{visibility: "internal", wantVisibility: true},
	} {
		t.Run(tc.visibility, func(t *testing.T) {
			t.Parallel()

			ts, requests := recordRequests(t, respondWithPrivateRepository)
			meta := &Owner{name: "owner", v3client: mustCreateTestGitHubClient(t, ts.URL)}

			d := schema.TestResourceDataRaw(t, resourceGithubRepository().Schema, map[string]any{
				"name":       "repo",
				"visibility": tc.visibility,
			})

			if diags := resourceGithubRepositoryCreate(t.Context(), d, meta); diags.HasError() {
				t.Fatalf("expected no error, got: %v", diags)
			}

			patches := patchRequests(requests())
			if len(patches) != 1 {
				t.Fatalf("expected one PATCH after creating the repository, got: %v", patches)
			}
			wantField := fmt.Sprintf(`"visibility":%q`, tc.visibility)
			if got := strings.Contains(patches[0], wantField); got != tc.wantVisibility {
				t.Errorf("created as private, configured %s: want %s in PATCH = %t, got PATCH: %s", tc.visibility, wantField, tc.wantVisibility, patches[0])
			}
		})
	}
}

func TestEditRepositoryWithRetry(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name        string
		firstStatus int
		firstBody   string
		wantPatches int
		wantErr     string
	}{
		{
			name:        "retries_while_previous_operation_runs",
			firstStatus: http.StatusUnprocessableEntity,
			firstBody:   `{"message":"Validation Failed","errors":[{"resource":"Repository","code":"custom","message":"A previous repository operation is still in progress"}]}`,
			wantPatches: 2,
		},
		{
			name:        "fails_on_other_validation_errors",
			firstStatus: http.StatusUnprocessableEntity,
			firstBody:   `{"message":"Validation Failed","errors":[{"resource":"Repository","code":"custom","message":"Visibility can't be changed"}]}`,
			wantPatches: 1,
			wantErr:     "Visibility can't be changed",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var mu sync.Mutex
			patches := 0
			ts, _ := recordRequests(t, func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				patches++
				first := patches == 1
				mu.Unlock()
				if first {
					w.WriteHeader(tc.firstStatus)
					fmt.Fprint(w, tc.firstBody)
					return
				}
				fmt.Fprint(w, `{"name":"repo"}`)
			})
			client := mustCreateTestGitHubClient(t, ts.URL)

			err := editRepositoryWithRetry(t.Context(), client, "owner", "repo", &github.Repository{Description: new("d")})

			switch {
			case tc.wantErr == "" && err != nil:
				t.Errorf("expected no error, got: %v", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Errorf("expected an error containing %q, got: %v", tc.wantErr, err)
			}
			mu.Lock()
			defer mu.Unlock()
			if patches != tc.wantPatches {
				t.Errorf("expected %d PATCH requests, got %d", tc.wantPatches, patches)
			}
		})
	}
}

func TestGithubRepositoryReadFollowsRename(t *testing.T) {
	t.Parallel()

	// GitHub redirects the old name to the renamed repository
	ts, _ := recordRequests(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"name":"new-name","visibility":"private"}`)
	})
	meta := &Owner{name: "owner", v3client: mustCreateTestGitHubClient(t, ts.URL)}

	d := schema.TestResourceDataRaw(t, resourceGithubRepository().Schema, map[string]any{
		"name": "old-name",
	})
	d.SetId("old-name")

	if diags := resourceGithubRepositoryRead(t.Context(), d, meta); diags.HasError() {
		t.Fatalf("expected no error, got: %v", diags)
	}

	if got := d.Id(); got != "new-name" {
		t.Errorf("expected the ID to follow the rename to %q, got %q", "new-name", got)
	}
	if got := d.Get("name"); got != "new-name" {
		t.Errorf("expected name %q, got %q", "new-name", got)
	}
}

func TestGithubRepositoryUpdateSkipsVisibilityAlreadyApplied(t *testing.T) {
	t.Parallel()

	ts, requests := recordRequests(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"name":"repo","visibility":"internal"}`)
	})
	meta := &Owner{name: "owner", v3client: mustCreateTestGitHubClient(t, ts.URL)}

	r := resourceGithubRepository()
	r.CustomizeDiff = nil // needs raw plan data, which the test cannot provide
	prior := schema.TestResourceDataRaw(t, r.Schema, map[string]any{
		"name":       "repo",
		"visibility": "private",
	})
	prior.SetId("repo")
	state := prior.State()
	diff, err := r.Diff(t.Context(), state, terraform.NewResourceConfigRaw(map[string]any{
		"name":       "repo",
		"visibility": "internal",
	}), meta)
	if err != nil {
		t.Fatal(err)
	}
	d, err := schema.InternalMap(r.Schema).Data(state, diff)
	if err != nil {
		t.Fatal(err)
	}

	if diags := resourceGithubRepositoryUpdate(t.Context(), d, meta); diags.HasError() {
		t.Fatalf("expected no error, got: %v", diags)
	}

	patches := patchRequests(requests())
	if len(patches) == 0 {
		t.Fatal("expected PATCH requests, got none")
	}
	for _, p := range patches {
		if strings.Contains(p, `"visibility"`) {
			t.Errorf("repository is already internal, so no PATCH should send visibility, got: %s", p)
		}
	}
}

func TestGithubRepositoryTopicPassesValidation(t *testing.T) {
	t.Parallel()

	resource := resourceGithubRepository()
	schema := resource.Schema["topics"].Elem.(*schema.Schema)
	diags := schema.ValidateDiagFunc("ef69e1a3-66be-40ca-bb62-4f36186aa292", cty.Path{cty.GetAttrStep{Name: "topics"}})
	if diags.HasError() {
		t.Error(fmt.Errorf("unexpected topics validation failure: %s", diags[0].Summary))
	}
}

func TestGithubRepositoryTopicFailsValidationWhenOverMaxCharacters(t *testing.T) {
	t.Parallel()

	resource := resourceGithubRepository()
	schema := resource.Schema["topics"].Elem.(*schema.Schema)

	diags := schema.ValidateDiagFunc(strings.Repeat("a", 51), cty.Path{cty.GetAttrStep{Name: "topics"}})
	if len(diags) != 1 {
		t.Error(fmt.Errorf("unexpected number of topic validation failures; expected=1; actual=%d", len(diags)))
	}
	expectedFailure := "invalid value for topics (must include only lowercase alphanumeric characters or hyphens and cannot start with a hyphen and consist of 50 characters or less)"
	actualFailure := diags[0].Summary
	if expectedFailure != actualFailure {
		t.Error(fmt.Errorf("unexpected topic validation failure; expected=%s; action=%s", expectedFailure, actualFailure))
	}
}

type resourceDataLike map[string]any

func (d resourceDataLike) GetOk(key string) (any, bool) {
	v, ok := d[key]
	return v, ok
}

func TestResourceGithubParseFullName(t *testing.T) {
	t.Parallel()

	t.Run("parses_valid_full_name", func(t *testing.T) {
		t.Parallel()

		o := "moyorg"
		r := "myrepo"

		org, repo, ok := resourceGithubParseFullName(resourceDataLike(map[string]any{"full_name": fmt.Sprintf("%s/%s", o, r)}))
		if !ok {
			t.Error("expected ok to be true, got false")
		}
		if org != o {
			t.Errorf("unexpected org (wanted %s, got %s)", o, org)
		}
		if repo != r {
			t.Errorf("unexpected repo (wanted %s, got %s)", r, repo)
		}
	})

	t.Run("handles_missing_full_name", func(t *testing.T) {
		t.Parallel()

		_, _, ok := resourceGithubParseFullName(resourceDataLike(map[string]any{}))
		if ok {
			t.Fatal("expected ok to be false, got true")
		}
	})

	t.Run("handles_malformed_full_name", func(t *testing.T) {
		t.Parallel()

		_, _, ok := resourceGithubParseFullName(resourceDataLike(map[string]any{"full_name": "malformed"}))
		if ok {
			t.Fatal("expected ok to be false, got true")
		}
	})
}

func TestGithubRepositoryNameFailsValidationWhenOverMaxCharacters(t *testing.T) {
	t.Parallel()

	resource := resourceGithubRepository()
	schema := resource.Schema["name"]

	diags := schema.ValidateDiagFunc(strings.Repeat("a", 101), cty.GetAttrPath("name"))
	if len(diags) != 1 {
		t.Error(fmt.Errorf("unexpected number of name validation failures; expected=1; actual=%d", len(diags)))
	}
	expectedFailure := "invalid value for name (must include only alphanumeric characters, underscores or hyphens and consist of 100 characters or less)"
	actualFailure := diags[0].Summary
	if expectedFailure != actualFailure {
		t.Error(fmt.Errorf("unexpected name validation failure; expected=%s; action=%s", expectedFailure, actualFailure))
	}
}

func TestGithubRepositoryNameFailsValidationWithSpace(t *testing.T) {
	t.Parallel()

	resource := resourceGithubRepository()
	schema := resource.Schema["name"]

	diags := schema.ValidateDiagFunc("test space", cty.GetAttrPath("name"))
	if len(diags) != 1 {
		t.Error(fmt.Errorf("unexpected number of name validation failures; expected=1; actual=%d", len(diags)))
	}
	expectedFailure := "invalid value for name (must include only alphanumeric characters, underscores or hyphens and consist of 100 characters or less)"
	actualFailure := diags[0].Summary
	if expectedFailure != actualFailure {
		t.Error(fmt.Errorf("unexpected name validation failure; expected=%s; action=%s", expectedFailure, actualFailure))
	}
}
