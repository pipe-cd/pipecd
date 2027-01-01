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

package notifier

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	config "github.com/pipe-cd/pipecd/pkg/configv1"
	"github.com/pipe-cd/pipecd/pkg/model"
)

func Test_getAccountsAsString(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		accounts []string
		want     string
	}{
		{
			name:     "empty",
			accounts: []string{},
			want:     "",
		},
		{
			name:     "single",
			accounts: []string{"foo"},
			want:     "<@foo>",
		},
		{
			name:     "multiple",
			accounts: []string{"foo", "bar"},
			want:     "<@foo> <@bar>",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := getAccountsAsString(tt.accounts)
			if got != tt.want {
				t.Errorf("getAccountsAsString(): got %s, want %s", got, tt.want)
			}
		})
	}
}

func Test_getGroupsAsString(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		groups []string
		want   string
	}{
		{
			name:   "empty",
			groups: []string{},
			want:   "",
		},
		{
			name:   "single",
			groups: []string{"foo"},
			want:   "<!subteam^foo>",
		},
		{
			name:   "with correct format <!subteam^foo>",
			groups: []string{"<!subteam^foo>"},
			want:   "<!subteam^foo>",
		},
		{
			name:   "multiple",
			groups: []string{"foo", "bar"},
			want:   "<!subteam^foo> <!subteam^bar>",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := getGroupsAsString(tt.groups)
			if got != tt.want {
				t.Errorf("getGroupsAsString(): got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestBuildSlackMessageMentions(t *testing.T) {
	t.Parallel()

	deployment := &model.Deployment{Id: "deployment-id", ApplicationName: "app", Trigger: &model.DeploymentTrigger{Commander: "commander"}}
	application := &model.Application{
		Id:      "app-id",
		Name:    "app",
		GitPath: &model.ApplicationGitPath{Repo: &model.ApplicationGitRepository{Remote: "git@github.com:org/repo.git"}},
	}
	// The accounts and groups which are configured in the application configuration.
	accounts, groups := []string{"app-user"}, []string{"app-group"}

	type mentions interface {
		GetMentionedAccounts() []string
		GetMentionedGroups() []string
	}
	tests := []struct {
		eventType model.NotificationEventType
		metadata  mentions
	}{
		{
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_TRIGGERED,
			metadata:  &model.NotificationEventDeploymentTriggered{Deployment: deployment, MentionedAccounts: accounts, MentionedGroups: groups},
		},
		{
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_PLANNED,
			metadata:  &model.NotificationEventDeploymentPlanned{Deployment: deployment, MentionedAccounts: accounts, MentionedGroups: groups},
		},
		{
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_STARTED,
			metadata:  &model.NotificationEventDeploymentStarted{Deployment: deployment, MentionedAccounts: accounts, MentionedGroups: groups},
		},
		{
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_WAIT_APPROVAL,
			metadata:  &model.NotificationEventDeploymentWaitApproval{Deployment: deployment, MentionedAccounts: accounts, MentionedGroups: groups},
		},
		{
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_APPROVED,
			metadata:  &model.NotificationEventDeploymentApproved{Deployment: deployment, MentionedAccounts: accounts, MentionedGroups: groups},
		},
		{
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_SUCCEEDED,
			metadata:  &model.NotificationEventDeploymentSucceeded{Deployment: deployment, MentionedAccounts: accounts, MentionedGroups: groups},
		},
		{
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_FAILED,
			metadata:  &model.NotificationEventDeploymentFailed{Deployment: deployment, MentionedAccounts: accounts, MentionedGroups: groups},
		},
		{
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_CANCELLED,
			metadata:  &model.NotificationEventDeploymentCancelled{Deployment: deployment, MentionedAccounts: accounts, MentionedGroups: groups},
		},
		{
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_TRIGGER_FAILED,
			metadata:  &model.NotificationEventDeploymentTriggerFailed{Application: application, MentionedAccounts: accounts, MentionedGroups: groups},
		},
	}
	for _, tt := range tests {
		t.Run(tt.eventType.String(), func(t *testing.T) {
			t.Parallel()

			// The notifier gives the same event to every receiver.
			event := model.NotificationEvent{Type: tt.eventType, Metadata: tt.metadata}
			for _, receiver := range []string{"dev", "prod"} {
				sender, err := newSlackSender(receiver, config.NotificationReceiverSlack{
					HookURL:           "https://slack.example.com/" + receiver,
					MentionedAccounts: []string{receiver + "-user"},
					MentionedGroups:   []string{receiver + "-group"},
				}, "https://pipecd.example.com", zap.NewNop())
				require.NoError(t, err)

				msg, ok := sender.buildSlackMessage(event, "https://pipecd.example.com")
				require.True(t, ok)
				require.Len(t, msg.Attachments, 1)
				assert.Contains(t, msg.Attachments[0].Fields, slackField{"Mention To Users", "<@app-user> <@" + receiver + "-user>", true})
				assert.Contains(t, msg.Attachments[0].Fields, slackField{"Mention To Groups", "<!subteam^app-group> <!subteam^" + receiver + "-group>", true})
			}

			assert.Equal(t, []string{"app-user"}, tt.metadata.GetMentionedAccounts())
			assert.Equal(t, []string{"app-group"}, tt.metadata.GetMentionedGroups())
		})
	}
}
