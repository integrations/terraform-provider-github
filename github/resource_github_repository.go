package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/go-github/v92/github"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/customdiff"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceGithubRepository() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceGithubRepositoryCreate,
		ReadContext:   resourceGithubRepositoryRead,
		UpdateContext: resourceGithubRepositoryUpdate,
		DeleteContext: resourceGithubRepositoryDelete,
		Importer: &schema.ResourceImporter{
			StateContext: resourceGithubRepositoryImport,
		},

		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(5 * time.Minute),
			Read:   schema.DefaultTimeout(5 * time.Minute),
			Update: schema.DefaultTimeout(5 * time.Minute),
			Delete: schema.DefaultTimeout(5 * time.Minute),
		},

		SchemaVersion: 1,
		StateUpgraders: []schema.StateUpgrader{
			{
				Type:    resourceGithubRepositoryResourceV0().CoreConfigSchema().ImpliedType(),
				Upgrade: resourceGithubRepositoryInstanceStateUpgradeV0,
				Version: 0,
			},
		},

		Description: "Resource to create and manage a GitHub repository.",

		Schema: map[string]*schema.Schema{
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringMatch(regexp.MustCompile(`^[-a-zA-Z0-9_.]{1,100}$`), "must include only alphanumeric characters, underscores or hyphens and consist of 100 characters or less")),
				Description:      "The name of the repository.",
			},
			"description": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "A description of the repository.",
			},
			"homepage_url": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "URL of a page describing the project.",
			},
			"private": {
				Type:          schema.TypeBool,
				Computed:      true, // is affected by "visibility"
				Optional:      true,
				ConflictsWith: []string{"visibility"},
				Description:   "Set to 'true' to create a private repository. Repositories are created as public (e.g. open source) by default. Deprecated: use `visibility` instead.",
				Deprecated:    "use `visibility` instead",
			},
			"visibility": {
				Type:             schema.TypeString,
				Optional:         true,
				Computed:         true, // is affected by "private"
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"public", "private", "internal"}, false)),
				Description:      "Can be 'public' or 'private'. If your organization is associated with an enterprise account using GitHub Enterprise Cloud or GitHub Enterprise Server 2.20+, visibility can also be 'internal'. The visibility parameter overrides the private parameter.",
			},
			// terraform-sdk-provider doesn't properly support tristate booleans: https://github.com/hashicorp/terraform-plugin-sdk/issues/817
			// Using TypeString as the best alternative for now.
			"fork": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "Set to 'true' to create a fork of an existing repository. When set to 'true', both 'source_owner' and 'source_repo' must also be specified.",
			},
			"source_owner": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "The GitHub username or organization that owns the repository being forked. Required when 'fork' is 'true'.",
			},
			"source_repo": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "The name of the repository to fork. Required when 'fork' is 'true'.",
			},
			"security_and_analysis": {
				Type:        schema.TypeList,
				Optional:    true,
				Computed:    true,
				MaxItems:    1,
				Description: "The repository's [security and analysis](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/enabling-features-for-your-repository/managing-security-and-analysis-settings-for-your-repository) configuration. To use this parameter you must have admin permissions for the repository or be an owner or security manager for the organization that owns the repository.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"advanced_security": {
							Type:        schema.TypeList,
							Optional:    true,
							MaxItems:    1,
							Description: "The advanced security configuration for the repository. If a repository's visibility is 'public', advanced security is always enabled and cannot be changed, so this setting cannot be supplied.",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"status": {
										Type:             schema.TypeString,
										Required:         true,
										ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"enabled", "disabled"}, false)),
										Description:      "Set to 'enabled' to enable advanced security features on the repository. Can be 'enabled' or 'disabled'.",
									},
								},
							},
						},
						"code_security": {
							Type:        schema.TypeList,
							Optional:    true,
							MaxItems:    1,
							Description: "The code security configuration for the repository.",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"status": {
										Type:             schema.TypeString,
										Required:         true,
										ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"enabled", "disabled"}, false)),
										Description:      "Set to `enabled` to enable GitHub Code Security on the repository. Can be `enabled` or `disabled`. If set to `enabled`, the repository's visibility must be `public`, `security_and_analysis[0].advanced_security[0].status` must also be set to `enabled`, or your Organization must have split licensing for Advanced security.",
									},
								},
							},
						},
						"secret_scanning": {
							Type:        schema.TypeList,
							Optional:    true,
							MaxItems:    1,
							Description: "The secret scanning configuration for the repository.",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"status": {
										Type:             schema.TypeString,
										Required:         true,
										ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"enabled", "disabled"}, false)),
										Description:      "Set to `enabled` to enable secret scanning on the repository. Can be `enabled` or `disabled`. If set to `enabled`, the repository's visibility must be `public`, `security_and_analysis[0].advanced_security[0].status` must also be set to `enabled`, or your Organization must have split licensing for Advanced security.",
									},
								},
							},
						},
						"secret_scanning_push_protection": {
							Type:        schema.TypeList,
							Optional:    true,
							MaxItems:    1,
							Description: "The secret scanning push protection configuration for the repository.",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"status": {
										Type:             schema.TypeString,
										Required:         true,
										ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"enabled", "disabled"}, false)),
										Description:      "Set to `enabled` to enable secret scanning push protection on the repository. Can be `enabled` or `disabled`. If set to `enabled`, the repository's visibility must be `public`, `security_and_analysis[0].advanced_security[0].status` must also be set to `enabled`, or your Organization must have split licensing for Advanced security.",
									},
								},
							},
						},
						"secret_scanning_ai_detection": {
							Type:        schema.TypeList,
							Optional:    true,
							MaxItems:    1,
							Description: "The secret scanning AI detection configuration for this repository.",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"status": {
										Type:             schema.TypeString,
										Required:         true,
										ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"enabled", "disabled"}, false)),
										Description:      "Set to `enabled` to enable secret scanning AI detection on the repository. Can be `enabled` or `disabled`. If set to `enabled`, the repository's visibility must be `public`, `security_and_analysis[0].advanced_security[0].status` must also be set to `enabled`, or your Organization must have split licensing for Advanced security.",
									},
								},
							},
						},
						"secret_scanning_non_provider_patterns": {
							Type:        schema.TypeList,
							Optional:    true,
							MaxItems:    1,
							Description: "The secret scanning non-provider patterns configuration for this repository.",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"status": {
										Type:             schema.TypeString,
										Required:         true,
										ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"enabled", "disabled"}, false)),
										Description:      "Set to `enabled` to enable secret scanning non-provider patterns on the repository. Can be `enabled` or `disabled`. If set to `enabled`, the repository's visibility must be `public`, `security_and_analysis[0].advanced_security[0].status` must also be set to `enabled`, or your Organization must have split licensing for Advanced security.",
									},
								},
							},
						},
					},
				},
			},
			"has_issues": {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Set to 'true' to enable the GitHub Issues features on the repository.",
			},
			"has_discussions": {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Set to 'true' to enable GitHub Discussions on the repository. Defaults to 'false'.",
			},
			"has_projects": {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Set to 'true' to enable the GitHub Projects features on the repository. Per the GitHub [documentation](https://developer.github.com/v3/repos/#create) when in an organization that has disabled repository projects it will default to 'false' and will otherwise default to 'true'. If you specify 'true' when it has been disabled it will return an error.",
			},
			"has_downloads": {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "This attribute has no effect, as the GitHub API no longer supports downloads on repositories.",
				Deprecated:  "This attribute is no longer in use, but it hasn't been removed yet. It will be removed in a future version. See https://github.com/orgs/community/discussions/102145#discussioncomment-8351756",
			},
			"has_wiki": {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Set to 'true' to enable the GitHub Wiki features on the repository.",
			},
			"is_template": {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Set to 'true' to tell GitHub that this is a template repository.",
			},
			"allow_merge_commit": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Set to 'false' to disable merge commits on the repository.",
			},
			"allow_squash_merge": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Set to 'false' to disable squash merges on the repository.",
			},
			"allow_rebase_merge": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Set to 'false' to disable rebase merges on the repository.",
			},
			"allow_auto_merge": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Set to 'true' to allow auto-merging pull requests on the repository.",
			},
			"allow_forking": {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Configure private forking for organization owned private and internal repositories; set to 'true' to enable, 'false' to disable, and leave unset for the default behaviour. Configuring this requires that private forking is not being explicitly configured at the organization level.",
			},
			"squash_merge_commit_title": {
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "COMMIT_OR_PR_TITLE",
				Description: "Can be 'PR_TITLE' or 'COMMIT_OR_PR_TITLE' for a default squash merge commit title. Applicable only if 'allow_squash_merge' is 'true'.",
			},
			"squash_merge_commit_message": {
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "COMMIT_MESSAGES",
				Description: "Can be 'PR_BODY', 'COMMIT_MESSAGES', or 'BLANK' for a default squash merge commit message. Applicable only if 'allow_squash_merge' is 'true'.",
			},
			"merge_commit_title": {
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "MERGE_MESSAGE",
				Description: "Can be 'PR_TITLE' or 'MERGE_MESSAGE' for a default merge commit title. Applicable only if 'allow_merge_commit' is 'true'.",
			},
			"merge_commit_message": {
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "PR_TITLE",
				Description: "Can be 'PR_BODY', 'PR_TITLE', or 'BLANK' for a default merge commit message. Applicable only if 'allow_merge_commit' is 'true'.",
			},
			"delete_branch_on_merge": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Automatically delete head branch after a pull request is merged. Defaults to 'false'.",
			},
			"web_commit_signoff_required": {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Require contributors to sign off on web-based commits. See more in the [GitHub documentation](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/managing-repository-settings/managing-the-commit-signoff-policy-for-your-repository).",
			},
			"auto_init": {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Set to 'true' to produce an initial commit in the repository.",
			},
			"default_branch": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "The name of the default branch of the repository. NOTE: This can only be set after a repository has already been created, and after a correct reference has been created for the target branch inside the repository. This means a user will have to omit this parameter from the initial repository creation and create the target branch inside of the repository prior to setting this attribute.",
				Deprecated:  "Use the github_branch_default resource instead",
			},
			"license_template": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Use the name of the template without the extension. For example, 'mit' or 'mpl-2.0'.",
			},
			"gitignore_template": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Use the name of the template without the extension. For example, 'Haskell'.",
			},
			"archived": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Specifies if the repository should be archived. Defaults to 'false'.",
			},
			"archive_on_destroy": {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Set to 'true' to archive the repository instead of deleting on destroy.",
			},
			"pages": {
				Type:        schema.TypeList,
				MaxItems:    1,
				Optional:    true,
				Description: "The repository's GitHub Pages configuration.",
				Deprecated:  "Use the github_repository_pages resource instead. This field will be removed in a future version.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"source": {
							Type:        schema.TypeList,
							MaxItems:    1,
							Optional:    true,
							Description: "The source branch and directory for the rendered Pages site.",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"branch": {
										Type:        schema.TypeString,
										Required:    true,
										Description: "The repository branch used to publish the site's source files. (i.e. 'main' or 'gh-pages').",
									},
									"path": {
										Type:        schema.TypeString,
										Optional:    true,
										Default:     "/",
										Description: "The repository directory from which the site publishes (Default: '/')",
									},
								},
							},
						},
						"build_type": {
							Type:             schema.TypeString,
							Optional:         true,
							Default:          "legacy",
							Description:      "The type of GitHub Pages site to build. Can be 'legacy' or 'workflow'. If you use 'legacy' as build type you need to set the option 'source'.",
							ValidateDiagFunc: validateValueFunc([]string{"legacy", "workflow"}),
						},
						"cname": {
							Type:        schema.TypeString,
							Optional:    true,
							Description: "The custom domain for the repository. This can only be set after the repository has been created.",
						},
						"custom_404": {
							Type:        schema.TypeBool,
							Computed:    true,
							Description: "Whether the rendered GitHub Pages site has a custom 404 page",
						},
						"html_url": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The absolute URL (including scheme) of the rendered GitHub Pages site e.g. `https://username.github.io`.",
						},
						"status": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The Pages build status of the latest build e.g. `building`, `built` `errored`.",
						},
						"url": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The API URL of the rendered GitHub Pages site.",
						},
					},
				},
			},
			"topics": {
				Type:        schema.TypeSet,
				Optional:    true,
				Computed:    true,
				Description: "The list of topics of the repository. Use the `github_repository_topics` resource instead.",
				Deprecated:  "Use the `github_repository_topics` resource instead. This field will be removed in a future version.",
				Elem: &schema.Schema{
					Type:             schema.TypeString,
					ValidateDiagFunc: validation.ToDiagFunc(validation.StringMatch(regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,49}$`), "must include only lowercase alphanumeric characters or hyphens and cannot start with a hyphen and consist of 50 characters or less")),
				},
			},
			"vulnerability_alerts": {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Configure [Dependabot security alerts](https://help.github.com/en/github/managing-security-vulnerabilities/about-security-alerts-for-vulnerable-dependencies) for vulnerable dependencies; set to 'true' to enable, set to 'false' to disable, and leave unset for the default behavior. Configuring this requires that alerts are not being explicitly configured at the organization level. This field will be removed in a future version. Use the 'github_repository_vulnerability_alerts' resource instead.",
				Deprecated:  "Use the github_repository_vulnerability_alerts resource instead. This field will be removed in a future version.",
			},
			"ignore_vulnerability_alerts_during_read": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "This is ignored as the provider now handles lack of permissions automatically. This field will be removed in a future version.",
				Deprecated:  "This is ignored as the provider now handles lack of permissions automatically. This field will be removed in a future version.",
			},
			"full_name": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "A string of the form 'orgname/reponame'.",
			},
			"html_url": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "URL to the repository on the web.",
			},
			"ssh_clone_url": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "URL that can be provided to 'git clone' to clone the repository via SSH.",
			},
			"svn_url": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "URL that can be provided to 'svn checkout' to check out the repository via GitHub's Subversion protocol emulation.",
			},
			"git_clone_url": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "URL that can be provided to 'git clone' to clone the repository anonymously via the git protocol.",
			},
			"http_clone_url": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "URL that can be provided to 'git clone' to clone the repository via HTTPS.",
			},
			"etag": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "An etag representing the repository object.",
			},
			"primary_language": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The primary language of the repository. This is the language with the largest number of bytes of code, as determined by GitHub's linguist library.",
			},
			"template": {
				Type:        schema.TypeList,
				Optional:    true,
				MaxItems:    1,
				Description: "Use a template repository to create this resource.\n\n  ~> **Note on `internal` visibility with templates**: When creating a repository from a template with `visibility = \"internal\"`, the provider uses a two-step process due to GitHub API limitations. The template creation API only supports a `private` boolean parameter. Therefore, repositories with `visibility = \"internal\"` are initially created as private and then immediately updated to internal visibility. This ensures internal repositories are never exposed publicly during creation.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"include_all_branches": {
							Type:        schema.TypeBool,
							Optional:    true,
							Default:     false,
							Description: "Whether the new repository should include all the branches from the template repository (defaults to 'false', which includes only the default branch from the template).",
						},
						"owner": {
							Type:        schema.TypeString,
							Required:    true,
							Description: "The GitHub organization or user the template repository is owned by.",
						},
						"repository": {
							Type:        schema.TypeString,
							Required:    true,
							Description: "The name of the template repository.",
						},
					},
				},
			},
			"node_id": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "GraphQL global node id for use with v4 API.",
			},
			"repo_id": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "GitHub ID for the repository.",
			},
			"allow_update_branch": {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Set to 'true' to always suggest updating pull request branches.",
			},
		},
		CustomizeDiff: customdiff.All(
			customDiffFunction,
			customdiff.ForceNewIfChange("fork", valueChangedButNotEmpty),
			customdiff.ForceNewIfChange("source_repo", valueChangedButNotEmpty),
			customdiff.ForceNewIfChange("source_owner", valueChangedButNotEmpty),
			diffETag,
		),
	}
}

// valueChangedButNotEmpty is a customdiff function that triggers recreation of the resource
// if the field's value changes from a non-empty state to a different non-empty value.
func valueChangedButNotEmpty(ctx context.Context, oldVal, newVal, meta any) bool {
	oldValStr := oldVal.(string)
	newValStr := newVal.(string)
	return oldValStr != "" && oldValStr != newValStr
}

func customDiffFunction(ctx context.Context, diff *schema.ResourceDiff, v any) error {
	if diff.HasChange("name") {
		if err := diff.SetNewComputed("full_name"); err != nil {
			return err
		}
	}

	// An unknown value may still resolve to null, so only a known, non-null value counts as set
	rawConfig := diff.GetRawConfig()
	isSet := func(attr string) bool {
		v := rawConfig.GetAttr(attr)
		return !v.IsNull() && v.IsKnown()
	}

	// We need to check the `allow_squash_merge` flag by checking if the `squash_merge_commit_title` and `squash_merge_commit_message` are set in the configuration.
	isSquashMergeCommitTitleSet := isSet("squash_merge_commit_title")
	isSquashMergeCommitMessageSet := isSet("squash_merge_commit_message")
	if (isSquashMergeCommitMessageSet || isSquashMergeCommitTitleSet) && diff.NewValueKnown("allow_squash_merge") {
		allowSquashMerge, _ := diff.Get("allow_squash_merge").(bool)
		if !allowSquashMerge {
			return fmt.Errorf("allow_squash_merge is required when squash_merge_commit_title or squash_merge_commit_message is set")
		}
	}

	// We need to check the `allow_merge_commit` flag by checking if the `merge_commit_title` and `merge_commit_message` are set in the configuration.
	isMergeCommitTitleSet := isSet("merge_commit_title")
	isMergeCommitMessageSet := isSet("merge_commit_message")
	if (isMergeCommitMessageSet || isMergeCommitTitleSet) && diff.NewValueKnown("allow_merge_commit") {
		allowMergeCommit, _ := diff.Get("allow_merge_commit").(bool)
		if !allowMergeCommit {
			return fmt.Errorf("allow_merge_commit is required when merge_commit_title or merge_commit_message is set")
		}
	}

	return nil
}

func calculateVisibility(d *schema.ResourceData) string {
	if value, ok := d.GetOk("visibility"); ok {
		return value.(string)
	}

	if value, ok := d.GetOk("private"); ok {
		if value.(bool) {
			return "private"
		} else {
			return "public"
		}
	}

	return "public"
}

func tryGetSecurityAndAnalysisSettingStatus(securityAndAnalysis map[string]any, setting string) (bool, string) {
	value, ok := securityAndAnalysis[setting]
	if !ok {
		return false, ""
	}

	asList := value.([]any)
	if len(asList) == 0 || asList[0] == nil {
		return false, ""
	}

	return true, asList[0].(map[string]any)["status"].(string)
}

func calculateSecurityAndAnalysis(d *schema.ResourceData) *github.SecurityAndAnalysis {
	value, ok := d.GetOk("security_and_analysis")
	if !ok {
		return nil
	}

	asList := value.([]any)
	if len(asList) == 0 || asList[0] == nil {
		return nil
	}

	lookup := asList[0].(map[string]any)

	var securityAndAnalysis github.SecurityAndAnalysis

	if ok, status := tryGetSecurityAndAnalysisSettingStatus(lookup, "advanced_security"); ok {
		securityAndAnalysis.AdvancedSecurity = &github.AdvancedSecurity{
			Status: new(status),
		}
	}
	if ok, status := tryGetSecurityAndAnalysisSettingStatus(lookup, "secret_scanning"); ok {
		securityAndAnalysis.SecretScanning = &github.SecretScanning{
			Status: new(status),
		}
	}
	if ok, status := tryGetSecurityAndAnalysisSettingStatus(lookup, "secret_scanning_push_protection"); ok {
		securityAndAnalysis.SecretScanningPushProtection = &github.SecretScanningPushProtection{
			Status: new(status),
		}
	}

	return &securityAndAnalysis
}

func resourceGithubRepositoryObject(d *schema.ResourceData) *github.Repository {
	visibility := calculateVisibility(d)

	repository := &github.Repository{
		Name:                new(d.Get("name").(string)),
		Description:         new(d.Get("description").(string)),
		Homepage:            new(d.Get("homepage_url").(string)),
		Visibility:          new(visibility),
		HasIssues:           new(d.Get("has_issues").(bool)),
		HasDiscussions:      new(d.Get("has_discussions").(bool)),
		HasProjects:         new(d.Get("has_projects").(bool)),
		HasWiki:             new(d.Get("has_wiki").(bool)),
		IsTemplate:          new(d.Get("is_template").(bool)),
		AllowMergeCommit:    new(d.Get("allow_merge_commit").(bool)),
		AllowSquashMerge:    new(d.Get("allow_squash_merge").(bool)),
		AllowRebaseMerge:    new(d.Get("allow_rebase_merge").(bool)),
		AllowAutoMerge:      new(d.Get("allow_auto_merge").(bool)),
		DeleteBranchOnMerge: new(d.Get("delete_branch_on_merge").(bool)),
		AutoInit:            new(d.Get("auto_init").(bool)),
		LicenseTemplate:     new(d.Get("license_template").(string)),
		GitignoreTemplate:   new(d.Get("gitignore_template").(string)),
		Archived:            new(d.Get("archived").(bool)),
		Topics:              expandStringList(d.Get("topics").(*schema.Set).List()),
		AllowUpdateBranch:   new(d.Get("allow_update_branch").(bool)),
		SecurityAndAnalysis: calculateSecurityAndAnalysis(d),
	}

	// only configure merge commit if we are in commit merge strategy
	allowMergeCommit, ok := d.Get("allow_merge_commit").(bool)
	if ok {
		if allowMergeCommit {
			repository.MergeCommitTitle = new(d.Get("merge_commit_title").(string))
			repository.MergeCommitMessage = new(d.Get("merge_commit_message").(string))
		}
	}

	// only configure squash commit if we are in squash merge strategy
	allowSquashMerge, ok := d.Get("allow_squash_merge").(bool)
	if ok {
		if allowSquashMerge {
			repository.SquashMergeCommitTitle = new(d.Get("squash_merge_commit_title").(string))
			repository.SquashMergeCommitMessage = new(d.Get("squash_merge_commit_message").(string))
		}
	}

	// only configure allow forking if repository is not public
	if visibility != "public" && (d.IsNewResource() || d.HasChange("allow_forking")) {
		if allowForking, ok := d.GetOkExists("allow_forking"); ok { //nolint:staticcheck // SA1019 // We sometimes need to use GetOkExists for booleans
			if val, ok := allowForking.(bool); ok {
				repository.AllowForking = new(val)
			}
		}
	}

	// only configure web commit signoff if explicitly set in the configuration
	if d.IsNewResource() || d.HasChange("web_commit_signoff_required") {
		if webCommitSignoffRequired, ok := d.GetOkExists("web_commit_signoff_required"); ok { //nolint:staticcheck // SA1019 // We sometimes need to use GetOkExists for booleans
			if val, ok := webCommitSignoffRequired.(bool); ok {
				repository.WebCommitSignoffRequired = new(val)
			}
		}
	}

	return repository
}

func resourceGithubRepositoryCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, _ := m.(*Owner)
	client := meta.v3client

	if branchName, hasDefaultBranch := d.GetOk("default_branch"); hasDefaultBranch && (branchName != "main") {
		return diag.Errorf("cannot set the default branch on a new repository to something other than 'main'")
	}

	repoReq := resourceGithubRepositoryObject(d)
	owner := meta.name
	repoName := repoReq.GetName()

	var upstreamRepo *github.Repository

	if template, ok := d.GetOk("template"); ok {
		templateConfigBlocks, _ := template.([]any)
		templateConfigBlock := templateConfigBlocks[0]

		templateConfigMap, ok := templateConfigBlock.(map[string]any)
		if !ok {
			return diag.FromErr(errors.New("failed to unpack template configuration block"))
		}

		templateRepo, ok := templateConfigMap["repository"].(string)
		if !ok {
			return diag.FromErr(errors.New("failed to unpack template repository name"))
		}
		templateRepoOwner, ok := templateConfigMap["owner"].(string)
		if !ok {
			return diag.FromErr(errors.New("failed to unpack template repository owner"))
		}
		includeAllBranches, ok := templateConfigMap["include_all_branches"].(bool)
		if !ok {
			return diag.FromErr(errors.New("failed to unpack template include_all_branches"))
		}

		// Template API only supports Private boolean, so treat "internal" as private, then update via PATCH.
		private := repoReq.GetVisibility() != "public"

		templateRepoReq := github.TemplateRepoRequest{
			Name:               repoName,
			Owner:              new(owner),
			Description:        new(repoReq.GetDescription()),
			Private:            new(private),
			IncludeAllBranches: new(includeAllBranches),
		}

		repo, _, err := client.Repositories.CreateFromTemplate(ctx,
			templateRepoOwner,
			templateRepo,
			templateRepoReq,
		)
		if err != nil {
			return diag.FromErr(err)
		}

		upstreamRepo = repo
	} else if d.Get("fork").(string) == "true" {
		// Handle repository forking
		sourceOwner := d.Get("source_owner").(string)
		sourceRepo := d.Get("source_repo").(string)
		requestedName := d.Get("name").(string)
		tflog.Info(ctx, "Creating fork", map[string]any{"source_owner": sourceOwner, "source_repo": sourceRepo, "owner": owner})

		if sourceOwner == "" || sourceRepo == "" {
			return diag.Errorf("source_owner and source_repo must be provided when forking a repository")
		}

		// Create the fork using the GitHub client library
		opts := &github.RepositoryCreateForkOptions{
			Name: requestedName,
		}

		if meta.IsOrganization {
			opts.Organization = owner
		}

		fork, resp, err := client.Repositories.CreateFork(ctx, sourceOwner, sourceRepo, opts)

		if err != nil {
			// Handle accepted error (202) which means the fork is being created asynchronously
			acceptedError := &github.AcceptedError{}
			if errors.As(err, &acceptedError) {
				tflog.Info(ctx, "Fork is being created asynchronously")
				// Despite the 202 status, the API should still return preliminary fork information
				if fork == nil {
					return diag.Errorf("fork information not available after accepted status")
				}
				tflog.Debug(ctx, "Fork name", map[string]any{"name": fork.GetName()})
			} else {
				return diag.Errorf("failed to create fork: %s", err.Error())
			}
		} else if resp != nil {
			tflog.Debug(ctx, "Fork response status", map[string]any{"status": resp.StatusCode})
		}

		upstreamRepo = fork

		tflog.Info(ctx, "Fork created", map[string]any{"name": fork.GetName()})
	} else {
		// Create without a repository template

		var err error
		var repoOwner string
		if meta.IsOrganization {
			repoOwner = owner
		} else {
			// Note: This exists due to the `go-github` library, which chooses endpoints based on the owner being empty or not
			tflog.Info(ctx, "Creating repository for authenticated user")
			repoOwner = ""
		}

		upstreamRepo, _, err = client.Repositories.Create(ctx, repoOwner, repoReq)
		if err != nil {
			return diag.FromErr(err)
		}
	}
	d.SetId(upstreamRepo.GetName()) // TODO: To be able to support repos for different owners, this needs to be updated to something like `buildID(owner,repo.GetName()`

	topics := repoReq.Topics
	if len(topics) > 0 {
		_, _, err := client.Repositories.ReplaceAllTopics(ctx, owner, repoName, topics)
		if err != nil {
			return diag.FromErr(err)
		}
	}

	pages := expandPages(d.Get("pages").([]any))
	if pages != nil {
		_, _, err := client.Repositories.EnablePages(ctx, owner, repoName, pages)
		if err != nil {
			return diag.FromErr(err)
		}
	}

	// Only a template-created repository can differ, as the template API knows only private or public
	if upstreamRepo.GetVisibility() == repoReq.GetVisibility() {
		repoReq.Visibility = nil
	}

	tflog.Info(ctx, "Patching repository to ensure all configurations are applied", map[string]any{"owner": owner, "name": repoName})
	err := editRepositoryWithRetry(ctx, client, owner, repoName, repoReq) // This addresses timing issues with Internal repos created from a Template
	if err != nil {
		return diag.FromErr(err)
	}

	if v, ok := d.GetOkExists("vulnerability_alerts"); ok { //nolint:staticcheck // SA1019 // We sometimes need to use GetOkExists for booleans
		if val, ok := v.(bool); ok {
			if err := updateVulnerabilityAlerts(ctx, client, owner, repoName, val); err != nil {
				return diag.FromErr(err)
			}
		}
	}

	// Fetch final repo state after all mutations and set Computed fields
	finalRepo, resp, err := client.Repositories.Get(ctx, owner, d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	if meta.storeEtag {
		if err := d.Set("etag", resp.Header.Get("ETag")); err != nil {
			return diag.FromErr(err)
		}
	}

	if diags := setResourceFieldsFromRepo(ctx, d, client, owner, finalRepo); diags.HasError() {
		return diags
	}

	return nil
}

func resourceGithubRepositoryRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, _ := m.(*Owner)
	client := meta.v3client

	owner := meta.name
	repoName := d.Id()

	// When the user has not authenticated the provider, AnonymousHTTPClient is used, therefore owner == "". In this
	// case lookup the owner in the data, and use that, if present.
	if explicitOwner, _, ok := resourceGithubParseFullName(d); ok && owner == "" {
		owner = explicitOwner
	}

	if !d.IsNewResource() {
		ctx = context.WithValue(ctx, ctxEtag, d.Get("etag").(string))
	}

	repo, resp, err := client.Repositories.Get(ctx, owner, repoName)
	if err != nil {
		if ghErr, ok := errors.AsType[*github.ErrorResponse](err); ok {
			if ghErr.Response.StatusCode == http.StatusNotModified {
				return nil
			}
			if ghErr.Response.StatusCode == http.StatusNotFound {
				tflog.Info(ctx, "Removing repository from state because it no longer exists in GitHub", map[string]any{"owner": owner, "name": repoName})
				d.SetId("")
				return nil
			}
		}
		return diag.FromErr(err)
	}
	d.SetId(repo.GetName()) // GitHub redirects a renamed repository's old name, so the name can differ from the ID

	if meta.storeEtag {
		if err := d.Set("etag", resp.Header.Get("ETag")); err != nil {
			return diag.FromErr(err)
		}
	}

	if diags := setResourceFieldsFromRepo(ctx, d, client, owner, repo); diags.HasError() {
		return diags
	}

	return nil
}

func resourceGithubRepositoryUpdate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	// Can only update a repository if it is not archived or the update is to
	// archive or unarchive the repository
	if d.Get("archived").(bool) && !d.HasChange("archived") {
		tflog.Info(ctx, "Skipping update of archived repository")
		return nil
	}

	meta, _ := m.(*Owner)
	client := meta.v3client

	if err := d.Set("etag", nil); err != nil {
		return diag.FromErr(err)
	}

	repoReq := resourceGithubRepositoryObject(d)

	// An archived repository is read-only, so archiving has to be the last change
	// and unarchiving the first. Both are sent as requests of their own.
	archiveRepo := d.HasChange("archived") && repoReq.GetArchived()
	unarchiveRepo := d.HasChange("archived") && !repoReq.GetArchived()
	repoReq.Archived = nil

	// handle visibility updates separately from other fields
	visibility := repoReq.GetVisibility()
	repoReq.Visibility = nil

	// This change needs to be made with the correct visibility
	allowForking := repoReq.AllowForking
	if d.HasChanges("visibility", "private") {
		repoReq.AllowForking = nil
	}

	if !d.HasChange("security_and_analysis") {
		repoReq.SecurityAndAnalysis = nil
		tflog.Debug(ctx, "No security_and_analysis update required, removing from payload")
	}

	// The documentation for `default_branch` states: "This can only be set
	// after a repository has already been created". However, for backwards
	// compatibility we need to allow terraform configurations that set
	// `default_branch` to "main" when a repository is created.
	if d.HasChange("default_branch") && !d.IsNewResource() {
		repoReq.DefaultBranch = new(d.Get("default_branch").(string))
	}

	repoName := d.Id()
	owner := meta.name

	if unarchiveRepo {
		if _, err := setRepositoryArchived(ctx, client, owner, repoName, false); err != nil {
			return diag.FromErr(err)
		}
	}

	repo, _, err := client.Repositories.Edit(ctx, owner, repoName, repoReq)
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId(repo.GetName()) // It's possible that `repo.GetName()` is different from `repoName` if the repository is renamed
	repoName = repo.GetName()

	if d.HasChange("pages") && !d.IsNewResource() {
		opts := expandPagesUpdate(d.Get("pages").([]any))
		if opts != nil {
			pages, res, err := client.Repositories.GetPagesInfo(ctx, owner, repoName)
			if res.StatusCode != http.StatusNotFound && err != nil {
				return diag.FromErr(err)
			}

			if pages == nil {
				_, _, err = client.Repositories.EnablePages(ctx, owner, repoName, &github.Pages{Source: opts.Source, BuildType: opts.BuildType})
			} else {
				_, err = client.Repositories.UpdatePages(ctx, owner, repoName, opts)
			}
			if err != nil {
				return diag.FromErr(err)
			}
		} else {
			_, err := client.Repositories.DisablePages(ctx, owner, repoName)
			if err != nil {
				return diag.FromErr(err)
			}
		}
	}

	if d.HasChange("topics") {
		// GitHub API docs say that the ReplaceAllTopics endpoint should be used instead of updating the repository with the topics field
		// https://docs.github.com/en/rest/repos/repos?apiVersion=2022-11-28#update-a-repository
		appliedTopics, _, err := client.Repositories.ReplaceAllTopics(ctx, owner, repo.GetName(), repoReq.Topics)
		if err != nil {
			return diag.FromErr(err)
		}
		// The repository returned by Edit still holds the previous topics
		repo.Topics = appliedTopics
	}

	if d.IsNewResource() || d.HasChange("vulnerability_alerts") {
		if v, ok := d.GetOkExists("vulnerability_alerts"); ok { //nolint:staticcheck // SA1019 // We sometimes need to use GetOkExists for booleans
			if val, ok := v.(bool); ok {
				err := updateVulnerabilityAlerts(ctx, client, owner, repoName, val)
				if err != nil {
					return diag.FromErr(err)
				}
			}
		}
	}

	if d.HasChanges("visibility", "private") {
		// GitHub rejects a visibility the repository already has
		if repo.GetVisibility() != visibility {
			repoReq.Visibility = new(visibility)
		}
		repoReq.AllowForking = allowForking

		tflog.Debug(ctx, "Updating repository visibility", map[string]any{"from": repo.GetVisibility(), "to": visibility})
		updatedRepo, err := retryUntilOK(ctx, func() (*github.Repository, bool, error) {
			updated, _, err := client.Repositories.Edit(ctx, owner, repoName, repoReq)
			if err != nil {
				if ghErr, ok := errors.AsType[*github.ErrorResponse](err); ok && ghErr.Response.StatusCode == http.StatusUnprocessableEntity {
					// A template generation or other repository operation may still be running.
					if strings.Contains(ghErr.Error(), "A previous repository operation is still in progress") {
						return nil, false, nil
					}
				}
				return nil, false, err
			}
			return updated, true, nil
		}, nil)
		if err != nil {
			return diag.FromErr(err)
		}
		repo = updatedRepo
	}

	if archiveRepo {
		archivedRepo, err := setRepositoryArchived(ctx, client, owner, repoName, true)
		if err != nil {
			return diag.FromErr(err)
		}
		repo = archivedRepo
	}

	if meta.storeEtag {
		// Edit responses carry the ETag of the pre-update state, so fetch the current one
		latestRepo, resp, err := client.Repositories.Get(ctx, owner, repoName)
		if err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set("etag", resp.Header.Get("ETag")); err != nil {
			return diag.FromErr(err)
		}
		repo = latestRepo
	}

	if diags := setResourceFieldsFromRepo(ctx, d, client, owner, repo); diags.HasError() {
		return diags
	}

	return nil
}

func resourceGithubRepositoryDelete(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, _ := m.(*Owner)
	client := meta.v3client
	repoName := d.Id()
	owner := meta.name

	archiveOnDestroy := d.Get("archive_on_destroy").(bool)
	if archiveOnDestroy {
		if d.Get("archived").(bool) {
			tflog.Debug(ctx, "Repository already archived, nothing to do on delete", map[string]any{"owner": owner, "name": repoName})
			return nil
		} else {
			tflog.Debug(ctx, "Archiving repository on delete", map[string]any{"owner": owner, "name": repoName})
			_, err := setRepositoryArchived(ctx, client, owner, repoName, true)
			return diag.FromErr(err)
		}
	}

	tflog.Debug(ctx, "Deleting repository", map[string]any{"owner": owner, "name": repoName})
	_, err := client.Repositories.Delete(ctx, owner, repoName)
	return diag.FromErr(err)
}

// setRepositoryArchived archives or unarchives the repository with a payload of its own.
// An archived repository rejects any other change, and re-sending other settings can be
// rejected too, for example security_and_analysis when an organization enforces a
// security configuration.
func setRepositoryArchived(ctx context.Context, client *github.Client, owner, repoName string, archived bool) (*github.Repository, error) {
	repo, _, err := client.Repositories.Edit(ctx, owner, repoName, &github.Repository{Archived: new(archived)})
	return repo, err
}

func resourceGithubRepositoryImport(ctx context.Context, d *schema.ResourceData, m any) ([]*schema.ResourceData, error) {
	if err := d.Set("auto_init", false); err != nil {
		return nil, err
	}
	return []*schema.ResourceData{d}, nil
}

// setResourceFieldsFromRepo populates all Computed schema fields
// from a *github.Repository API response.
// For fields requiring separate API calls (pages, vulnerability alerts), targeted calls are made here.
func setResourceFieldsFromRepo(ctx context.Context, d *schema.ResourceData, client *github.Client, owner string, repo *github.Repository) diag.Diagnostics {
	repoName := repo.GetName()

	if err := errors.Join(
		d.Set("name", repoName),
		d.Set("description", repo.GetDescription()),
		d.Set("primary_language", repo.GetLanguage()),
		d.Set("homepage_url", repo.GetHomepage()),
		d.Set("private", repo.GetPrivate()),
		d.Set("visibility", repo.GetVisibility()),
		d.Set("has_issues", repo.GetHasIssues()),
		d.Set("has_discussions", repo.GetHasDiscussions()),
		d.Set("has_projects", repo.GetHasProjects()),
		d.Set("has_wiki", repo.GetHasWiki()),
		d.Set("is_template", repo.GetIsTemplate()),
		d.Set("full_name", repo.GetFullName()),
		d.Set("default_branch", repo.GetDefaultBranch()),
		d.Set("html_url", repo.GetHTMLURL()),
		d.Set("ssh_clone_url", repo.GetSSHURL()),
		d.Set("svn_url", repo.GetSVNURL()),
		d.Set("git_clone_url", repo.GetGitURL()),
		d.Set("http_clone_url", repo.GetCloneURL()),
		d.Set("archived", repo.GetArchived()),
		d.Set("topics", flattenStringList(repo.Topics)),
		d.Set("node_id", repo.GetNodeID()),
		d.Set("repo_id", repo.GetID()),
		d.Set("allow_auto_merge", repo.GetAllowAutoMerge()),
		d.Set("allow_merge_commit", repo.GetAllowMergeCommit()),
		d.Set("allow_rebase_merge", repo.GetAllowRebaseMerge()),
		d.Set("allow_squash_merge", repo.GetAllowSquashMerge()),
		d.Set("allow_update_branch", repo.GetAllowUpdateBranch()),
		d.Set("allow_forking", repo.GetAllowForking()),
		d.Set("delete_branch_on_merge", repo.GetDeleteBranchOnMerge()),
		d.Set("web_commit_signoff_required", repo.GetWebCommitSignoffRequired()),
		d.Set("merge_commit_message", repo.GetMergeCommitMessage()),
		d.Set("merge_commit_title", repo.GetMergeCommitTitle()),
		d.Set("squash_merge_commit_message", repo.GetSquashMergeCommitMessage()),
		d.Set("squash_merge_commit_title", repo.GetSquashMergeCommitTitle()),
	); err != nil {
		return diag.FromErr(err)
	}

	// Fork info
	if repo.GetFork() {
		if err := d.Set("fork", "true"); err != nil {
			return diag.FromErr(err)
		}
		if repo.Parent != nil {
			if err := errors.Join(
				d.Set("source_owner", repo.Parent.GetOwner().GetLogin()),
				d.Set("source_repo", repo.Parent.GetName()),
			); err != nil {
				return diag.FromErr(err)
			}
		}
	} else {
		if err := errors.Join(
			d.Set("fork", "false"),
			d.Set("source_owner", ""),
			d.Set("source_repo", ""),
		); err != nil {
			return diag.FromErr(err)
		}
	}

	// Template info
	if repo.TemplateRepository != nil {
		if err := d.Set("template", []any{
			map[string]any{
				"owner":      repo.TemplateRepository.Owner.Login,
				"repository": repo.TemplateRepository.Name,
			},
		}); err != nil {
			return diag.FromErr(err)
		}
	} else {
		if err := d.Set("template", []any{}); err != nil {
			return diag.FromErr(err)
		}
	}

	_, isPagesConfigured := d.GetOk("pages")
	if repo.GetHasPages() && isPagesConfigured {
		pages, _, err := client.Repositories.GetPagesInfo(ctx, owner, repoName)
		if err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set("pages", flattenPages(pages)); err != nil {
			return diag.FromErr(err)
		}
	}

	if repo.GetSecurityAndAnalysis() != nil {
		vulnerabilityAlerts, _, err := client.Repositories.GetVulnerabilityAlerts(ctx, owner, repoName)
		if err != nil {
			return diag.Errorf("error reading repository vulnerability alerts: %s", err.Error())
		}
		if err := errors.Join(
			d.Set("vulnerability_alerts", vulnerabilityAlerts),
			d.Set("security_and_analysis", flattenSecurityAndAnalysis(repo.SecurityAndAnalysis)),
		); err != nil {
			return diag.FromErr(err)
		}
	}

	return nil
}

func expandPages(input []any) *github.Pages {
	if len(input) == 0 || input[0] == nil {
		return nil
	}
	pages := input[0].(map[string]any)
	source := &github.PagesSource{
		Branch: new("main"),
	}
	if len(pages["source"].([]any)) == 1 {
		if pagesSource, ok := pages["source"].([]any)[0].(map[string]any); ok {
			if v, ok := pagesSource["branch"].(string); ok {
				source.Branch = new(v)
			}
			if v, ok := pagesSource["path"].(string); ok {
				// To set to the root directory "/", leave source.Path unset
				if v != "" && v != "/" {
					source.Path = new(v)
				}
			}
		}
	}

	var buildType *string
	if v, ok := pages["build_type"].(string); ok {
		buildType = new(v)
	}

	return &github.Pages{Source: source, BuildType: buildType}
}

func expandPagesUpdate(input []any) *github.PagesUpdate {
	if len(input) == 0 || input[0] == nil {
		return nil
	}

	pages := input[0].(map[string]any)
	update := &github.PagesUpdate{}

	// Only set the github.PagesUpdate CNAME field if the value is a non-empty string.
	// Leaving the CNAME field unset will remove the custom domain.
	if v, ok := pages["cname"].(string); ok && v != "" {
		update.CNAME = new(v)
	}

	// Only set the github.PagesUpdate BuildType field if the value is a non-empty string.
	if v, ok := pages["build_type"].(string); ok && v != "" {
		update.BuildType = new(v)
	}

	// To update the GitHub Pages source, the github.PagesUpdate Source field
	// must include the branch name and optionally the subdirectory /docs.
	// e.g. "master" or "master /docs"
	// This is only necessary if the BuildType is "legacy".
	if update.BuildType == nil || *update.BuildType == "legacy" {
		pagesSource := pages["source"].([]any)[0].(map[string]any)
		sourceBranch := pagesSource["branch"].(string)
		sourcePath := ""
		if v, ok := pagesSource["path"].(string); ok && v != "" {
			sourcePath = v
		}
		update.Source = &github.PagesSource{Branch: &sourceBranch, Path: &sourcePath}
	}

	return update
}

func flattenPages(pages *github.Pages) []any {
	if pages == nil {
		return []any{}
	}

	pagesMap := make(map[string]any)
	buildType := pages.GetBuildType()
	pagesMap["build_type"] = buildType

	if buildType == "legacy" {
		sourceMap := make(map[string]any)
		sourceMap["branch"] = pages.GetSource().GetBranch()
		sourceMap["path"] = pages.GetSource().GetPath()
		pagesMap["source"] = []any{sourceMap}
	} else {
		pagesMap["source"] = nil
	}

	pagesMap["url"] = pages.GetURL()
	pagesMap["status"] = pages.GetStatus()
	pagesMap["cname"] = pages.GetCNAME()
	pagesMap["custom_404"] = pages.GetCustom404()
	pagesMap["html_url"] = pages.GetHTMLURL()

	return []any{pagesMap}
}

func flattenRepositoryLicense(repositorylicense *github.RepositoryLicense) []any {
	if repositorylicense == nil {
		return []any{}
	}

	licenseMap := make(map[string]any)
	licenseMap["key"] = repositorylicense.GetLicense().GetKey()
	licenseMap["name"] = repositorylicense.GetLicense().GetName()
	licenseMap["url"] = repositorylicense.GetLicense().GetURL()
	licenseMap["spdx_id"] = repositorylicense.GetLicense().GetSPDXID()
	licenseMap["html_url"] = repositorylicense.GetLicense().GetHTMLURL()
	licenseMap["featured"] = repositorylicense.GetLicense().GetFeatured()
	licenseMap["description"] = repositorylicense.GetLicense().GetDescription()
	licenseMap["implementation"] = repositorylicense.GetLicense().GetImplementation()
	licenseMap["permissions"] = repositorylicense.GetLicense().GetPermissions()
	licenseMap["conditions"] = repositorylicense.GetLicense().GetConditions()
	licenseMap["limitations"] = repositorylicense.GetLicense().GetLimitations()
	licenseMap["body"] = repositorylicense.GetLicense().GetBody()

	repositorylicenseMap := make(map[string]any)
	repositorylicenseMap["license"] = []any{licenseMap}
	repositorylicenseMap["name"] = repositorylicense.GetName()
	repositorylicenseMap["path"] = repositorylicense.GetPath()
	repositorylicenseMap["sha"] = repositorylicense.GetSHA()
	repositorylicenseMap["size"] = repositorylicense.GetSize()
	repositorylicenseMap["url"] = repositorylicense.GetURL()
	repositorylicenseMap["html_url"] = repositorylicense.GetHTMLURL()
	repositorylicenseMap["git_url"] = repositorylicense.GetGitURL()
	repositorylicenseMap["download_url"] = repositorylicense.GetDownloadURL()
	repositorylicenseMap["type"] = repositorylicense.GetType()
	repositorylicenseMap["content"] = repositorylicense.GetContent()
	repositorylicenseMap["encoding"] = repositorylicense.GetEncoding()

	return []any{repositorylicenseMap}
}

func flattenSecurityAndAnalysis(securityAndAnalysis *github.SecurityAndAnalysis) []any {
	if securityAndAnalysis == nil {
		return []any{}
	}

	securityAndAnalysisMap := make(map[string]any)

	advancedSecurity := securityAndAnalysis.GetAdvancedSecurity()
	if advancedSecurity != nil {
		securityAndAnalysisMap["advanced_security"] = []any{map[string]any{
			"status": advancedSecurity.GetStatus(),
		}}
	}

	securityAndAnalysisMap["secret_scanning"] = []any{map[string]any{
		"status": securityAndAnalysis.GetSecretScanning().GetStatus(),
	}}

	securityAndAnalysisMap["secret_scanning_push_protection"] = []any{map[string]any{
		"status": securityAndAnalysis.GetSecretScanningPushProtection().GetStatus(),
	}}

	return []any{securityAndAnalysisMap}
}

// In case full_name can be determined from the data, parses it into an org and repo name proper. For example,
// resourceGithubParseFullName will return "myorg", "myrepo", true when full_name is "myorg/myrepo".
func resourceGithubParseFullName(resourceDataLike interface {
	GetOk(string) (any, bool)
},
) (string, string, bool) {
	x, ok := resourceDataLike.GetOk("full_name")
	if !ok {
		return "", "", false
	}
	s, ok := x.(string)
	if !ok || s == "" {
		return "", "", false
	}
	parts := strings.Split(s, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func updateVulnerabilityAlerts(ctx context.Context, client *github.Client, owner, repoName string, state bool) error {
	var err error

	if state {
		_, err = client.Repositories.EnableVulnerabilityAlerts(ctx, owner, repoName)
	} else {
		_, err = client.Repositories.DisableVulnerabilityAlerts(ctx, owner, repoName)
	}
	if err != nil {
		return err
	}

	return nil
}

func editRepositoryWithRetry(ctx context.Context, client *github.Client, owner, repoName string, repoReq *github.Repository) error {
	return retry.RetryContext(ctx, time.Minute, func() *retry.RetryError {
		_, _, err := client.Repositories.Edit(ctx, owner, repoName, repoReq)
		if err != nil {
			if ghErr, ok := errors.AsType[*github.ErrorResponse](err); ok {
				if ghErr.Response.StatusCode == http.StatusUnprocessableEntity && strings.Contains(ghErr.Error(), "A previous repository operation is still in progress") {
					tflog.Debug(ctx, "Repository is still being created, retrying PATCH", map[string]any{"owner": owner, "name": repoName})
					return retry.RetryableError(fmt.Errorf("repository is still being created, retrying PATCH"))
				}
			}
			return retry.NonRetryableError(fmt.Errorf("Error editing repository: %w", err))
		}
		return nil
	})
}
