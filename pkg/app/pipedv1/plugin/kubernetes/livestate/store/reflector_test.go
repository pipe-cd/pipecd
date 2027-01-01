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
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
	"k8s.io/apimachinery/pkg/runtime/schema"
	restclient "k8s.io/client-go/rest"

	kubeconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes/config"
)

func TestResourceMatcher_matchGVK(t *testing.T) {
	tests := []struct {
		name     string
		config   kubeconfig.KubernetesAppStateInformer
		gvk      schema.GroupVersionKind
		expected bool
	}{
		{
			name: "exclude by APIVersion only",
			config: kubeconfig.KubernetesAppStateInformer{
				ExcludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "apps/v1"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"},
			expected: false,
		},
		{
			name: "exclude by APIVersion and Kind",
			config: kubeconfig.KubernetesAppStateInformer{
				ExcludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "apps/v1", Kind: "Deployment"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"},
			expected: false,
		},
		{
			name: "exclude doesn't match different Kind",
			config: kubeconfig.KubernetesAppStateInformer{
				ExcludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "apps/v1", Kind: "Deployment"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "StatefulSet"},
			expected: true, // Should fall back to whitelist check
		},
		{
			name: "include by APIVersion only",
			config: kubeconfig.KubernetesAppStateInformer{
				IncludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "custom.io/v1alpha1"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "custom.io", Version: "v1alpha1", Kind: "CustomResource"},
			expected: true,
		},
		{
			name: "include by APIVersion and Kind",
			config: kubeconfig.KubernetesAppStateInformer{
				IncludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "custom.io/v1alpha1", Kind: "CustomResource"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "custom.io", Version: "v1alpha1", Kind: "CustomResource"},
			expected: true,
		},
		{
			name: "include doesn't match different Kind",
			config: kubeconfig.KubernetesAppStateInformer{
				IncludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "custom.io/v1alpha1", Kind: "CustomResource"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "custom.io", Version: "v1alpha1", Kind: "AnotherResource"},
			expected: false, // Not in whitelist either
		},
		{
			name:     "whitelisted resource - core v1 Pod",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "", Version: "v1", Kind: "Pod"},
			expected: true,
		},
		{
			name:     "whitelisted resource - apps/v1 Deployment",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"},
			expected: true,
		},
		{
			name:     "non-whitelisted Kind",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "UnknownKind"},
			expected: false,
		},
		{
			name:     "non-whitelisted Group",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "unknown.io", Version: "v1", Kind: "Pod"},
			expected: false,
		},
		{
			name:     "non-whitelisted Version",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v3", Kind: "Deployment"},
			expected: false,
		},
		{
			name: "exclude takes precedence over include",
			config: kubeconfig.KubernetesAppStateInformer{
				IncludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "apps/v1"},
				},
				ExcludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "apps/v1", Kind: "Deployment"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"},
			expected: false,
		},
		{
			name: "include different Kind in same APIVersion",
			config: kubeconfig.KubernetesAppStateInformer{
				IncludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "apps/v1"},
				},
				ExcludeResources: []kubeconfig.KubernetesResourceMatcher{
					{APIVersion: "apps/v1", Kind: "Deployment"},
				},
			},
			gvk:      schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "StatefulSet"},
			expected: true, // Included by APIVersion, not excluded by specific Kind
		},
		{
			name:     "v1beta1 version is whitelisted",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "extensions", Version: "v1beta1", Kind: "Ingress"},
			expected: true,
		},
		{
			name:     "v1beta2 version is whitelisted",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "autoscaling", Version: "v1beta2", Kind: "HorizontalPodAutoscaler"},
			expected: true,
		},
		{
			name:     "v2 version is whitelisted",
			config:   kubeconfig.KubernetesAppStateInformer{},
			gvk:      schema.GroupVersionKind{Group: "autoscaling", Version: "v2", Kind: "HorizontalPodAutoscaler"},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			matcher := newResourceMatcher(tt.config)
			result := matcher.matchGVK(tt.gvk)
			if result != tt.expected {
				t.Errorf("matchGVK() = %v, expected %v", result, tt.expected)
			}
		})
	}
}

func TestNewResourceMatcher(t *testing.T) {
	config := kubeconfig.KubernetesAppStateInformer{
		IncludeResources: []kubeconfig.KubernetesResourceMatcher{
			{APIVersion: "apps/v1"},
			{APIVersion: "custom.io/v1alpha1", Kind: "CustomResource"},
		},
		ExcludeResources: []kubeconfig.KubernetesResourceMatcher{
			{APIVersion: "batch/v1"},
			{APIVersion: "apps/v1", Kind: "Deployment"},
		},
	}

	matcher := newResourceMatcher(config)

	// Test includes
	if _, ok := matcher.includes["apps/v1"]; !ok {
		t.Error("Expected 'apps/v1' to be in includes")
	}
	if _, ok := matcher.includes["custom.io/v1alpha1:CustomResource"]; !ok {
		t.Error("Expected 'custom.io/v1alpha1:CustomResource' to be in includes")
	}

	// Test excludes
	if _, ok := matcher.excludes["batch/v1"]; !ok {
		t.Error("Expected 'batch/v1' to be in excludes")
	}
	if _, ok := matcher.excludes["apps/v1:Deployment"]; !ok {
		t.Error("Expected 'apps/v1:Deployment' to be in excludes")
	}

	// Test counts
	if len(matcher.includes) != 2 {
		t.Errorf("Expected 2 includes, got %d", len(matcher.includes))
	}
	if len(matcher.excludes) != 2 {
		t.Errorf("Expected 2 excludes, got %d", len(matcher.excludes))
	}
}

// fakeGVKMatcher is a gvkMatcher that records the kinds it is asked about.
// It matches none of them, so the reflector does not start any informer.
type fakeGVKMatcher struct {
	gvks []schema.GroupVersionKind
}

func (m *fakeGVKMatcher) matchGVK(gvk schema.GroupVersionKind) bool {
	m.gvks = append(m.gvks, gvk)
	return false
}

func TestReflector_start(t *testing.T) {
	t.Parallel()

	// The discovery documents of a cluster that serves an aggregated API, metrics.k8s.io.
	// They are plain JSON, so the client asks for the resources of each group version separately.
	discoveryDocuments := map[string]string{
		"/api":                         `{"kind":"APIVersions","versions":["v1"]}`,
		"/api/v1":                      `{"kind":"APIResourceList","apiVersion":"v1","groupVersion":"v1","resources":[{"name":"pods","namespaced":true,"kind":"Pod","verbs":["list","watch"]}]}`,
		"/apis":                        `{"kind":"APIGroupList","apiVersion":"v1","groups":[{"name":"apps","versions":[{"groupVersion":"apps/v1","version":"v1"}]},{"name":"metrics.k8s.io","versions":[{"groupVersion":"metrics.k8s.io/v1beta1","version":"v1beta1"}]}]}`,
		"/apis/apps/v1":                `{"kind":"APIResourceList","apiVersion":"v1","groupVersion":"apps/v1","resources":[{"name":"deployments","namespaced":true,"kind":"Deployment","verbs":["list","watch"]}]}`,
		"/apis/metrics.k8s.io/v1beta1": `{"kind":"APIResourceList","apiVersion":"v1","groupVersion":"metrics.k8s.io/v1beta1","resources":[{"name":"pods","namespaced":true,"kind":"PodMetrics","verbs":["list","watch"]}]}`,
	}

	tests := []struct {
		name string
		// The paths that the API server answers with 503 Service Unavailable.
		unavailable []string
		// The paths that the API server answers with 404 Not Found.
		notFound []string
		// The kinds that are given to the target matcher.
		want    []schema.GroupVersionKind
		wantErr bool
	}{
		{
			name: "all groups are available",
			want: []schema.GroupVersionKind{
				{Version: "v1", Kind: "Pod"},
				{Group: "apps", Version: "v1", Kind: "Deployment"},
				{Group: "metrics.k8s.io", Version: "v1beta1", Kind: "PodMetrics"},
			},
		},
		{
			name:        "one group is unavailable",
			unavailable: []string{"/apis/metrics.k8s.io/v1beta1"},
			want: []schema.GroupVersionKind{
				{Version: "v1", Kind: "Pod"},
				{Group: "apps", Version: "v1", Kind: "Deployment"},
			},
		},
		{
			name:        "the list of groups is unavailable",
			unavailable: []string{"/apis"},
			wantErr:     true,
		},
		{
			name:        "the resources of all groups are unavailable",
			unavailable: []string{"/api/v1", "/apis/apps/v1", "/apis/metrics.k8s.io/v1beta1"},
			wantErr:     true,
		},
		{
			// The client gives an empty list without an error for the core group that is not found.
			name:        "no resources are discovered",
			unavailable: []string{"/apis/apps/v1", "/apis/metrics.k8s.io/v1beta1"},
			notFound:    []string{"/api/v1"},
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				document, ok := discoveryDocuments[r.URL.Path]
				switch {
				case !ok || slices.Contains(tt.notFound, r.URL.Path):
					http.NotFound(w, r)
				case slices.Contains(tt.unavailable, r.URL.Path):
					// This is how the API server answers for an aggregated API whose backend is down.
					http.Error(w, "service unavailable", http.StatusServiceUnavailable)
				default:
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(document))
				}
			}))
			t.Cleanup(server.Close)

			matcher := &fakeGVKMatcher{}
			rf := &reflector{
				targetMatcher: matcher,
				kubeConfig:    &restclient.Config{Host: server.URL},
				logger:        zaptest.NewLogger(t),
			}

			_, err := rf.start(t.Context())
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, matcher.gvks)
		})
	}
}

// Recent API servers return all groups and their resources in one aggregated document,
// where the group versions that could not be refreshed are marked as stale.
func TestReflector_start_aggregatedDiscovery(t *testing.T) {
	t.Parallel()

	const contentType = "application/json;g=apidiscovery.k8s.io;v=v2;as=APIGroupDiscoveryList"
	discoveryDocuments := map[string]string{
		"/api":  `{"kind":"APIGroupDiscoveryList","apiVersion":"apidiscovery.k8s.io/v2","items":[{"metadata":{"name":""},"versions":[{"version":"v1","freshness":"Current","resources":[{"resource":"pods","responseKind":{"group":"","version":"v1","kind":"Pod"},"scope":"Namespaced","singularResource":"pod","verbs":["list","watch"]}]}]}]}`,
		"/apis": `{"kind":"APIGroupDiscoveryList","apiVersion":"apidiscovery.k8s.io/v2","items":[{"metadata":{"name":"apps"},"versions":[{"version":"v1","freshness":"Current","resources":[{"resource":"deployments","responseKind":{"group":"apps","version":"v1","kind":"Deployment"},"scope":"Namespaced","singularResource":"deployment","verbs":["list","watch"]}]}]},{"metadata":{"name":"metrics.k8s.io"},"versions":[{"version":"v1beta1","freshness":"Stale","resources":[{"resource":"pods","responseKind":{"group":"metrics.k8s.io","version":"v1beta1","kind":"PodMetrics"},"scope":"Namespaced","singularResource":"pod","verbs":["list","watch"]}]}]}]}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		document, ok := discoveryDocuments[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write([]byte(document))
	}))
	t.Cleanup(server.Close)

	matcher := &fakeGVKMatcher{}
	rf := &reflector{
		targetMatcher: matcher,
		kubeConfig:    &restclient.Config{Host: server.URL},
		logger:        zaptest.NewLogger(t),
	}

	_, err := rf.start(t.Context())
	require.NoError(t, err)
	assert.ElementsMatch(t, []schema.GroupVersionKind{
		{Version: "v1", Kind: "Pod"},
		{Group: "apps", Version: "v1", Kind: "Deployment"},
	}, matcher.gvks)
	assert.Len(t, rf.undiscovered, 1)
	assert.Contains(t, rf.undiscovered, schema.GroupVersion{Group: "metrics.k8s.io", Version: "v1beta1"})
}

func TestStore_UndiscoveredResourceKinds(t *testing.T) {
	t.Parallel()

	rf := &reflector{
		targetMatcher: newResourceMatcher(kubeconfig.KubernetesAppStateInformer{}),
		undiscovered: map[schema.GroupVersion]error{
			{Group: "apps", Version: "v1"}:                assert.AnError,
			{Group: "metrics.k8s.io", Version: "v1beta1"}: assert.AnError,
		},
	}
	s := &Store{
		deployTargetResources: map[string]*deployTargetResources{
			"target": {isUndiscovered: rf.isUndiscovered},
		},
	}

	got, err := s.UndiscoveredResourceKinds("target", []schema.GroupVersionKind{
		{Group: "apps", Version: "v1", Kind: "Deployment"},
		{Version: "v1", Kind: "Service"},
		// This kind is not watched even if its group is available.
		{Group: "metrics.k8s.io", Version: "v1beta1", Kind: "PodMetrics"},
	})
	require.NoError(t, err)
	assert.Equal(t, []schema.GroupVersionKind{{Group: "apps", Version: "v1", Kind: "Deployment"}}, got)

	_, err = s.UndiscoveredResourceKinds("unknown", nil)
	require.Error(t, err)
}
