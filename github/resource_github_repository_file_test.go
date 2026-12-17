package github

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccGithubRepositoryFile(t *testing.T) {
	t.Parallel()

	skipUnauthenticated(t)

	t.Run("creates_updates_and_imports_files", func(t *testing.T) {
		t.Parallel()

		repo := mustCreateTestRepository(t)

		config := fmt.Sprintf(`
resource "github_repository_file" "test" {
  repository     = "%s"
  branch         = "%s"
  file           = "test"
  content        = "%%s"
  commit_message = "Managed by Terraform"
  commit_author  = "Terraform User"
  commit_email   = "terraform@example.com"
}
`, repo.GetName(), repo.GetDefaultBranch())

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, "bar"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("id"), knownvalue.StringExact(fmt.Sprintf("%s:test:%s", repo.GetName(), repo.GetDefaultBranch()))),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("repository_id"), knownvalue.Int64Exact(repo.GetID())),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("ref"), knownvalue.StringExact(repo.GetDefaultBranch())),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("sha"), knownvalue.StringExact("ba0e162e1c47469e3fe4b393a8bf8c569f302116")),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("commit_sha"), knownvalue.NotNull()),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("autocreate_branch"), knownvalue.Null()),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("autocreate_branch_source_branch"), knownvalue.Null()),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("autocreate_branch_source_sha"), knownvalue.Null()),
					},
				},
				{
					Config: fmt.Sprintf(config, "baz"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction("github_repository_file.test", plancheck.ResourceActionUpdate),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("sha"), knownvalue.StringExact("3f9538666251333f5fa519e01eb267d371ca9c78")),
					},
				},
				{
					ResourceName:            "github_repository_file.test",
					ImportState:             true,
					ImportStateVerify:       true,
					ImportStateVerifyIgnore: []string{"commit_message", "commit_author", "commit_email"},
				},
			},
		})
	})

	t.Run("creates_and_imports_files_on_the_default_branch_if_branch_is_omitted", func(t *testing.T) {
		t.Parallel()

		repo := mustCreateTestRepository(t)

		config := fmt.Sprintf(`
resource "github_repository_file" "test" {
  repository = "%s"
  file       = "test"
  content    = "bar"
}
`, repo.GetName())

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("id"), knownvalue.StringExact(fmt.Sprintf("%s:test:%s", repo.GetName(), repo.GetDefaultBranch()))),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("branch"), knownvalue.StringExact(repo.GetDefaultBranch())),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("ref"), knownvalue.StringExact(repo.GetDefaultBranch())),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("sha"), knownvalue.StringExact("ba0e162e1c47469e3fe4b393a8bf8c569f302116")),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("commit_sha"), knownvalue.NotNull()),
					},
				},
				{
					ResourceName:            "github_repository_file.test",
					ImportState:             true,
					ImportStateVerify:       true,
					ImportStateVerifyIgnore: []string{"commit_message"},
				},
				{
					// An ID without a branch resolves to the default branch.
					ResourceName:            "github_repository_file.test",
					ImportState:             true,
					ImportStateId:           fmt.Sprintf("%s:test:", repo.GetName()),
					ImportStateVerify:       true,
					ImportStateVerifyIgnore: []string{"commit_message"},
				},
			},
		})
	})

	t.Run("requires_commit_author_and_commit_email_together", func(t *testing.T) {
		t.Parallel()

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: `
resource "github_repository_file" "test" {
  repository     = "test"
  file           = "test"
  content        = "bar"
  commit_message = "Managed by Terraform"
  commit_author  = "Terraform User"
}
`,
					ExpectError: regexp.MustCompile("all of `commit_author,commit_email` must be specified"),
				},
				{
					Config: `
resource "github_repository_file" "test" {
  repository     = "test"
  file           = "test"
  content        = "bar"
  commit_message = "Managed by Terraform"
  commit_email   = "terraform@example.com"
}
`,
					ExpectError: regexp.MustCompile("all of `commit_author,commit_email` must be specified"),
				},
			},
		})
	})

	t.Run("refreshes_commit_sha_when_the_file_is_changed_out_of_band", func(t *testing.T) {
		t.Parallel()

		repo := mustCreateTestRepository(t)

		config := fmt.Sprintf(`
resource "github_repository_file" "test" {
  repository = "%s"
  file       = "test"
  content    = "%%s"
}
`, repo.GetName())

		var outOfBandCommitSHA string

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, "foo"),
				},
				{
					// The config matches the out of band change, so the plan is empty and commit_sha can only
					// be updated by the refresh.
					PreConfig: func() {
						outOfBandCommitSHA = mustUpdateTestRepositoryFile(t, repo, "test", "bar").GetSHA()
					},
					Config: fmt.Sprintf(config, "bar"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectEmptyPlan(),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("sha"), knownvalue.StringExact("ba0e162e1c47469e3fe4b393a8bf8c569f302116")),
						ExpectFunc(func(_ context.Context, req statecheck.CheckStateRequest) error {
							for _, r := range req.State.Values.RootModule.Resources {
								if r.Address != "github_repository_file.test" {
									continue
								}
								if got, _ := r.AttributeValues["commit_sha"].(string); got != outOfBandCommitSHA {
									return fmt.Errorf("expected commit_sha to be refreshed to %q, got %q", outOfBandCommitSHA, got)
								}
								return nil
							}
							return errors.New("github_repository_file.test not found in state")
						}),
					},
				},
			},
		})
	})

	t.Run("refreshes_commit_sha_when_the_recorded_commit_is_no_longer_on_the_branch", func(t *testing.T) {
		t.Parallel()

		// Regression test for #3586, the recorded commit must not be needed to refresh the file.
		repo := mustCreateTestRepository(t)

		config := fmt.Sprintf(`
resource "github_repository_file" "test" {
  repository = "%s"
  file       = "test"
  content    = "foo"
}
`, repo.GetName())

		var rewrittenCommitSHA string

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
				},
				{
					// The file is unchanged but the recorded commit is no longer part of the branch history.
					PreConfig: func() {
						rewrittenCommitSHA = mustRewriteTestRepositoryBranchHistory(t, repo, repo.GetDefaultBranch())
					},
					Config: config,
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectEmptyPlan(),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						ExpectFunc(func(_ context.Context, req statecheck.CheckStateRequest) error {
							for _, r := range req.State.Values.RootModule.Resources {
								if r.Address != "github_repository_file.test" {
									continue
								}
								if got, _ := r.AttributeValues["commit_sha"].(string); got != rewrittenCommitSHA {
									return fmt.Errorf("expected commit_sha to be refreshed to %q, got %q", rewrittenCommitSHA, got)
								}
								return nil
							}
							return errors.New("github_repository_file.test not found in state")
						}),
					},
				},
			},
		})
	})

	t.Run("recreates_the_file_when_it_is_deleted_out_of_band", func(t *testing.T) {
		t.Parallel()

		repo := mustCreateTestRepository(t)

		config := fmt.Sprintf(`
resource "github_repository_file" "test" {
  repository = "%s"
  file       = "test"
  content    = "foo"
}
`, repo.GetName())

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
				},
				{
					// A missing file is removed from state rather than failing the refresh.
					PreConfig: func() {
						mustDeleteRepositoryFile(t, repo, "test")
					},
					Config: config,
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction("github_repository_file.test", plancheck.ResourceActionCreate),
						},
					},
				},
			},
		})
	})

	t.Run("recreates_the_file_when_its_branch_is_deleted_out_of_band", func(t *testing.T) {
		t.Parallel()

		repo := mustCreateTestRepository(t)

		config := fmt.Sprintf(`
resource "github_repository_file" "test" {
  repository        = "%s"
  branch            = "test-branch"
  file              = "test"
  content           = "foo"
  autocreate_branch = true
}
`, repo.GetName())

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
				},
				{
					// A missing branch is removed from state rather than failing the refresh.
					PreConfig: func() {
						mustDeleteTestRepositoryBranch(t, repo, "test-branch")
					},
					Config: config,
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction("github_repository_file.test", plancheck.ResourceActionCreate),
						},
					},
				},
			},
		})
	})

	t.Run("can_be_configured_to_overwrite_files_on_create", func(t *testing.T) {
		t.Parallel()

		repo := mustCreateTestRepository(t)
		mustCreateTestRepositoryFile(t, repo, "test", "foo")

		config := fmt.Sprintf(`
resource "github_repository_file" "test" {
  repository          = "%s"
  file                = "test"
  content             = "overwritten"
  overwrite_on_create = %%t
}
`, repo.GetName())

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config:      fmt.Sprintf(config, false),
					ExpectError: regexp.MustCompile(`refusing to overwrite existing file`),
				},
				{
					Config: fmt.Sprintf(config, true),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("sha"), knownvalue.StringExact("67c1a95c2d9bb138aefeaebb319cca82e531736b")),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("commit_sha"), knownvalue.NotNull()),
					},
				},
			},
		})
	})

	t.Run("creates_files_on_an_auto_created_branch_if_the_branch_does_not_exist", func(t *testing.T) {
		t.Parallel()

		repo := mustCreateTestRepository(t)

		config := fmt.Sprintf(`
resource "github_repository_file" "test" {
  repository        = "%s"
  branch            = "does/not/exist"
  file              = "test"
  content           = "bar"
  autocreate_branch = %%t
}
`, repo.GetName())

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config:      fmt.Sprintf(config, false),
					ExpectError: regexp.MustCompile(`unexpected status code: 404 Not Found`),
				},
				{
					Config: fmt.Sprintf(config, true),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("repository_id"), knownvalue.Int64Exact(repo.GetID())),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("ref"), knownvalue.StringExact("does/not/exist")),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("sha"), knownvalue.StringExact("ba0e162e1c47469e3fe4b393a8bf8c569f302116")),
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("autocreate_branch_source_sha"), knownvalue.NotNull()),
					},
				},
			},
		})
	})

	t.Run("can_delete_files_from_archived_repositories_without_error", func(t *testing.T) {
		t.Parallel()

		repo := mustCreateTestRepository(t)

		config := fmt.Sprintf(`
resource "github_repository_file" "test" {
  repository = "%s"
  file       = "archived-test.md"
  content    = "# Test file for archived repo"
}
`, repo.GetName())

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
				},
				{
					PreConfig: func() {
						mustArchiveTestRepository(t, repo)
					},
					Config: config,
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectEmptyPlan(),
						},
					},
				},
				{
					// The file is removed from state without trying to delete it from the archived repository.
					Config: "# no resources",
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction("github_repository_file.test", plancheck.ResourceActionDestroy),
						},
					},
				},
			},
		})
	})

	t.Run("supports_colons_in_the_file_path", func(t *testing.T) {
		t.Parallel()

		repo := mustCreateTestRepository(t)

		filePathWithColon := "repro/example:one.yaml"

		config := fmt.Sprintf(`
resource "github_repository_file" "test" {
  repository = "%s"
  file       = "%s"
  content    = "bar"
}
`, repo.GetName(), filePathWithColon)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_repository_file.test", tfjsonpath.New("id"), knownvalue.StringExact(fmt.Sprintf("%s:%s:%s", repo.GetName(), escapeIDPart(filePathWithColon), repo.GetDefaultBranch()))),
					},
				},
				{
					ResourceName:            "github_repository_file.test",
					ImportState:             true,
					ImportStateVerify:       true,
					ImportStateVerifyIgnore: []string{"commit_message"},
				},
			},
		})
	})

	t.Run("does_not_update_the_file_when_only_the_commit_message_changes", func(t *testing.T) {
		t.Parallel()

		repo := mustCreateTestRepository(t)

		config := fmt.Sprintf(`
resource "github_repository_file" "test" {
  repository     = "%s"
  file           = "test"
  content        = "%%s"
  commit_message = "%%s"
}
`, repo.GetName())

		expectLatestCommitMessage := func(message string) statecheck.StateCheck {
			return ExpectFunc(func(ctx context.Context, _ statecheck.CheckStateRequest) error {
				commit, err := fileCommit(ctx, testAccConf.meta.v3client, testAccConf.meta.name, repo.GetName(), repo.GetDefaultBranch(), "test")
				if err != nil {
					return err
				}
				if got := commit.GetCommit().GetMessage(); got != message {
					return fmt.Errorf("expected latest commit message %q, got %q", message, got)
				}

				return nil
			})
		}

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(config, "foo", "First message"),
					ConfigStateChecks: []statecheck.StateCheck{
						expectLatestCommitMessage("First message"),
					},
				},
				{
					// Only the commit message changes so there is nothing to write.
					Config: fmt.Sprintf(config, "foo", "Second message"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectEmptyPlan(),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						expectLatestCommitMessage("First message"),
					},
				},
				{
					// The new commit message is used when the content changes as well.
					Config: fmt.Sprintf(config, "bar", "Second message"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction("github_repository_file.test", plancheck.ResourceActionUpdate),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						expectLatestCommitMessage("Second message"),
					},
				},
			},
		})
	})
}
