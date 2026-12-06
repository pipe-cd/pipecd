# AWS Lambda plugin

## Overview

The AWS Lambda plugin provides `deployment`, `livestate`, and `planpreview` support for AWS Lambda applications in `pipedv1`, preserving compatibility with the existing `pipecd.dev/v1beta1` `LambdaFunction` manifest format.

### Supported Stages

- `LAMBDA_SYNC`: Updates or creates the function (container image, S3 zip, or Git repository source zip), publishes a new numbered version, and routes 100% of `Service` alias traffic to it.
- `LAMBDA_CANARY_ROLLOUT`: Updates or creates the function and publishes a new numbered version without shifting `Service` alias traffic.
- `LAMBDA_PROMOTE`: Updates `Service` alias traffic weights (`percent`) between the rolled-out version and the previous version.
- `LAMBDA_ROLLBACK`: Restores the previous function configuration/code and resets `Service` alias traffic weights.

### Piped Configuration

```yaml
apiVersion: pipecd.dev/v1beta1
kind: Piped
spec:
  plugins:
    - name: lambda
      port: 7004
      url: file:///home/<user>/.piped/plugins/lambda
      deployTargets:
        - name: aws-lambda-prod
          config:
            region: us-east-1
```

### Application Configuration (`app.pipecd.yaml`)

```yaml
apiVersion: pipecd.dev/v1beta1
kind: Application
spec:
  name: my-lambda-app
  plugins:
    lambda:
      input:
        functionManifestFile: function.yaml
  pipeline:
    stages:
      - name: LAMBDA_CANARY_ROLLOUT
      - name: LAMBDA_PROMOTE
        with:
          percent: 50
      - name: LAMBDA_PROMOTE
        with:
          percent: 100
```

## Build

```bash
make build/plugin PLUGINS=lambda
```
