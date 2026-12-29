#!/usr/bin/env bash

# Copyright 2026 The PipeCD Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Load or push a locally built container image into the active Kubernetes cluster.
#
# Usage:
#   hack/load-local-image.sh <image:tag>
#
# Environment:
#   CLUSTER_TYPE    Cluster runtime override: auto (default), kind, k3d, k3s,
#                   minikube, microk8s, local, or registry.

set -euo pipefail

if [[ $# -ne 1 || -z "$1" ]]; then
  echo "Usage: $0 <image:tag>" >&2
  exit 1
fi

IMAGE="$1"
CLUSTER_TYPE="$(printf '%s' "${CLUSTER_TYPE:-auto}" | tr '[:upper:]' '[:lower:]')"

ctx="$(kubectl config current-context 2>/dev/null || true)"
providers=""
versions=""
minikube_profile=""

if [[ "$CLUSTER_TYPE" == "auto" ]]; then
  providers="$(kubectl get nodes --request-timeout=5s -o jsonpath='{.items[*].spec.providerID}' 2>/dev/null || true)"
  versions="$(kubectl get nodes --request-timeout=5s -o jsonpath='{.items[*].status.nodeInfo.kubeletVersion}' 2>/dev/null || true)"
  minikube_profile="$(kubectl get nodes --request-timeout=5s -o jsonpath='{.items[0].metadata.labels.minikube\.sigs\.k8s\.io/name}' 2>/dev/null || true)"

  if [[ -z "$ctx" && -z "$providers" && -z "$versions" ]]; then
    echo "No active Kubernetes cluster context found. Configure kubectl or set CLUSTER_TYPE explicitly." >&2
    exit 1
  fi

  # Check K3d before K3s because K3d nodes also include "+k3s" in kubeletVersion.
  # Check local Docker runtimes (e.g. Rancher Desktop) before K3s for the same reason.
  if [[ "$ctx" == kind-* || "$providers" == *kind://* ]]; then
    CLUSTER_TYPE="kind"
  elif [[ "$ctx" == k3d-* || "$providers" == *k3d://* ]]; then
    CLUSTER_TYPE="k3d"
  elif [[ -n "$minikube_profile" || "$ctx" == minikube* || "$providers" == *minikube* || "$versions" == *minikube* ]]; then
    CLUSTER_TYPE="minikube"
  elif [[ "$ctx" == microk8s* || "$providers" == *microk8s* || "$versions" == *microk8s* ]]; then
    CLUSTER_TYPE="microk8s"
  elif [[ "$ctx" == docker-desktop || "$ctx" == orbstack || "$ctx" == rancher-desktop* || "$ctx" == colima* ]]; then
    CLUSTER_TYPE="local"
  elif [[ "$versions" == *+k3s* || "$providers" == *k3s://* || "$ctx" == *k3s* ]]; then
    CLUSTER_TYPE="k3s"
  else
    CLUSTER_TYPE="registry"
  fi
fi

case "$CLUSTER_TYPE" in
  kind)
    echo "Detected kind cluster. Pushing ${IMAGE} to registry..."
    if docker push "${IMAGE}"; then
      exit 0
    fi
    if command -v kind >/dev/null 2>&1; then
      echo "Registry push failed; loading ${IMAGE} into kind cluster..." >&2
      if [[ -n "$ctx" && "$ctx" == kind-* ]]; then
        kind load docker-image "${IMAGE}" --name "${ctx#kind-}"
      else
        kind load docker-image "${IMAGE}"
      fi
    else
      exit 1
    fi
    ;;
  k3d)
    if ! command -v k3d >/dev/null 2>&1; then
      echo "Detected k3d cluster, but 'k3d' CLI was not found in PATH." >&2
      exit 1
    fi
    if [[ "$ctx" == k3d-* ]]; then
      cluster_name="${ctx#k3d-}"
      echo "Detected k3d cluster (${cluster_name}). Importing ${IMAGE}..."
      k3d image import "${IMAGE}" -c "${cluster_name}"
    else
      echo "Detected k3d cluster. Importing ${IMAGE}..."
      k3d image import "${IMAGE}"
    fi
    ;;
  k3s)
    if ! command -v k3s >/dev/null 2>&1; then
      echo "Detected K3s cluster, but 'k3s' CLI was not found in PATH." >&2
      echo "If deploying to a remote K3s cluster, set CONTROL_PLANE_IMAGE_REPO to a reachable registry and CLUSTER_TYPE=registry." >&2
      exit 1
    fi
    echo "Detected K3s cluster. Importing ${IMAGE} into containerd (k8s.io)..."
    if k3s ctr --namespace k8s.io images ls >/dev/null 2>&1; then
      docker save "${IMAGE}" | k3s ctr --namespace k8s.io images import -
    else
      docker save "${IMAGE}" | sudo k3s ctr --namespace k8s.io images import -
    fi
    ;;
  minikube)
    if [[ -z "$minikube_profile" ]]; then
      minikube_profile="$(kubectl get nodes --request-timeout=5s -o jsonpath='{.items[0].metadata.labels.minikube\.sigs\.k8s\.io/name}' 2>/dev/null || true)"
    fi
    if [[ -n "${MINIKUBE_ACTIVE_DOCKERD:-}" && ( -z "$minikube_profile" || "${MINIKUBE_ACTIVE_DOCKERD}" == "$minikube_profile" ) ]]; then
      echo "Detected Minikube Docker daemon (${MINIKUBE_ACTIVE_DOCKERD}). Skipping image load for ${IMAGE}."
      exit 0
    fi
    if ! command -v minikube >/dev/null 2>&1; then
      echo "Detected Minikube cluster, but 'minikube' CLI was not found in PATH." >&2
      exit 1
    fi
    if [[ -n "$minikube_profile" ]]; then
      echo "Detected Minikube cluster (profile: ${minikube_profile}). Loading ${IMAGE}..."
      minikube -p "${minikube_profile}" image load "${IMAGE}"
    else
      echo "Detected Minikube cluster. Loading ${IMAGE}..."
      minikube image load "${IMAGE}"
    fi
    ;;
  microk8s)
    if ! command -v microk8s >/dev/null 2>&1; then
      echo "Detected MicroK8s cluster, but 'microk8s' CLI was not found in PATH." >&2
      exit 1
    fi
    echo "Detected MicroK8s cluster. Importing ${IMAGE}..."
    docker save "${IMAGE}" | microk8s ctr image import -
    ;;
  local|docker-desktop|orbstack|rancher-desktop|colima)
    echo "Detected local Kubernetes runtime (${ctx:-$CLUSTER_TYPE}). Using local image ${IMAGE} directly."
    ;;
  registry)
    echo "Pushing ${IMAGE} to registry..."
    docker push "${IMAGE}"
    ;;
  *)
    echo "Unsupported CLUSTER_TYPE: ${CLUSTER_TYPE}. Expected auto, kind, k3d, k3s, minikube, microk8s, local, or registry." >&2
    exit 1
    ;;
esac
