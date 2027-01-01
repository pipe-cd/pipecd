// Copyright 2025 The PipeCD Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package store

import (
	"context"
	"fmt"
	"slices"
	"time"

	"go.uber.org/zap"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/dynamic/dynamicinformer"
	restclient "k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"

	kubeconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes/provider"
)

var (
	// This is the default whitelist of resources that should be watched.
	// User can add/remove other resources to be watched at appStateInformer in the deploy target config.
	groupWhitelist = map[string]struct{}{
		"":                          {},
		"apps":                      {},
		"extensions":                {},
		"batch":                     {},
		"storage.k8s.io":            {},
		"autoscaling":               {},
		"networking.k8s.io":         {},
		"apiextensions.k8s.io":      {},
		"rbac.authorization.k8s.io": {},
		"policy":                    {},
		"apiregistration.k8s.io":    {},
		"authorization.k8s.io":      {},
	}
	versionWhitelist = map[string]struct{}{
		"v1":      {},
		"v1beta1": {},
		"v1beta2": {},
		"v2":      {},
	}
	kindWhitelist = map[string]struct{}{
		"Service":                  {},
		"Endpoints":                {},
		"Deployment":               {},
		"DaemonSet":                {},
		"StatefulSet":              {},
		"ReplicationController":    {},
		"ReplicaSet":               {},
		"Pod":                      {},
		"Job":                      {},
		"CronJob":                  {},
		"ConfigMap":                {},
		"Secret":                   {},
		"Ingress":                  {},
		"NetworkPolicy":            {},
		"StorageClass":             {},
		"PersistentVolume":         {},
		"PersistentVolumeClaim":    {},
		"HorizontalPodAutoscaler":  {},
		"ServiceAccount":           {},
		"Role":                     {},
		"RoleBinding":              {},
		"ClusterRole":              {},
		"ClusterRoleBinding":       {},
		"CustomResourceDefinition": {},
		"PodDisruptionBudget":      {},
		"PodSecurityPolicy":        {},
		"APIService":               {},
		"LocalSubjectAccessReview": {},
		"SelfSubjectAccessReview":  {},
		"SelfSubjectRulesReview":   {},
		"SubjectAccessReview":      {},
		"ResourceQuota":            {},
		"PodTemplate":              {},
		"IngressClass":             {},
		"Namespace":                {},
	}
)

// reflector watches the live state of application with the cluster
// and triggers the specified callbacks.
type reflector struct {
	// The namespace to watch the resources.
	// If the namespace is empty, the reflector will watch the resources in all namespaces.
	namespace string
	// The matcher to filter the resources that should be watched.
	targetMatcher gvkMatcher
	// The event handler to handle the events of the resources.
	resourceEventHandler resourceEventHandler

	// The kubeconfig to connect to the Kubernetes cluster.
	kubeConfig *restclient.Config
	// The logger to log the events.
	logger *zap.Logger

	// The API versions watched for each kind, in the order of preference of the cluster.
	// This is immutable after the reflector is started.
	watchingAPIVersions map[schema.GroupKind][]string
}

// gvkMatcher is used to filter the resources that should be watched.
type gvkMatcher interface {
	// matchGVK returns true if the resource should be watched.
	matchGVK(gvk schema.GroupVersionKind) bool
}

// resourceEventHandler is used to handle the events of the resources.
type resourceEventHandler interface {
	// onAdd is called when a resource is added.
	onAdd(m provider.Manifest)
	// onUpdate is called when a resource is updated.
	onUpdate(old, new provider.Manifest)
	// onDelete is called when a resource is deleted.
	onDelete(m provider.Manifest)
}

// start starts the reflector.
// It returns the list of resources that is watched by the reflector.
// This is immutable after the reflector is started.
func (r *reflector) start(ctx context.Context) ([]schema.GroupVersionKind, error) {
	discoveryClient, err := discovery.NewDiscoveryClientForConfig(r.kubeConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create discovery client: %v", err)
	}
	_, lists, err := discoveryClient.ServerGroupsAndResources()
	if err != nil {
		return nil, fmt.Errorf("failed to fetch groups and resources: %v", err)
	}

	var (
		targetResources, namespacedTargetResources []schema.GroupVersionResource
		watchingResourceKinds                      []schema.GroupVersionKind
	)

	for _, list := range lists {
		for _, resource := range list.APIResources {
			gvk := schema.FromAPIVersionAndKind(list.GroupVersion, resource.Kind)
			if !r.targetMatcher.matchGVK(gvk) {
				r.logger.Info("skipping resource because it does not match the target matcher", zap.String("group", gvk.Group), zap.String("version", gvk.Version), zap.String("kind", gvk.Kind))
				continue
			}
			if !isSupportedWatch(resource) || !isSupportedList(resource) {
				r.logger.Info("skipping resource because it does not support watch or list", zap.String("group", gvk.Group), zap.String("version", gvk.Version), zap.String("kind", gvk.Kind))
				continue
			}
			watchingResourceKinds = append(watchingResourceKinds, gvk)

			gv := gvk.GroupVersion()
			target := gv.WithResource(resource.Name)
			if resource.Namespaced {
				namespacedTargetResources = append(namespacedTargetResources, target)
			} else {
				targetResources = append(targetResources, target)
			}
		}
	}
	r.setWatchingAPIVersions(watchingResourceKinds)
	r.logger.Info("filtered target resources",
		zap.Any("targetResources", targetResources),
		zap.Any("namespacedTargetResources", namespacedTargetResources),
	)

	dynamicClient, err := dynamic.NewForConfig(r.kubeConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create dynamic client: %v", err)
	}

	// we can use ctx.Done() to handle the stop signal
	stopCh := ctx.Done()

	startInformer := func(namespace string, resources []schema.GroupVersionResource) {
		factory := dynamicinformer.NewFilteredDynamicSharedInformerFactory(dynamicClient, 30*time.Minute, namespace, nil)
		for _, tr := range resources {
			di := factory.ForResource(tr).Informer()
			di.AddEventHandler(r)
			go di.Run(stopCh)
			if cache.WaitForCacheSync(stopCh, di.HasSynced) {
				r.logger.Info(fmt.Sprintf("informer cache for %v has been synced", tr))
			} else {
				// TODO: Handle the case informer cache has not been synced correctly.
				r.logger.Info(fmt.Sprintf("informer cache for %v has not been synced correctly", tr))
			}
		}
	}

	ns := r.namespace
	if ns == "" {
		ns = metav1.NamespaceAll
	}
	r.logger.Info(fmt.Sprintf("start running %d namespaced-resource informers", len(namespacedTargetResources)))
	startInformer(ns, namespacedTargetResources)

	if ns == metav1.NamespaceAll {
		r.logger.Info(fmt.Sprintf("start running %d non-namespaced-resource informers", len(targetResources)))
		startInformer(metav1.NamespaceAll, targetResources)
	}

	r.logger.Info("all informer caches have been synced")
	return watchingResourceKinds, nil
}

// setWatchingAPIVersions stores the API versions watched for each kind.
// The given kinds must be in the order returned by the discovery API, which starts with the preferred version.
func (r *reflector) setWatchingAPIVersions(kinds []schema.GroupVersionKind) {
	r.watchingAPIVersions = make(map[schema.GroupKind][]string, len(kinds))
	for _, k := range kinds {
		r.watchingAPIVersions[k.GroupKind()] = append(r.watchingAPIVersions[k.GroupKind()], k.GroupVersion().String())
	}
}

// isTargetAPIVersion reports whether the events of the given manifest should be handled.
// All API versions of a kind are watched, so the events of an object are received once for each of them.
// For example, a HorizontalPodAutoscaler is received as both autoscaling/v2 and autoscaling/v1.
// Only one of them is handled: the version defined in Git, because the drift detection compares
// the live manifest with the one in Git, or the preferred version when that one is not watched.
func (r *reflector) isTargetAPIVersion(m provider.Manifest) bool {
	original := schema.FromAPIVersionAndKind(m.GetAnnotations()[provider.LabelOriginalAPIVersion], m.Kind())
	if slices.Contains(r.watchingAPIVersions[original.GroupKind()], original.GroupVersion().String()) {
		return m.APIVersion() == original.GroupVersion().String()
	}

	versions := r.watchingAPIVersions[m.GroupVersionKind().GroupKind()]
	return len(versions) == 0 || m.APIVersion() == versions[0]
}

// OnAdd implements cache.ResourceEventHandler.
func (r *reflector) OnAdd(obj any, isInInitialList bool) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok {
		r.logger.Error("failed to convert object to unstructured", zap.Any("object", obj))
		return
	}

	m := provider.FromUnstructured(u)
	if !r.isTargetAPIVersion(m) {
		return
	}

	r.logger.Debug("received add event", zap.String("manifest", m.Key().ReadableString()))
	r.resourceEventHandler.onAdd(m)
}

// OnUpdate implements cache.ResourceEventHandler.
func (r *reflector) OnUpdate(oldObj, newObj any) {
	u, ok := newObj.(*unstructured.Unstructured)
	if !ok {
		r.logger.Error("failed to convert object to unstructured", zap.Any("object", newObj))
		return
	}
	oldU, ok := oldObj.(*unstructured.Unstructured)
	if !ok {
		r.logger.Error("failed to convert object to unstructured", zap.Any("object", oldObj))
		return
	}

	m := provider.FromUnstructured(u)
	oldM := provider.FromUnstructured(oldU)
	if !r.isTargetAPIVersion(m) {
		return
	}

	r.logger.Debug("received update event", zap.String("manifest", m.Key().ReadableString()))
	r.resourceEventHandler.onUpdate(oldM, m)
}

// OnDelete implements cache.ResourceEventHandler.
func (r *reflector) OnDelete(obj any) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok {
		r.logger.Error("failed to convert object to unstructured", zap.Any("object", obj))
		return
	}

	m := provider.FromUnstructured(u)
	if !r.isTargetAPIVersion(m) {
		return
	}

	r.logger.Debug("received delete event", zap.String("manifest", m.Key().ReadableString()))
	r.resourceEventHandler.onDelete(m)
}

func isSupportedWatch(r metav1.APIResource) bool {
	return slices.Contains(r.Verbs, "watch")
}

func isSupportedList(r metav1.APIResource) bool {
	return slices.Contains(r.Verbs, "list")
}

type resourceMatcher struct {
	includes map[string]struct{}
	excludes map[string]struct{}
}

func newResourceMatcher(cfg kubeconfig.KubernetesAppStateInformer) *resourceMatcher {
	r := &resourceMatcher{
		includes: make(map[string]struct{}, len(cfg.IncludeResources)),
		excludes: make(map[string]struct{}, len(cfg.ExcludeResources)),
	}

	for _, m := range cfg.IncludeResources {
		if m.Kind == "" {
			r.includes[m.APIVersion] = struct{}{}
		} else {
			r.includes[m.APIVersion+":"+m.Kind] = struct{}{}
		}
	}
	for _, m := range cfg.ExcludeResources {
		if m.Kind == "" {
			r.excludes[m.APIVersion] = struct{}{}
		} else {
			r.excludes[m.APIVersion+":"+m.Kind] = struct{}{}
		}
	}
	return r
}

func (m *resourceMatcher) matchGVK(gvk schema.GroupVersionKind) bool {
	var (
		gv         = gvk.GroupVersion()
		apiVersion = gv.String()
		key        = apiVersion + ":" + gvk.Kind
	)

	// Any resource matches the specified ExcludeResources will be ignored.
	if _, ok := m.excludes[apiVersion]; ok {
		return false
	}
	if _, ok := m.excludes[key]; ok {
		return false
	}

	// Any resources matches the specified IncludeResources will be included.
	if _, ok := m.includes[apiVersion]; ok {
		return true
	}
	if _, ok := m.includes[key]; ok {
		return true
	}

	// Check the predefined list.
	if _, ok := kindWhitelist[gvk.Kind]; !ok {
		return false
	}
	if _, ok := groupWhitelist[gv.Group]; !ok {
		return false
	}
	if _, ok := versionWhitelist[gv.Version]; !ok {
		return false
	}

	return true
}
