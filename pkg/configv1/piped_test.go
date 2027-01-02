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

package config

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pipe-cd/pipecd/pkg/model"
)

func TestPipedConfig(t *testing.T) {
	testcases := []struct {
		fileName           string
		expectedKind       Kind
		expectedAPIVersion string
		expectedSpec       any
		expectedError      error
	}{
		{
			fileName:           "testdata/piped/piped-config.yaml",
			expectedKind:       KindPiped,
			expectedAPIVersion: "pipecd.dev/v1beta1",
			expectedSpec: &PipedSpec{
				ProjectID:             "test-project",
				PipedID:               "test-piped",
				PipedKeyFile:          "etc/piped/key",
				APIAddress:            "your-pipecd.domain",
				WebAddress:            "https://your-pipecd.domain",
				SyncInterval:          Duration(time.Minute),
				AppConfigSyncInterval: Duration(time.Minute),
				Git: PipedGit{
					Username:   "username",
					Email:      "username@email.com",
					SSHKeyFile: "/etc/piped-secret/ssh-key",
				},
				Repositories: []PipedRepository{
					{
						RepoID: "repo1",
						Remote: "git@github.com:org/repo1.git",
						Branch: "master",
					},
					{
						RepoID: "repo2",
						Remote: "git@github.com:org/repo2.git",
						Branch: "master",
					},
				},
				Notifications: Notifications{
					Routes: []NotificationRoute{
						{
							Name: "dev-slack",
							Labels: map[string]string{
								"env":  "dev",
								"team": "pipecd",
							},
							Receiver: "dev-slack-channel",
						},
						{
							Name: "prod-slack",
							Labels: map[string]string{
								"env": "dev",
							},
							Events:   []string{"DEPLOYMENT_TRIGGERED", "DEPLOYMENT_SUCCEEDED"},
							Receiver: "prod-slack-channel",
						},
						{
							Name:     "integration-slack",
							Receiver: "integration-slack-api",
						},
						{
							Name:     "all-events-to-ci",
							Receiver: "ci-webhook",
						},
					},
					Receivers: []NotificationReceiver{
						{
							Name: "dev-slack-channel",
							Slack: &NotificationReceiverSlack{
								HookURL: "https://slack.com/dev",
							},
						},
						{
							Name: "prod-slack-channel",
							Slack: &NotificationReceiverSlack{
								HookURL: "https://slack.com/prod",
							},
						},
						{
							Name: "integration-slack-api",
							Slack: &NotificationReceiverSlack{
								OAuthToken: "token",
								ChannelID:  "testid",
							},
						},
						{
							Name: "hookurl-with-mentioned-groups",
							Slack: &NotificationReceiverSlack{
								HookURL:         "https://slack.com/dev",
								MentionedGroups: []string{"<!subteam^group1>", "<!subteam^group2>"},
							},
						},
						{
							Name: "hookurl-with-mentioned-accounts",
							Slack: &NotificationReceiverSlack{
								HookURL:           "https://slack.com/dev",
								MentionedAccounts: []string{"user1", "user2"},
							},
						},
						{
							Name: "hookurl-with-mentioned-both-accounts-and-groups",
							Slack: &NotificationReceiverSlack{
								HookURL:           "https://slack.com/dev",
								MentionedAccounts: []string{"user1", "user2"},
								MentionedGroups:   []string{"<!subteam^group1>", "<!subteam^group2>"},
							},
						},
						{
							Name: "integration-slack-api-with-mentioned-accounts",
							Slack: &NotificationReceiverSlack{
								OAuthToken:        "token",
								ChannelID:         "testid",
								MentionedAccounts: []string{"user1", "user2"},
							},
						},
						{
							Name: "integration-slack-api-with-mentioned-groups",
							Slack: &NotificationReceiverSlack{
								OAuthToken:      "token",
								ChannelID:       "testid",
								MentionedGroups: []string{"<!subteam^group1>", "<!subteam^group2>"},
							},
						},
						{
							Name: "integration-slack-api-with-mentioned-both-accounts-groups",
							Slack: &NotificationReceiverSlack{
								OAuthToken:        "token",
								ChannelID:         "testid",
								MentionedAccounts: []string{"user1", "user2"},
								MentionedGroups:   []string{"<!subteam^group1>", "<!subteam^group2>"},
							},
						},
						{
							Name: "integration-slack-api-with-oauthTokenData",
							Slack: &NotificationReceiverSlack{
								OAuthTokenData: "token",
								ChannelID:      "testid",
							},
						},
						{
							Name: "integration-slack-api-with-oauthTokenFile",
							Slack: &NotificationReceiverSlack{
								OAuthTokenFile: "foo/bar",
								ChannelID:      "testid",
							},
						},
						{
							Name: "integration-slack-api-with-oauthTokenFile-and-mentioned-accounts",
							Slack: &NotificationReceiverSlack{
								OAuthTokenFile:    "foo/bar",
								ChannelID:         "testid",
								MentionedAccounts: []string{"user1", "user2"},
							},
						},
						{
							Name: "integration-slack-api-with-oauthTokenFile-and-mentioned-groups",
							Slack: &NotificationReceiverSlack{
								OAuthTokenFile:  "foo/bar",
								ChannelID:       "testid",
								MentionedGroups: []string{"<!subteam^group1>", "<!subteam^group2>"},
							},
						},
						{
							Name: "integration-slack-api-with-oauthTokenFile-and-mentioned-both-accounts-and-groups",
							Slack: &NotificationReceiverSlack{
								OAuthTokenFile:    "foo/bar",
								ChannelID:         "testid",
								MentionedAccounts: []string{"user1", "user2"},
								MentionedGroups:   []string{"<!subteam^group1>", "<!subteam^group2>"},
							},
						},
						{
							Name: "integration-slack-api-with-oauthTokenData-and-mentioned-accounts",
							Slack: &NotificationReceiverSlack{
								OAuthTokenData:    "token",
								ChannelID:         "testid",
								MentionedAccounts: []string{"user1", "user2"},
							},
						},
						{
							Name: "integration-slack-api-with-oauthTokenData-and-mentioned-groups",
							Slack: &NotificationReceiverSlack{
								OAuthTokenData:  "token",
								ChannelID:       "testid",
								MentionedGroups: []string{"<!subteam^group1>", "<!subteam^group2>"},
							},
						},
						{
							Name: "integration-slack-api-with-oauthTokenData-and-mentioned-both-accounts-and-groups",
							Slack: &NotificationReceiverSlack{
								OAuthTokenData:    "token",
								ChannelID:         "testid",
								MentionedAccounts: []string{"user1", "user2"},
								MentionedGroups:   []string{"<!subteam^group1>", "<!subteam^group2>"},
							},
						},
						{
							Name: "ci-webhook",
							Webhook: &NotificationReceiverWebhook{
								URL:            "https://pipecd.dev/dev-hook",
								SignatureKey:   "PipeCD-Signature",
								SignatureValue: "random-signature-string",
							},
						},
					},
				},
				SecretManagement: &SecretManagement{
					Type: model.SecretManagementTypeKeyPair,
					KeyPair: &SecretManagementKeyPair{
						PrivateKeyFile: "/etc/piped-secret/pair-private-key",
						PublicKeyFile:  "/etc/piped-secret/pair-public-key",
					},
				},
				EventWatcher: PipedEventWatcher{
					CheckInterval: Duration(10 * time.Minute),
					GitRepos: []PipedEventWatcherGitRepo{
						{
							RepoID:        "repo-1",
							CommitMessage: "Update values by Event watcher",
							Includes:      []string{"event-watcher-dev.yaml", "event-watcher-stg.yaml"},
						},
					},
				},
				PlanPreview: PipedPlanPreview{
					WorkerNum:              5,
					CommandQueueBufferSize: 20,
					CommandCheckInterval:   Duration(5 * time.Second),
					CommandHandleTimeout:   Duration(10 * time.Minute),
				},
			},
			expectedError: nil,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.fileName, func(t *testing.T) {
			cfg, err := LoadFromYAML[*PipedSpec](tc.fileName)
			require.Equal(t, tc.expectedError, err)
			if err == nil {
				assert.Equal(t, tc.expectedKind, cfg.Kind)
				assert.Equal(t, tc.expectedAPIVersion, cfg.APIVersion)
				assert.Equal(t, tc.expectedSpec, cfg.Spec)
			}
		})
	}
}

func TestPipedPlanPreviewValidate(t *testing.T) {
	testcases := []struct {
		name                 string
		planPreview          PipedPlanPreview
		wantErr              bool
		wantPipedPlanPreview PipedPlanPreview
	}{
		{
			name:    "negative workerNum",
			wantErr: true,
			planPreview: PipedPlanPreview{
				WorkerNum: -1,
			},
			wantPipedPlanPreview: PipedPlanPreview{
				WorkerNum: -1,
			},
		},
		{
			name:    "negative commandQueueBufferSize",
			wantErr: true,
			planPreview: PipedPlanPreview{
				CommandQueueBufferSize: -1,
			},
			wantPipedPlanPreview: PipedPlanPreview{
				CommandQueueBufferSize: -1,
			},
		},
		{
			name:    "negative commandCheckInterval",
			wantErr: true,
			planPreview: PipedPlanPreview{
				CommandCheckInterval: Duration(-time.Second),
			},
			wantPipedPlanPreview: PipedPlanPreview{
				CommandCheckInterval: Duration(-time.Second),
			},
		},
		{
			name:    "negative commandHandleTimeout",
			wantErr: true,
			planPreview: PipedPlanPreview{
				CommandHandleTimeout: Duration(-time.Minute),
			},
			wantPipedPlanPreview: PipedPlanPreview{
				CommandHandleTimeout: Duration(-time.Minute),
			},
		},
		{
			name:    "all zero",
			wantErr: false,
			planPreview: PipedPlanPreview{
				WorkerNum:              0,
				CommandQueueBufferSize: 0,
				CommandCheckInterval:   Duration(0),
				CommandHandleTimeout:   Duration(0),
			},
			wantPipedPlanPreview: PipedPlanPreview{
				WorkerNum:              0,
				CommandQueueBufferSize: 0,
				CommandCheckInterval:   Duration(0),
				CommandHandleTimeout:   Duration(0),
			},
		},
		{
			name:    "valid values",
			wantErr: false,
			planPreview: PipedPlanPreview{
				WorkerNum:              5,
				CommandQueueBufferSize: 20,
				CommandCheckInterval:   Duration(5 * time.Second),
				CommandHandleTimeout:   Duration(10 * time.Minute),
			},
			wantPipedPlanPreview: PipedPlanPreview{
				WorkerNum:              5,
				CommandQueueBufferSize: 20,
				CommandCheckInterval:   Duration(5 * time.Second),
				CommandHandleTimeout:   Duration(10 * time.Minute),
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.planPreview.Validate()
			assert.Equal(t, tc.wantErr, err != nil)
			assert.Equal(t, tc.wantPipedPlanPreview, tc.planPreview)
		})
	}
}

func TestPipedEventWatcherValidate(t *testing.T) {
	testcases := []struct {
		name                  string
		eventWatcher          PipedEventWatcher
		wantErr               bool
		wantPipedEventWatcher PipedEventWatcher
	}{
		{
			name:    "missing repo id",
			wantErr: true,
			eventWatcher: PipedEventWatcher{
				GitRepos: []PipedEventWatcherGitRepo{
					{
						RepoID: "",
					},
				},
			},
			wantPipedEventWatcher: PipedEventWatcher{
				GitRepos: []PipedEventWatcherGitRepo{
					{
						RepoID: "",
					},
				},
			},
		},
		{
			name:    "duplicated repo exists",
			wantErr: true,
			eventWatcher: PipedEventWatcher{
				GitRepos: []PipedEventWatcherGitRepo{
					{
						RepoID: "foo",
					},
					{
						RepoID: "foo",
					},
				},
			},
			wantPipedEventWatcher: PipedEventWatcher{
				GitRepos: []PipedEventWatcherGitRepo{
					{
						RepoID: "foo",
					},
					{
						RepoID: "foo",
					},
				},
			},
		},
		{
			name:    "repos are unique",
			wantErr: false,
			eventWatcher: PipedEventWatcher{
				GitRepos: []PipedEventWatcherGitRepo{
					{
						RepoID: "foo",
					},
					{
						RepoID: "bar",
					},
				},
			},
			wantPipedEventWatcher: PipedEventWatcher{
				GitRepos: []PipedEventWatcherGitRepo{
					{
						RepoID: "foo",
					},
					{
						RepoID: "bar",
					},
				},
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.eventWatcher.Validate()
			assert.Equal(t, tc.wantErr, err != nil)
			assert.Equal(t, tc.wantPipedEventWatcher, tc.eventWatcher)
		})
	}
}

func TestPipedSpecValidatePlugins(t *testing.T) {
	testcases := []struct {
		name    string
		plugins []PipedPlugin
		wantErr string
	}{
		{
			name: "valid plugins",
			plugins: []PipedPlugin{
				{Name: "kubernetes", URL: "https://example.com/kubernetes", Port: 7001},
				{Name: "wait", URL: "file:///plugins/wait", Port: 7002},
			},
		},
		{
			name: "http url",
			plugins: []PipedPlugin{
				{Name: "wait", URL: "http://example.com/wait", Port: 7002},
			},
			wantErr: `invalid plugin "wait": only file, https and oci schemes are supported`,
		},
		{
			name: "missing port",
			plugins: []PipedPlugin{
				{Name: "wait", URL: "https://example.com/wait"},
			},
			wantErr: `invalid plugin "wait": port must be greater than 0`,
		},
		{
			name: "duplicated name",
			plugins: []PipedPlugin{
				{Name: "kubernetes", URL: "https://example.com/kubernetes", Port: 7001},
				{Name: "kubernetes", URL: "https://example.com/kubernetes", Port: 7002},
			},
			wantErr: `duplicated plugin name "kubernetes"`,
		},
		{
			name: "duplicated port",
			plugins: []PipedPlugin{
				{Name: "kubernetes", URL: "https://example.com/kubernetes", Port: 7001},
				{Name: "wait", URL: "https://example.com/wait", Port: 7001},
			},
			wantErr: "duplicated plugin port 7001",
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := &PipedSpec{
				ProjectID:    "project",
				PipedID:      "piped",
				PipedKeyData: "key",
				APIAddress:   "localhost:443",
				Plugins:      tc.plugins,
			}
			err := s.Validate()
			if tc.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tc.wantErr)
		})
	}
}

func TestPipedSlackNotificationValidate(t *testing.T) {
	testcases := []struct {
		name                 string
		notificationReceiver *NotificationReceiverSlack
		wantErr              bool
	}{
		{
			name: "both hook url and oauth token data is set",
			notificationReceiver: &NotificationReceiverSlack{
				HookURL:        "https://slack.com/dev",
				OAuthTokenData: "token",
				ChannelID:      "testid",
			},
			wantErr: true,
		},
		{
			name: "both hook url and oauth token file is set",
			notificationReceiver: &NotificationReceiverSlack{
				HookURL:        "https://slack.com/dev",
				OAuthTokenFile: "foo/bar",
				ChannelID:      "testid",
			},
			wantErr: true,
		},
		{
			name: "oauth token data is set, but channel id is empty",
			notificationReceiver: &NotificationReceiverSlack{
				OAuthTokenData: "token",
				ChannelID:      "",
			},
			wantErr: true,
		},
		{
			name: "oauth token file is set, but channel id is empty",
			notificationReceiver: &NotificationReceiverSlack{
				OAuthTokenFile: "foo/bar",
				ChannelID:      "",
			},
			wantErr: true,
		},
		{
			name: "both oauth token data and file are set",
			notificationReceiver: &NotificationReceiverSlack{
				OAuthTokenData: "token",
				OAuthTokenFile: "foo/bar",
				ChannelID:      "testid",
			},
			wantErr: true,
		},
		{
			name: "both oauth token and file are set",
			notificationReceiver: &NotificationReceiverSlack{
				OAuthToken:     "token",
				OAuthTokenFile: "foo/bar",
				ChannelID:      "testid",
			},
			wantErr: true,
		},
		{
			name: "both oauth token raw and base64 are set",
			notificationReceiver: &NotificationReceiverSlack{
				OAuthToken:     "token",
				OAuthTokenData: "foo/bar",
				ChannelID:      "testid",
			},
			wantErr: true,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.notificationReceiver.Validate()
			assert.Equal(t, tc.wantErr, err != nil)
		})
	}
}

func TestNotificationReceiverWebhook_LoadSignatureValue(t *testing.T) {
	testcase := []struct {
		name    string
		webhook *NotificationReceiverWebhook
		want    string
		wantErr bool
	}{
		{
			name: "set signatureValue",
			webhook: &NotificationReceiverWebhook{
				URL:            "https://example.com",
				SignatureValue: "foo",
			},
			want:    "foo",
			wantErr: false,
		},
		{
			name: "set signatureValueFile",
			webhook: &NotificationReceiverWebhook{
				URL:                "https://example.com",
				SignatureValueFile: "testdata/piped/notification-receiver-webhook",
			},
			want:    "foo",
			wantErr: false,
		},
		{
			name: "set both of them",
			webhook: &NotificationReceiverWebhook{
				URL:                "https://example.com",
				SignatureValue:     "foo",
				SignatureValueFile: "testdata/piped/notification-receiver-webhook",
			},
			want:    "",
			wantErr: true,
		},
	}
	for _, tc := range testcase {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.webhook.LoadSignatureValue()
			assert.Equal(t, tc.wantErr, err != nil)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestPipedConfigMask(t *testing.T) {
	testcase := []struct {
		name    string
		spec    *PipedSpec
		want    *PipedSpec
		wantErr bool
	}{
		{
			name: "mask",
			spec: &PipedSpec{
				ProjectID:             "foo",
				PipedID:               "foo",
				PipedKeyFile:          "foo",
				PipedKeyData:          "foo",
				Name:                  "foo",
				APIAddress:            "foo",
				WebAddress:            "foo",
				SyncInterval:          Duration(time.Minute),
				AppConfigSyncInterval: Duration(time.Minute),
				Git: PipedGit{
					Username:          "foo",
					Email:             "foo",
					SSHConfigFilePath: "foo",
					Host:              "foo",
					HostName:          "foo",
					SSHKeyFile:        "foo",
					SSHKeyData:        "foo",
					Password:          "foo",
				},
				Repositories: []PipedRepository{
					{
						RepoID: "foo",
						Remote: "foo",
						Branch: "foo",
					},
				},
				Notifications: Notifications{
					Routes: []NotificationRoute{
						{
							Name:         "foo",
							Receiver:     "foo",
							Events:       []string{"foo"},
							IgnoreEvents: []string{"foo"},
							Groups:       []string{"foo"},
							IgnoreGroups: []string{"foo"},
							Apps:         []string{"foo"},
							IgnoreApps:   []string{"foo"},
							Labels:       map[string]string{"foo": "foo"},
							IgnoreLabels: map[string]string{"foo": "foo"},
						},
					},
					Receivers: []NotificationReceiver{
						{
							Name: "foo",
							Slack: &NotificationReceiverSlack{
								HookURL:        "foo",
								OAuthTokenData: "foo",
								OAuthTokenFile: "foo/bar",
								ChannelID:      "testid",
							},
							Webhook: &NotificationReceiverWebhook{
								URL:                "foo",
								SignatureKey:       "foo",
								SignatureValue:     "foo",
								SignatureValueFile: "foo",
							},
						},
					},
				},
				SecretManagement: &SecretManagement{
					Type: "foo",
					KeyPair: &SecretManagementKeyPair{
						PrivateKeyFile: "foo",
						PrivateKeyData: "foo",
						PublicKeyFile:  "foo",
						PublicKeyData:  "foo",
					},
					GCPKMS: &SecretManagementGCPKMS{
						KeyName:                   "foo",
						DecryptServiceAccountFile: "foo",
						EncryptServiceAccountFile: "foo",
					},
				},
				EventWatcher: PipedEventWatcher{
					CheckInterval: Duration(time.Minute),
					GitRepos: []PipedEventWatcherGitRepo{
						{
							RepoID:        "foo",
							CommitMessage: "foo",
							Includes:      []string{"foo"},
							Excludes:      []string{"foo"},
						},
					},
				},
				AppSelector: map[string]string{
					"foo": "foo",
				},
			},
			want: &PipedSpec{
				ProjectID:             "foo",
				PipedID:               "foo",
				PipedKeyFile:          maskString,
				PipedKeyData:          maskString,
				Name:                  "foo",
				APIAddress:            "foo",
				WebAddress:            "foo",
				SyncInterval:          Duration(time.Minute),
				AppConfigSyncInterval: Duration(time.Minute),
				Git: PipedGit{
					Username:          "foo",
					Email:             "foo",
					SSHConfigFilePath: maskString,
					Host:              "foo",
					HostName:          "foo",
					SSHKeyFile:        maskString,
					SSHKeyData:        maskString,
					Password:          maskString,
				},
				Repositories: []PipedRepository{
					{
						RepoID: "foo",
						Remote: "foo",
						Branch: "foo",
					},
				},
				Notifications: Notifications{
					Routes: []NotificationRoute{
						{
							Name:         "foo",
							Receiver:     "foo",
							Events:       []string{"foo"},
							IgnoreEvents: []string{"foo"},
							Groups:       []string{"foo"},
							IgnoreGroups: []string{"foo"},
							Apps:         []string{"foo"},
							IgnoreApps:   []string{"foo"},
							Labels:       map[string]string{"foo": "foo"},
							IgnoreLabels: map[string]string{"foo": "foo"},
						},
					},
					Receivers: []NotificationReceiver{
						{
							Name: "foo",
							Slack: &NotificationReceiverSlack{
								HookURL:        maskString,
								ChannelID:      "testid",
								OAuthTokenData: maskString,
								OAuthTokenFile: "foo/bar",
							},
							Webhook: &NotificationReceiverWebhook{
								URL:                maskString,
								SignatureKey:       maskString,
								SignatureValue:     maskString,
								SignatureValueFile: maskString,
							},
						},
					},
				},
				SecretManagement: &SecretManagement{
					Type: "foo",
					KeyPair: &SecretManagementKeyPair{
						PrivateKeyFile: maskString,
						PrivateKeyData: maskString,
						PublicKeyFile:  "foo",
						PublicKeyData:  "foo",
					},
					GCPKMS: &SecretManagementGCPKMS{
						KeyName:                   "foo",
						DecryptServiceAccountFile: maskString,
						EncryptServiceAccountFile: maskString,
					},
				},
				EventWatcher: PipedEventWatcher{
					CheckInterval: Duration(time.Minute),
					GitRepos: []PipedEventWatcherGitRepo{
						{
							RepoID:        "foo",
							CommitMessage: "foo",
							Includes:      []string{"foo"},
							Excludes:      []string{"foo"},
						},
					},
				},
				AppSelector: map[string]string{
					"foo": "foo",
				},
			},
			wantErr: false,
		},
	}

	for _, tc := range testcase {
		t.Run(tc.name, func(t *testing.T) {
			tc.spec.Mask()
			assert.Equal(t, tc.want, tc.spec)
		})
	}
}

func TestPipedSpecClone(t *testing.T) {
	testcases := []struct {
		name          string
		originalSpec  *PipedSpec
		expectedSpec  *PipedSpec
		expectedError error
	}{
		{
			name: "clone success",
			originalSpec: &PipedSpec{
				ProjectID:             "test-project",
				PipedID:               "test-piped",
				PipedKeyFile:          "etc/piped/key",
				APIAddress:            "your-pipecd.domain",
				WebAddress:            "https://your-pipecd.domain",
				SyncInterval:          Duration(time.Minute),
				AppConfigSyncInterval: Duration(time.Minute),
				Git: PipedGit{
					Username:   "username",
					Email:      "username@email.com",
					SSHKeyFile: "/etc/piped-secret/ssh-key",
					Password:   "Password",
				},
				Repositories: []PipedRepository{
					{
						RepoID: "repo1",
						Remote: "git@github.com:org/repo1.git",
						Branch: "master",
					},
					{
						RepoID: "repo2",
						Remote: "git@github.com:org/repo2.git",
						Branch: "master",
					},
				},
				Notifications: Notifications{
					Routes: []NotificationRoute{
						{
							Name: "dev-slack",
							Labels: map[string]string{
								"env":  "dev",
								"team": "pipecd",
							},
							Receiver: "dev-slack-channel",
						},
						{
							Name: "prod-slack",
							Labels: map[string]string{
								"env": "dev",
							},
							Events:   []string{"DEPLOYMENT_TRIGGERED", "DEPLOYMENT_SUCCEEDED"},
							Receiver: "prod-slack-channel",
						},
						{
							Name:     "all-events-to-ci",
							Receiver: "ci-webhook",
						},
					},
					Receivers: []NotificationReceiver{
						{
							Name: "dev-slack-channel",
							Slack: &NotificationReceiverSlack{
								HookURL: "https://slack.com/dev",
							},
						},
						{
							Name: "prod-slack-channel",
							Slack: &NotificationReceiverSlack{
								HookURL: "https://slack.com/prod",
							},
						},
						{
							Name: "ci-webhook",
							Webhook: &NotificationReceiverWebhook{
								URL:            "https://pipecd.dev/dev-hook",
								SignatureKey:   "PipeCD-Signature",
								SignatureValue: "random-signature-string",
							},
						},
					},
				},
				SecretManagement: &SecretManagement{
					Type: model.SecretManagementTypeKeyPair,
					KeyPair: &SecretManagementKeyPair{
						PrivateKeyFile: "/etc/piped-secret/pair-private-key",
						PublicKeyFile:  "/etc/piped-secret/pair-public-key",
					},
				},
				EventWatcher: PipedEventWatcher{
					CheckInterval: Duration(10 * time.Minute),
					GitRepos: []PipedEventWatcherGitRepo{
						{
							RepoID:        "repo-1",
							CommitMessage: "Update values by Event watcher",
							Includes:      []string{"event-watcher-dev.yaml", "event-watcher-stg.yaml"},
						},
					},
				},
				PlanPreview: PipedPlanPreview{
					WorkerNum:              5,
					CommandQueueBufferSize: 20,
					CommandCheckInterval:   Duration(5 * time.Second),
					CommandHandleTimeout:   Duration(10 * time.Minute),
				},
			},
			expectedSpec: &PipedSpec{
				ProjectID:             "test-project",
				PipedID:               "test-piped",
				PipedKeyFile:          "etc/piped/key",
				APIAddress:            "your-pipecd.domain",
				WebAddress:            "https://your-pipecd.domain",
				SyncInterval:          Duration(time.Minute),
				AppConfigSyncInterval: Duration(time.Minute),
				Git: PipedGit{
					Username:   "username",
					Email:      "username@email.com",
					SSHKeyFile: "/etc/piped-secret/ssh-key",
					Password:   "Password",
				},
				Repositories: []PipedRepository{
					{
						RepoID: "repo1",
						Remote: "git@github.com:org/repo1.git",
						Branch: "master",
					},
					{
						RepoID: "repo2",
						Remote: "git@github.com:org/repo2.git",
						Branch: "master",
					},
				},
				Notifications: Notifications{
					Routes: []NotificationRoute{
						{
							Name: "dev-slack",
							Labels: map[string]string{
								"env":  "dev",
								"team": "pipecd",
							},
							Receiver: "dev-slack-channel",
						},
						{
							Name: "prod-slack",
							Labels: map[string]string{
								"env": "dev",
							},
							Events:   []string{"DEPLOYMENT_TRIGGERED", "DEPLOYMENT_SUCCEEDED"},
							Receiver: "prod-slack-channel",
						},
						{
							Name:     "all-events-to-ci",
							Receiver: "ci-webhook",
						},
					},
					Receivers: []NotificationReceiver{
						{
							Name: "dev-slack-channel",
							Slack: &NotificationReceiverSlack{
								HookURL: "https://slack.com/dev",
							},
						},
						{
							Name: "prod-slack-channel",
							Slack: &NotificationReceiverSlack{
								HookURL: "https://slack.com/prod",
							},
						},
						{
							Name: "ci-webhook",
							Webhook: &NotificationReceiverWebhook{
								URL:            "https://pipecd.dev/dev-hook",
								SignatureKey:   "PipeCD-Signature",
								SignatureValue: "random-signature-string",
							},
						},
					},
				},
				SecretManagement: &SecretManagement{
					Type: model.SecretManagementTypeKeyPair,
					KeyPair: &SecretManagementKeyPair{
						PrivateKeyFile: "/etc/piped-secret/pair-private-key",
						PublicKeyFile:  "/etc/piped-secret/pair-public-key",
					},
				},
				EventWatcher: PipedEventWatcher{
					CheckInterval: Duration(10 * time.Minute),
					GitRepos: []PipedEventWatcherGitRepo{
						{
							RepoID:        "repo-1",
							CommitMessage: "Update values by Event watcher",
							Includes:      []string{"event-watcher-dev.yaml", "event-watcher-stg.yaml"},
						},
					},
				},
				PlanPreview: PipedPlanPreview{
					WorkerNum:              5,
					CommandQueueBufferSize: 20,
					CommandCheckInterval:   Duration(5 * time.Second),
					CommandHandleTimeout:   Duration(10 * time.Minute),
				},
			},
			expectedError: nil,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			cloned, err := tc.originalSpec.Clone()
			require.Equal(t, tc.expectedError, err)
			if err == nil {
				assert.Equal(t, tc.expectedSpec, cloned)
			}
		})
	}
}

func TestPipeGitValidate(t *testing.T) {
	t.Parallel()
	testcases := []struct {
		name string
		git  PipedGit
		err  error
	}{
		{
			name: "Both SSH and Password are not valid",
			git: PipedGit{
				SSHKeyData: "sshkey1",
				Password:   "Password",
			},
			err: errors.New("cannot configure both sshKeyData or sshKeyFile and password authentication"),
		},
		{
			name: "Both SSH and Password is not valid",
			git: PipedGit{
				SSHKeyFile: "sshkeyfile",
				SSHKeyData: "sshkeydata",
				Password:   "Password",
			},
			err: errors.New("cannot configure both sshKeyData or sshKeyFile and password authentication"),
		},
		{
			name: "SSH key data is not empty",
			git: PipedGit{
				SSHKeyData: "sshkey2",
			},
			err: nil,
		},
		{
			name: "SSH key file is not empty",
			git: PipedGit{
				SSHKeyFile: "sshkey2",
			},
			err: nil,
		},
		{
			name: "Both SSH file and data is not empty",
			git: PipedGit{
				SSHKeyData: "sshkeydata",
				SSHKeyFile: "sshkeyfile",
			},
			err: errors.New("only either sshKeyFile or sshKeyData can be set"),
		},
		{
			name: "Password is valid",
			git: PipedGit{
				Username: "Username",
				Password: "Password",
			},
			err: nil,
		},
		{
			name: "Username is empty",
			git: PipedGit{
				Username: "",
				Password: "Password",
			},
			err: errors.New("both username and password must be set"),
		},
		{
			name: "Git config is empty",
			git:  PipedGit{},
			err:  nil,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.git.SSHKeyData, func(t *testing.T) {
			t.Parallel()
			err := tc.git.Validate()
			assert.Equal(t, tc.err, err)
		})
	}
}

func TestSecretManagementUnmarshalJSON(t *testing.T) {
	testcases := []struct {
		name      string
		data      string
		want      *SecretManagement
		wantError string
	}{
		{
			name:      "unsupported type",
			data:      `{"type":"UNKNOWN_TYPE","config":{}}`,
			wantError: "unsupported secret management type: UNKNOWN_TYPE",
		},
		{
			name: "key pair type",
			data: `{"type":"KEY_PAIR","config":{"privateKeyFile":"/tmp/private.pem","publicKeyFile":"/tmp/public.pem"}}`,
			want: &SecretManagement{
				Type: model.SecretManagementTypeKeyPair,
				KeyPair: &SecretManagementKeyPair{
					PrivateKeyFile: "/tmp/private.pem",
					PublicKeyFile:  "/tmp/public.pem",
				},
			},
		},
		{
			name: "gcp kms type",
			data: `{"type":"GCP_KMS","config":{"keyName":"projects/p/secret"}}`,
			want: &SecretManagement{
				Type: model.SecretManagementTypeGCPKMS,
				GCPKMS: &SecretManagementGCPKMS{
					KeyName: "projects/p/secret",
				},
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			var got SecretManagement
			err := json.Unmarshal([]byte(tc.data), &got)
			if tc.wantError != "" {
				assert.EqualError(t, err, tc.wantError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, &got)
		})
	}
}
