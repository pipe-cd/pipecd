---
title: "Installing on Cloud Run"
linkTitle: "Installing on Cloud Run"
weight: 3
description: >
  This page describes how to install `piped` on Cloud Run.
---

## Prerequisites

### A registered `piped`

- Make sure your `piped` is registered in the Control Plane and that you have its **PIPED_ID** and **PIPED_KEY**.  
- If not, follow the guide to [register a new `piped`](../../../user-guide/managing-controlplane/registering-a-piped/).

### SSH key for Git repositories

- If your Git repositories are private, `piped` requires a private SSH key to access those repositories.
- Check out [this documentation](https://docs.github.com/en/authentication/connecting-to-github-with-ssh/generating-a-new-ssh-key-and-adding-it-to-the-ssh-agent) for how to generate a new SSH key pair. Then add the public key to your repositories. (If you are using GitHub, you can add it to Deploy Keys at the repository's **Settings** page.)

## Installation

### Preparing the `piped` configuration file

Plugins are external binaries that have to be referenced in the `piped` configuration file. There are no plugins set by default. In PipeCD v1, deployment targets are configured under `plugins`, not legacy `platformProviders`. See [Configuring a plugin](../../../user-guide/managing-piped/configuring-a-plugin/) for how to add Kubernetes, Terraform, or other plugins.

An example of a minimal `piped` v1 configuration file:

```yaml
apiVersion: pipecd.dev/v1beta1
kind: Piped
spec:
  projectID: {PROJECT_ID}
  pipedID: {PIPED_ID}
  pipedKeyData: {BASE64_ENCODED_PIPED_KEY}
  # Write in a format like "host:443" because the communication is done via gRPC.
  apiAddress: {CONTROL_PLANE_API_ADDRESS}

  git:
    sshKeyData: {BASE64_ENCODED_PRIVATE_SSH_KEY}

  repositories:
    - repoId: {REPO_ID_OR_NAME}
      remote: git@github.com:{GIT_ORG}/{GIT_REPO}.git
      branch: {GIT_BRANCH}
  syncInterval: 1m
  plugins: []
  # To add a plugin, replace the above with entries, for example:
  # (plugin releases are tagged like pkg/app/pipedv1/plugin/terraform/v0.2.1,
  # pick the version and platform you need from the releases page)
  # plugins:
  #   - name: terraform
  #     port: 7002
  #     url: https://github.com/pipe-cd/pipecd/releases/download/pkg/app/pipedv1/plugin/terraform/v0.2.1/terraform_v0.2.1_linux_amd64
  #     deployTargets:
  #       - name: dev
  #         config: {}

  # Optional
  # Uncomment this if you want to enable Secret Management.
  # See: https://pipecd.dev/docs-v1.0.x/user-guide/managing-application/secret-management/
  # secretManagement:
  #   type: KEY_PAIR
  #   config:
  #     privateKeyData: {BASE64_ENCODED_PRIVATE_KEY}
  #     publicKeyData: {BASE64_ENCODED_PUBLIC_KEY}
```

>**Note:**
> `piped`'s plugins are versioned independently from PipeCD. See the [latest releases](https://github.com/pipe-cd/pipecd/releases) for more information.
>
> There is also a [Community plugins repository on GitHub](https://github.com/pipe-cd/community-plugins) for plugins built by the community.

See the [configuration reference](../../../user-guide/managing-piped/configuration-reference/) for the full configuration.

### Storing the configuration in Secret Manager

Create a new secret in [Secret Manager](https://cloud.google.com/secret-manager/docs/creating-and-accessing-secrets) to store the configuration securely:

```console
gcloud secrets create cloudrun-piped-config --data-file={PATH_TO_CONFIG_FILE}
```

`piped` reads the configuration from Secret Manager itself, so the service account that the Cloud Run service runs as needs the Secret Manager Secret Accessor role on that secret:

```console
gcloud secrets add-iam-policy-binding cloudrun-piped-config \
  --member="serviceAccount:{SERVICE_ACCOUNT_EMAIL}" \
  --role="roles/secretmanager.secretAccessor"
```

Replace `{SERVICE_ACCOUNT_EMAIL}` with the email of that service account. If you don't set one, Cloud Run uses the Compute Engine default service account. See [Cloud Run service identity](https://cloud.google.com/run/docs/securing/service-identity).

### Running `piped` on Cloud Run

Prepare a Cloud Run service manifest as below.

```yaml
apiVersion: serving.knative.dev/v1
kind: Service
metadata:
  name: piped
  annotations:
    run.googleapis.com/ingress: internal
spec:
  template:
    metadata:
      annotations:
        autoscaling.knative.dev/maxScale: "1"          # This must be 1.
        autoscaling.knative.dev/minScale: "1"          # This must be 1.
        run.googleapis.com/cpu-throttling: "false"     # This is required.
    spec:
      containerConcurrency: 1                          # This must be 1 to ensure piped works correctly.
      containers:
        - image: ghcr.io/pipe-cd/pipedv1-exp:<version>
          args:
            - run
            - --config-gcp-secret=projects/{GCP_PROJECT_ID}/secrets/cloudrun-piped-config/versions/latest
          ports:
            - containerPort: 9085
          resources:
            limits:
              cpu: 1000m
              memory: 2Gi
```

>**Note:**
> Replace `<version>` with the `piped` version you want to use. You can find the list of published versions here:
> [ghcr.io/pipe-cd/pipedv1-exp](https://github.com/pipe-cd/pipecd/pkgs/container/pipedv1-exp)

Note: Be sure to add `- --insecure=true` to the args if your Control Plane does not have TLS enabled yet.

>**Note:**
> Cloud Run keeps the container's file system in memory, so everything `piped` writes to disk counts against the `memory` limit above. That includes plugin binaries in `~/.piped/plugins`, tools in `~/.piped/tools`, and Git clones. If you add several plugins or deploy from large repositories, raise the limit. See the [Cloud Run container runtime contract](https://cloud.google.com/run/docs/container-contract#filesystem).

>**Note:**
> `piped` reads the configuration from Secret Manager only once, when it starts. Adding a new secret version does not change a running `piped`. To apply a configuration change, add the new version, then restart `piped` by deploying a new revision of the Cloud Run service: change any value under `spec.template` in the manifest and run `gcloud run services replace` again. See [Deploy a new revision of an existing service](https://cloud.google.com/run/docs/deploying#revision).

Apply the Cloud Run service:

```console
gcloud run services replace {PATH_TO_CLOUD_RUN_SERVICE_MANIFEST}
```

Once the service is created, Cloud Run runs the `piped` agent as a stateless service that connects to your PipeCD Control Plane and deploys applications according to your configuration.
