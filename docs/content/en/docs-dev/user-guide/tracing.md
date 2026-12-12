---
title: "Tracing deployments with OpenTelemetry"
linkTitle: "Tracing"
weight: 994
description: >
  This page describes how to view OpenTelemetry traces of your deployments.
---

Every piped agent records an [OpenTelemetry](https://opentelemetry.io/) trace for each deployment it runs.
A trace shows how long the planning step and each stage of the deployment took, and whether they succeeded.
This page walks you through how to store these traces and how to read them.

> Note: This feature is different from [Deployment Trace](../deployment-trace/), which links a commit of your application code to the deployments it triggered.

## Tracing overview

The piped agent sends its traces to the Control Plane over OTLP/gRPC.
It uses the same address as it uses for all other requests to the Control Plane, so you do not need to change the piped configuration.

When the PipeCD monitoring feature is turned on, the following components are deployed with the Control Plane:

- OpenTelemetry Collector - receives the traces from the piped agents.
- Grafana Tempo - stores the traces.
- Grafana - comes with a `Tempo` data source so that you can search and view the traces.

The Control Plane gateway only accepts traces from registered piped agents.
The piped agent authenticates with its piped key, in the same way as for its other requests.

## Enable tracing

Tracing uses the monitoring system of the Control Plane.
To turn it on, set the following value to `helm install` when [installing](../../installation/install-control-plane/installing-controlplane-on-k8s/#2-preparing-control-plane-configuration-file-and-installing) the Control Plane.

```console
--set monitoring.enabled=true
```

This is the same value as described in [Metrics](../metrics/#enable-monitoring-system).
If you have already enabled the monitoring system, tracing is already working.

If the monitoring system is not enabled, the Control Plane does not accept traces and they are not stored anywhere.
Your deployments are not affected.

## View the traces

You can access Grafana using port forwarding:

```console
kubectl port-forward -n {NAMESPACE} svc/{PIPECD_RELEASE_NAME}-grafana 3000:80
```

Then open the `Explore` page, select the `Tempo` data source, and search for traces whose service name is `piped`.

You can also search with [TraceQL](https://grafana.com/docs/tempo/latest/traceql/).
For example, the following query finds the trace of one deployment:

```text
{resource.service.name="piped" && span.deployment-id="{DEPLOYMENT_ID}"}
```

You can copy the deployment ID from the `Deployment ID` row on the deployment details page of the web UI.

The piped agent builds the trace ID from the deployment ID, so one deployment always has exactly one trace.

## What a trace contains

A trace of a deployment has the following spans:

| Span | Description |
|-|-|
| `Plan` | The planning of the deployment, where the piped agent decides which stages to run. |
| `Deploy` | The whole run of the deployment. |
| Stage name, for example `K8S_CANARY_ROLLOUT` | One span for each stage of the deployment. These spans are children of the `Deploy` span. |

For example, a deployment of a Kubernetes application with a canary pipeline gives a trace like this:

```text
Plan
Deploy
├── K8S_CANARY_ROLLOUT
├── WAIT
├── K8S_PRIMARY_ROLLOUT
└── K8S_CANARY_CLEAN
```

The status of the `Deploy` span is `Ok` when the deployment succeeded, and `Error` when it failed or was cancelled.

Each span has the following attributes:

| Attribute | Description |
|-|-|
| `application-id` | The ID of the application. |
| `deployment-id` | The ID of the deployment. |
| `stage-id` | The ID of the stage. Only on the spans of stages. |
| `kind` | The kind of the application, for example `KUBERNETES`. Only with piped v0. |
| `labels` | The labels of the deployment. Only with pipedv1. |

All spans also have the following resource attributes:

| Resource attribute | Description |
|-|-|
| `service.name` | Always `piped`. |
| `service.version` | The version of the piped agent. |
| `service.namespace` and `project-id` | The ID of the project. |
| `service.instance.id` and `piped-id` | The ID of the piped agent. |

## Limitations

- By default, Grafana Tempo keeps the traces for 24 hours and stores them without a persistent volume, so the traces are lost when the Tempo pod restarts. You can change this with the `tempo` values of the Helm chart. See the [Tempo chart](https://github.com/grafana/helm-charts/tree/main/charts/tempo) for all available values.
- The traces show the timing of the plan and of each stage. They do not show the steps inside a stage.
- The piped agent can only send traces to the Control Plane. Sending them directly to another OTLP endpoint is not supported.
