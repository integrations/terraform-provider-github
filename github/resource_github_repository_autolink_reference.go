package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"

	"github.com/google/go-github/v92/github"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/customdiff"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceGithubRepositoryAutolinkReference() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceGithubRepositoryAutolinkReferenceCreate,
		UpdateContext: resourceGithubRepositoryAutolinkReferenceUpdate,
		ReadContext:   resourceGithubRepositoryAutolinkReferenceRead,
		DeleteContext: resourceGithubRepositoryAutolinkReferenceDelete,

		CustomizeDiff: customdiff.All(
			diffETag,
			diffRepository,
		),

		Importer: &schema.ResourceImporter{
			StateContext: resourceGithubRepositoryAutolinkReferenceImport,
		},

		SchemaVersion: 2,
		StateUpgraders: []schema.StateUpgrader{
			{
				Type:    resourceGithubRepositoryAutolinkReferenceV1().CoreConfigSchema().ImpliedType(),
				Upgrade: resourceGithubRepositoryAutolinkReferenceStateUpgradeV1,
				Version: 1,
			},
		},

		Description: "Creates and manages an autolink reference for a single repository.",
		Schema: map[string]*schema.Schema{
			"repository": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The repository name. If the repository is renamed, the autolink reference will be updated in-place rather than recreated.",
			},
			"repository_id": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "The ID of the GitHub repository.",
			},
			"key_prefix": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "This prefix appended by a number will generate a link any time it is found in an issue, pull request, or commit",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringMatch(
					regexp.MustCompile(`^[a-zA-Z0-9.=+:/#_-]*[a-zA-Z.=+:/#_-]$`),
					"must only contain letters, numbers, or .-_+=:/# and must not end with a number",
				)),
			},
			"target_url_template": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				Description:      "The template of the target URL used for the links; must be a valid URL and contain `<num>` for the reference number",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringMatch(regexp.MustCompile(`^http[s]?:\/\/[a-z0-9-.]*(:[0-9]+)?\/.*?<num>.*?$`), "must be a valid URL and contain <num> token")),
			},
			"is_alphanumeric": {
				Type:        schema.TypeBool,
				Optional:    true,
				ForceNew:    true,
				Default:     true,
				Description: "Whether this autolink reference matches alphanumeric characters. If false, this autolink reference only matches numeric characters.",
			},
			"etag": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "An etag representing the autolink reference.",
			},
		},
	}
}

func resourceGithubRepositoryAutolinkReferenceCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, _ := m.(*Owner)
	client := meta.v3client
	owner := meta.name

	repoName := d.Get("repository").(string)
	keyPrefix := d.Get("key_prefix").(string)
	targetURLTemplate := d.Get("target_url_template").(string)
	isAlphanumeric := d.Get("is_alphanumeric").(bool)

	opts := github.CreateAutolinkRequest{
		KeyPrefix:      keyPrefix,
		URLTemplate:    targetURLTemplate,
		IsAlphanumeric: &isAlphanumeric,
	}

	autolinkRef, resp, err := client.Repositories.CreateAutolink(ctx, owner, repoName, opts)
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId(strconv.FormatInt(autolinkRef.GetID(), 10))

	repo, _, err := client.Repositories.Get(ctx, owner, repoName)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("repository_id", int(repo.GetID())); err != nil {
		return diag.FromErr(err)
	}

	if meta.storeEtag {
		if err := d.Set("etag", resp.Header.Get("ETag")); err != nil {
			return diag.FromErr(err)
		}
	}

	return nil
}

func resourceGithubRepositoryAutolinkReferenceRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, _ := m.(*Owner)
	client := meta.v3client
	owner := meta.name

	repoName := d.Get("repository").(string)
	autolinkRefID, diags := idStringToInt64(d.Id())
	if diags.HasError() {
		return diags
	}

	autolinkRef, resp, err := client.Repositories.GetAutolink(ctx, owner, repoName, autolinkRefID)
	if err != nil {
		if ghErr, ok := errors.AsType[*github.ErrorResponse](err); ok && ghErr.Response.StatusCode == http.StatusNotFound {
			tflog.Info(ctx, "Autolink reference not found, removing from state.", map[string]any{"owner": owner, "repository": repoName})
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}

	d.SetId(strconv.FormatInt(autolinkRef.GetID(), 10))
	if err := d.Set("repository", repoName); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("key_prefix", autolinkRef.GetKeyPrefix()); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("target_url_template", autolinkRef.GetURLTemplate()); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("is_alphanumeric", autolinkRef.GetIsAlphanumeric()); err != nil {
		return diag.FromErr(err)
	}
	if meta.storeEtag {
		if err := d.Set("etag", resp.Header.Get("ETag")); err != nil {
			return diag.FromErr(err)
		}
	}

	return nil
}

func resourceGithubRepositoryAutolinkReferenceUpdate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Warn(ctx, "Update function of autolink reference. This should not be called. But it's necessary when 'repository' doesn't have `ForceNew`", map[string]any{"repository": d.Get("repository"), "repository_id": d.Get("repository_id"), "id": d.Id()})
	return nil
}

func resourceGithubRepositoryAutolinkReferenceDelete(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, _ := m.(*Owner)
	client := meta.v3client
	owner := meta.name

	repoName := d.Get("repository").(string)
	autolinkRefID, diags := idStringToInt64(d.Id())
	if diags.HasError() {
		return diags
	}

	_, err := client.Repositories.DeleteAutolink(ctx, owner, repoName, autolinkRefID)
	if err != nil {
		if ghErr, ok := errors.AsType[*github.ErrorResponse](err); ok && ghErr.Response.StatusCode == http.StatusNotFound {
			tflog.Info(ctx, "Autolink reference not found, removing from state.", map[string]any{"owner": owner, "repository": repoName})
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}

	return nil
}

func resourceGithubRepositoryAutolinkReferenceImport(ctx context.Context, d *schema.ResourceData, m any) ([]*schema.ResourceData, error) {
	importID := d.Id()
	repository, autolinkRefIDString, err := parseID2(importID)
	if err != nil {
		return nil, fmt.Errorf("invalid ID specified: supplied ID must be written as <repository>:<autolink_reference_id>")
	}

	meta, _ := m.(*Owner)
	client := meta.v3client
	owner := meta.name

	// If the second part of the provided ID isn't an integer, assume that the
	// caller provided the key prefix for the autolink reference, and look up
	// the autolink by the key prefix.

	autolinkRefID, diags := idStringToInt64(autolinkRefIDString)
	var autolink *github.Autolink
	if diags.HasError() {
		var err error
		autolink, err = getAutolinkByKeyPrefix(ctx, client, owner, repository, autolinkRefIDString)
		if err != nil {
			return nil, err
		}

		autolinkRefIDString = strconv.FormatInt(autolink.GetID(), 10)
	} else {
		var err error
		autolink, _, err = client.Repositories.GetAutolink(ctx, owner, repository, autolinkRefID)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch autolink with ID: %d for repository %s/%s. Error: %w", autolinkRefID, owner, repository, err)
		}
	}

	d.SetId(autolinkRefIDString)

	repo, _, err := client.Repositories.Get(ctx, owner, repository)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve repository %s: %w", repository, err)
	}

	err = errors.Join(
		d.Set("key_prefix", autolink.GetKeyPrefix()),
		d.Set("target_url_template", autolink.GetURLTemplate()),
		d.Set("is_alphanumeric", autolink.GetIsAlphanumeric()),
		d.Set("repository", repository),
		d.Set("repository_id", int(repo.GetID())),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to set state values in import of ID: %s. Error: %w", importID, err)
	}

	return []*schema.ResourceData{d}, nil
}
