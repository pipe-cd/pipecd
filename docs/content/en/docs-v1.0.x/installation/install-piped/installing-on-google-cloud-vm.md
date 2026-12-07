---
title: "Installing on Google Cloud VM"
linkTitle: "Installing on Google Cloud VM"
weight: 2
description: >
  This page describes how to install `piped` on a Google Cloud VM.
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

### Creating a Secret Manager secret

Create a new secret in [Secret Manager](https://cloud.google.com/secret-manager/docs/creating-and-accessing-secrets) to store the configuration securely:

```shell
gcloud secrets create vm-piped-config --data-file={PATH_TO_CONFIG_FILE}
```

### Creating a service account and granting roles

Create a service account for `piped` and grant it the required roles:

```shell
gcloud iam service-accounts create vm-piped \
  --description="Used by piped running on Google Cloud VM" \
  --display-name="vm-piped"

# Allow piped to access the created secret.
gcloud secrets add-iam-policy-binding vm-piped-config \
  --member="serviceAccount:vm-piped@{GCP_PROJECT_ID}.iam.gserviceaccount.com" \
  --role="roles/secretmanager.secretAccessor"

# Allow piped to write its log messages to Google Cloud Logging.
gcloud projects add-iam-policy-binding {GCP_PROJECT_ID} \
  --member="serviceAccount:vm-piped@{GCP_PROJECT_ID}.iam.gserviceaccount.com" \
  --role="roles/logging.logWriter"

# Optional
# If you want to use this piped to handle Cloud Run applications,
# grant additional roles as described in the Cloud Run IAM documentation:
# https://cloud.google.com/run/docs/reference/iam/roles#additional-configuration
#
# gcloud projects add-iam-policy-binding {GCP_PROJECT_ID} \
#   --member="serviceAccount:vm-piped@{GCP_PROJECT_ID}.iam.gserviceaccount.com" \
#   --role="roles/run.developer"
#
# gcloud iam service-accounts add-iam-policy-binding {GCP_PROJECT_NUMBER}-compute@developer.gserviceaccount.com \
#   --member="serviceAccount:vm-piped@{GCP_PROJECT_ID}.iam.gserviceaccount.com" \
#   --role="roles/iam.serviceAccountUser"
```

### Running `piped` on a Google Cloud VM

Run `piped` as a Docker container on a VM that uses [Container-Optimized OS](https://cloud.google.com/container-optimized-os/docs). A startup script on the VM pulls the image and starts `piped`, which reads its configuration from Secret Manager.

>**Note:**
> Don't use `gcloud compute instances create-with-container`. That command relies on the container startup agent, which is deprecated, and workflows that use it stopped working on July 31, 2026. See [Prepare for the container startup agent shutdown](https://cloud.google.com/compute/docs/containers/prepare-for-container-agent-shutdown).

Create a startup script named `piped-startup.sh`:

```bash
#!/bin/bash

# Stop and remove the piped container if it already exists.
docker stop piped || true
docker rm piped || true

docker run \
  --name=piped \
  --restart=always \
  --detach \
  ghcr.io/pipe-cd/pipedv1-exp:<version> \
  run \
  --config-gcp-secret=projects/{GCP_PROJECT_ID}/secrets/vm-piped-config/versions/latest
```

Create the VM with that startup script:

```console
gcloud compute instances create vm-piped \
  --image-family=cos-stable \
  --image-project=cos-cloud \
  --network="{VPC_NETWORK}" \
  --subnet="{VPC_SUBNET}" \
  --scopes="cloud-platform" \
  --service-account="vm-piped@{GCP_PROJECT_ID}.iam.gserviceaccount.com" \
  --metadata=google-logging-enabled=true \
  --metadata-from-file=startup-script=piped-startup.sh
```

>**Note:**
> Replace `<version>` with the `piped` version you want to use. You can find the list of published versions here:
> [ghcr.io/pipe-cd/pipedv1-exp](https://github.com/pipe-cd/pipecd/pkgs/container/pipedv1-exp)

Note: Be sure to add `--insecure=true` after `run` in the startup script if your Control Plane does not have TLS enabled yet.

After that, you should see on the PipeCD web **Settings** page that `piped` is connected to the Control Plane. `google-logging-enabled=true` turns on the Container-Optimized OS logging agent, which sends `piped` logs to Cloud Logging under the `cos_containers` log name. See [Using Cloud Logging with Container-Optimized OS](https://cloud.google.com/container-optimized-os/docs/how-to/logging).
