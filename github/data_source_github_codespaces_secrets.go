package github

import (
	"context"

	"github.com/google/go-github/v92/github"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceGithubCodespacesSecrets() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataSourceGithubCodespacesSecretsRead,

		Schema: map[string]*schema.Schema{
			"full_name": {
				Type:          schema.TypeString,
				Optional:      true,
				Computed:      true,
				Description:   "Full name of the repository (in `org/name` format).",
				ConflictsWith: []string{"name"},
			},
			"name": {
				Type:          schema.TypeString,
				Optional:      true,
				Computed:      true,
				ConflictsWith: []string{"full_name"},
				Description:   "The name of the repository.",
			},
			"secrets": {
				Type:     schema.TypeList,
				Computed: true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"name": {
							Type:     schema.TypeString,
							Computed: true,
						},
						"created_at": {
							Type:     schema.TypeString,
							Computed: true,
						},
						"updated_at": {
							Type:     schema.TypeString,
							Computed: true,
						},
					},
				},
			},
		},
	}
}

func dataSourceGithubCodespacesSecretsRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, _ := m.(*Owner)
	client := meta.v3client
	owner := meta.name

	var repoName string

	if fullName, ok := d.GetOk("full_name"); ok {
		fullNameStr, _ := fullName.(string)
		o, r, err := splitRepoFullName(fullNameStr)
		if err != nil {
			return diag.FromErr(err)
		}
		owner = o
		repoName = r
	}

	if name, ok := d.GetOk("name"); ok {
		repoName, _ = name.(string)
	}

	if repoName == "" {
		return diag.Errorf("one of %q or %q has to be provided", "full_name", "name")
	}

	options := github.ListOptions{
		PerPage: meta.maxPerPage,
	}

	var all_secrets []map[string]string
	for {
		secrets, resp, err := client.Codespaces.ListRepoSecrets(ctx, owner, repoName, &options)
		if err != nil {
			return diag.FromErr(err)
		}
		for _, secret := range secrets.Secrets {
			new_secret := map[string]string{
				"name":       secret.Name,
				"created_at": secret.CreatedAt.String(),
				"updated_at": secret.UpdatedAt.String(),
			}
			all_secrets = append(all_secrets, new_secret)
		}
		if resp.NextPage == 0 {
			break
		}
		options.Page = resp.NextPage
	}

	d.SetId(repoName)
	err := d.Set("secrets", all_secrets)
	if err != nil {
		return diag.FromErr(err)
	}

	return nil
}
