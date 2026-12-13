---
title: "Plugin development resources"
linkTitle: "Plugin development resources"
weight: 5
description: >
  Links and short notes for developing PipeCD plugins.
---

> **Note:**
> For a hands-on walkthrough, follow the [**Creating a Plugin**](/docs-v1.0.x/plugins/creating-a-plugin/) tutorial. It is the English adaptation of warashi's Zenn book [*作って学ぶ PipeCD プラグイン*](https://zenn.dev/warashi/books/try-and-learn-pipecd-plugin) (in Japanese), with code updated for the current plugin SDK. It is the most complete guide to writing a plugin.

Use this page together with [Contribute to PipeCD plugins](../), which covers layout, `make` targets, and how to open a pull request.

## Creating a Plugin tutorial

The tutorial builds a working plugin from an empty directory, one chapter at a time:

1. [Introduction](/docs-v1.0.x/plugins/creating-a-plugin/chapter-01-introduction/)
2. [Setup, plugin types, and project scaffold](/docs-v1.0.x/plugins/creating-a-plugin/chapter-02-setup-plugin-types-and-project-scaffold/)
3. [Config types and an empty implementation](/docs-v1.0.x/plugins/creating-a-plugin/chapter-03-config-types-and-empty-implementation/)
4. [Lifecycle methods: stages, versions, and strategy](/docs-v1.0.x/plugins/creating-a-plugin/chapter-04-lifecycle-methods/)
5. [Building sync stages: pipeline sync and quick sync](/docs-v1.0.x/plugins/creating-a-plugin/chapter-05-building-sync-stages/)
6. [Running stages: ExecuteStage and the DIFF stage](/docs-v1.0.x/plugins/creating-a-plugin/chapter-06-executestage-diff/)
7. [Running stages: the SYNC and ROLLBACK stages](/docs-v1.0.x/plugins/creating-a-plugin/chapter-07-executestage-sync-rollback/)
8. [Wiring main.go and running with Piped](/docs-v1.0.x/plugins/creating-a-plugin/chapter-08-wiring-main-and-running-with-piped/)
9. [Next steps: testing and publishing](/docs-v1.0.x/plugins/creating-a-plugin/chapter-09-next-steps/)

## How the pieces fit together

- **Control plane**: registers projects and `piped` agents; the web UI shows deployment status.
- **`piped`**: runs your plugins as separate binaries and talks to them over gRPC.
- **Plugins**: carry out deployments (and optionally live state and drift) for a platform or tool.

If you are new to PipeCD v1, read [Plugins](/docs-v1.0.x/concepts/#plugins) and [Migrating from v0 to v1](/docs-v1.0.x/migrating-from-v0-to-v1/).

### Terms

| Term | Meaning |
|------|---------|
| **Application** | Git content for one deployable unit: manifests plus a `*.pipecd.yaml` file. |
| **Deployment** | One run of the deployment pipeline for an app (from Git, a trigger, or the UI). |
| **Deploy target** | Where the plugin deploys, set under `spec.plugins` in the `piped` config. |
| **Pipeline** | Ordered **stages** (for example sync, canary, wait) from the application config. |
| **Stage** | One step in the pipeline; your plugin implements the stages it supports. |

For plugin interfaces (**Deployment**, **LiveState**, **Drift**), see [Plugin types](../#plugin-types). A first plugin usually implements **Deployment** only.

## Local development

Use a `piped` v1 build that matches your work. From the repo you can run `make run/piped` as in the [contributing guide](../#build-and-test). To install a release binary, see [Installing on a single machine](/docs-v1.0.x/installation/install-piped/installing-on-single-machine/).

Example when running the v1 `piped` CLI:

```console
./piped run --config-file=PATH_TO_PIPED_CONFIG --insecure=true
```

Use `--insecure=true` only when it matches your control plane (for example plain HTTP or your dev TLS settings).

The install guide linked above uses the same `run` subcommand. If another page or tutorial shows different syntax, run `./piped --help` on your binary to match your build.

Older blog posts or the original Zenn book may target an older `piped`. Prefer this documentation and the default branch of [`pipecd`](https://github.com/pipe-cd/pipecd).

## `piped` config and application config

You need both:

1. **`piped` configuration**: control plane address, Git `repositories`, and `spec.plugins` (URL, port, `deployTargets`, plugin-specific fields). See [Configuring a Plugin](/docs-v1.0.x/user-guide/managing-piped/configuring-a-plugin/) and [Piped configuration reference](/docs-v1.0.x/user-guide/managing-piped/configuration-reference/).
2. **Application configuration**: the `*.pipecd.yaml` in Git (plugin, pipeline, deploy options). See [Adding an application](/docs-v1.0.x/user-guide/managing-application/adding-an-application/) and [Application configuration reference](/docs-v1.0.x/user-guide/managing-application/configuration-reference/).

Code in your plugin reads the application config via its own types (often under `config/`). `deployTargets` come from the `piped` config.

## Example plugins

| Plugin | Notes |
|--------|-------|
| [kubernetes](https://github.com/pipe-cd/pipecd/tree/master/pkg/app/pipedv1/plugin/kubernetes) | Full official plugin |
| [wait](https://github.com/pipe-cd/pipecd/tree/master/pkg/app/pipedv1/plugin/wait) | Small official example |
| [example-stage](https://github.com/pipe-cd/community-plugins/tree/main/plugins/example-stage) | Community sample (see [Installing on a single machine](/docs-v1.0.x/installation/install-piped/installing-on-single-machine/)) |

## Cache under ~/.piped

After rebuilding a plugin, `piped` may still use files under **`~/.piped`** (including **`~/.piped/plugins`**). If your changes do not show up, remove those directories or clear the cache your team uses, then restart `piped`.

## Debugging

- **Web UI**: deployment and stage status.
- **Stdout**: logs from `piped` and the plugin (verbose but quick for local work).
- **Stage logs**: through the SDK; see [`StageLogPersister`](https://github.com/pipe-cd/pipecd/blob/master/pkg/plugin/sdk/logpersister/persister.go) in the repo.

## Links

| Resource | Notes |
|----------|-------|
| [**Creating a Plugin**](/docs-v1.0.x/plugins/creating-a-plugin/) | Step-by-step tutorial in these docs (start here) |
| [*作って学ぶ PipeCD プラグイン* (Zenn)](https://zenn.dev/warashi/books/try-and-learn-pipecd-plugin) | Original Japanese book the tutorial is adapted from |
| [DeepWiki (pipecd)](https://deepwiki.com/pipe-cd/pipecd) | Unofficial wiki-style overview of the repository. |
| [Plugin Architecture RFC](https://github.com/pipe-cd/pipecd/blob/master/docs/rfcs/0015-pipecd-plugin-arch-meta.md) | Design (RFC) |
| [Plugin Architecture overview (blog)](https://pipecd.dev/blog/2024/11/28/overview-of-the-plan-for-pluginnable-pipecd/) | Architecture overview |
| [Plugin alpha release (blog)](https://pipecd.dev/blog/2025/06/16/plugin-architecture-piped-alpha-version-has-been-released/) | Piped plugin alpha |
| [#pipecd (CNCF Slack)](https://cloud-native.slack.com/) | Community chat |

See also [Contributing to PipeCD](/docs-v1.0.x/contribution-guidelines/contributing-to-pipecd/) for local control plane setup and pull requests.
