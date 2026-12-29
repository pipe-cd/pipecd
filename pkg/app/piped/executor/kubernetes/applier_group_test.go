// Copyright 2024 The PipeCD Authors.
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

package kubernetes

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	provider "github.com/pipe-cd/pipecd/pkg/app/piped/platformprovider/kubernetes"
	"github.com/pipe-cd/pipecd/pkg/app/piped/platformprovider/kubernetes/kubernetestest"
	"github.com/pipe-cd/pipecd/pkg/config"
)

func TestMakeKeyFromProviderLabels(t *testing.T) {
	testcases := []struct {
		name   string
		labels map[string]string
		want   string
	}{
		{
			name: "empty",
			want: "",
		},
		{
			name: "one label",
			labels: map[string]string{
				"foo": "foo-1",
			},
			want: "foo:foo-1",
		},
		{
			name: "multiple labels",
			labels: map[string]string{
				"foo": "foo-1",
				"bar": "bar-1",
			},
			want: "bar:bar-1,foo:foo-1",
		},
		{
			name: "multiple labels in the reverse order",
			labels: map[string]string{
				"bar": "bar-1",
				"foo": "foo-1",
			},
			want: "bar:bar-1,foo:foo-1",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			got := makeKeyFromProviderLabels(tc.labels)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestApplierGroupGet(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	appliers := map[string]provider.Applier{
		"default": kubernetestest.NewMockApplier(ctrl),
		"a":       kubernetestest.NewMockApplier(ctrl),
		"b":       kubernetestest.NewMockApplier(ctrl),
	}
	deployment := provider.ResourceKey{Kind: "Deployment", Name: "web"}

	testcases := []struct {
		name   string
		routes []config.KubernetesResourceRoute
		want   string
	}{
		{
			name: "no routes",
			want: "default",
		},
		{
			name: "kind does not match",
			routes: []config.KubernetesResourceRoute{
				{
					Match:    &config.KubernetesResourceRouteMatcher{Kind: "Service"},
					Provider: config.KubernetesProviderMatcher{Name: "a"},
				},
			},
			want: "default",
		},
		{
			name: "name does not match",
			routes: []config.KubernetesResourceRoute{
				{
					Match: &config.KubernetesResourceRouteMatcher{
						Kind: "Deployment",
						Name: "api",
					},
					Provider: config.KubernetesProviderMatcher{Name: "a"},
				},
			},
			want: "default",
		},
		{
			name: "first matching route wins",
			routes: []config.KubernetesResourceRoute{
				{
					Match:    &config.KubernetesResourceRouteMatcher{Kind: "Deployment"},
					Provider: config.KubernetesProviderMatcher{Name: "a"},
				},
				{
					Provider: config.KubernetesProviderMatcher{Name: "b"},
				},
			},
			want: "a",
		},
		{
			name: "later route matches by name only",
			routes: []config.KubernetesResourceRoute{
				{
					Match:    &config.KubernetesResourceRouteMatcher{Kind: "Service"},
					Provider: config.KubernetesProviderMatcher{Name: "a"},
				},
				{
					Match:    &config.KubernetesResourceRouteMatcher{Name: "web"},
					Provider: config.KubernetesProviderMatcher{Name: "b"},
				},
			},
			want: "b",
		},
		{
			name: "no matcher matches any resource",
			routes: []config.KubernetesResourceRoute{
				{
					Provider: config.KubernetesProviderMatcher{Name: "a"},
				},
			},
			want: "a",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			group := applierGroup{
				resourceRoutes: tc.routes,
				appliers:       appliers,
				defaultApplier: appliers["default"],
			}
			got, err := group.Get(deployment)
			require.NoError(t, err)
			// Mocks sharing a controller are deeply equal, so compare the pointers.
			assert.Same(t, appliers[tc.want], got)
		})
	}
}

func TestApplierGroupGetByLabels(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	// Every labeled provider must receive the manifest exactly once.
	a := kubernetestest.NewMockApplier(ctrl)
	a.EXPECT().ApplyManifest(gomock.Any(), gomock.Any()).Return(nil)
	b := kubernetestest.NewMockApplier(ctrl)
	b.EXPECT().ApplyManifest(gomock.Any(), gomock.Any()).Return(nil)
	// The default applier has no expectation, so calling it fails the test.
	defaultApplier := kubernetestest.NewMockApplier(ctrl)

	group := applierGroup{
		resourceRoutes: []config.KubernetesResourceRoute{
			{
				Provider: config.KubernetesProviderMatcher{Labels: map[string]string{"env": "prod"}},
			},
		},
		appliers: map[string]provider.Applier{
			"default": defaultApplier,
			"a":       a,
			"b":       b,
		},
		labeledProviders: map[string][]string{"env:prod": {"a", "b"}},
		defaultApplier:   defaultApplier,
	}

	got, err := group.Get(provider.ResourceKey{Kind: "Deployment", Name: "web"})
	require.NoError(t, err)
	require.NoError(t, got.ApplyManifest(context.Background(), provider.Manifest{}))
}

func TestApplierGroupGetError(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name             string
		provider         config.KubernetesProviderMatcher
		labeledProviders map[string][]string
	}{
		{
			name:     "provider name not found",
			provider: config.KubernetesProviderMatcher{Name: "unknown"},
		},
		{
			name:     "no provider matches the labels",
			provider: config.KubernetesProviderMatcher{Labels: map[string]string{"env": "prod"}},
		},
		{
			name:             "labeled provider has no applier",
			provider:         config.KubernetesProviderMatcher{Labels: map[string]string{"env": "prod"}},
			labeledProviders: map[string][]string{"env:prod": {"unknown"}},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			group := applierGroup{
				resourceRoutes:   []config.KubernetesResourceRoute{{Provider: tc.provider}},
				labeledProviders: tc.labeledProviders,
				// Set a default to check that errors don't fall back to it.
				defaultApplier: kubernetestest.NewMockApplier(gomock.NewController(t)),
			}
			got, err := group.Get(provider.ResourceKey{Kind: "Deployment", Name: "web"})
			require.Error(t, err)
			assert.Nil(t, got)
		})
	}
}
