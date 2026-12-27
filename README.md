# Terraform Provider GitHub

<!-- markdownlint-disable MD033 -->

<a href="https://github.com" aria-label="GitHub">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/readme-assets/github-octocat-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset=".github/readme-assets/github-octocat-light.svg">
    <img alt="GitHub logo" src=".github/readme-assets/github-octocat-light.svg" width="72">
  </picture>
</a>

<a href="https://terraform.io" aria-label="Terraform">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/readme-assets/hashicorp-terraform-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset=".github/readme-assets/hashicorp-terraform-light.svg">
    <img alt="Terraform logo" src=".github/readme-assets/hashicorp-terraform-light.svg" width="300px">
  </picture>
</a>

<!-- markdownlint-enable MD033 -->

> [!NOTE]
> **Temporary contribution model:** To keep maintenance sustainable, this repository is currently using an **issue-first model** and only accepting pull requests from collaborators with write access. Please [open an issue](https://github.com/integrations/terraform-provider-github/issues/new/choose) for bug reports or feature requests, and add 👍 reactions or details to existing issues to help us prioritize. See [CONTRIBUTING.md](CONTRIBUTING.md) for details.

This provider manages GitHub resources — repositories, teams, branch protections, actions secrets/variables, organization settings, rulesets, deploy keys, webhooks, and more — using Terraform. It supports both GitHub.com and GitHub Enterprise Server via the REST and GraphQL APIs.

See the [GitHub Provider page on the Terraform Registry](https://registry.terraform.io/providers/integrations/github/) for installation and documentation.

## Quick Start

```hcl
provider "github" {
  owner = "my-org"
}

resource "github_repository" "example" {
  name        = "example-repo"
  description = "Managed by Terraform"
  visibility  = "private"
}
```

## Requirements

- [Terraform](https://www.terraform.io/downloads.html) 1.x
- [Go](https://golang.org/doc/install) 1.26.x (to build the provider plugin)

## Usage

Detailed documentation for the GitHub provider can be found in the [Terraform Registry](https://registry.terraform.io/providers/integrations/github).

## Contributing

For instructions on how to contribute to the GitHub Terraform provider, see the [Contributing Guide](CONTRIBUTING.md).

## Roadmap

This project uses [Milestones](https://github.com/integrations/terraform-provider-github/milestones) to scope upcoming features and bug fixes. Issues that receive the most recent discussion or the most reactions will be more likely to be included in an upcoming release.

## Support

GitHub Support does not provide support for this integration. This is a community-supported project. GitHub's SDK team triages issues and PRs periodically.
