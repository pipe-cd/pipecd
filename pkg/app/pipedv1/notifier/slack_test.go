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
	"sync"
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

func Test_mergeMentions(t *testing.T) {
	t.Parallel()

	assert.Nil(t, mergeMentions(nil, nil))

	base := make([]string, 1, 4)
	base[0] = "u1"
	extra := []string{"u2", "u3"}

	got := mergeMentions(base, extra)
	assert.Equal(t, []string{"u1", "u2", "u3"}, got)
	assert.Equal(t, []string{"u1"}, base)

	// Mutating the merged slice must not affect base or extra.
	got[1] = "changed"
	assert.Equal(t, "u2", extra[0])
}

func Test_buildSlackMessageMentionsIsolation(t *testing.T) {
	t.Parallel()

	deployment := &model.Deployment{
		Id:              "deploy-12345678",
		ApplicationId:   "app-1",
		ApplicationName: "demo-app",
		ProjectId:       "proj-1",
		Trigger: &model.DeploymentTrigger{
			Commander: "alice",
		},
	}
	app := &model.Application{
		Id:        "app-1",
		Name:      "demo-app",
		ProjectId: "proj-1",
		GitPath: &model.ApplicationGitPath{
			Repo: &model.ApplicationGitRepository{
				Remote: "https://github.com/pipe-cd/pipecd.git",
			},
		},
	}

	makeMentions := func(v string) []string {
		s := make([]string, 1, 8)
		s[0] = v
		return s
	}

	type testCase struct {
		name        string
		eventType   model.NotificationEventType
		newMetadata func() (any, func() ([]string, []string))
	}

	cases := []testCase{
		{
			name:      "deployment triggered",
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_TRIGGERED,
			newMetadata: func() (any, func() ([]string, []string)) {
				md := &model.NotificationEventDeploymentTriggered{
					Deployment:        deployment,
					MentionedAccounts: makeMentions("event-user"),
					MentionedGroups:   makeMentions("event-group"),
				}
				return md, func() ([]string, []string) { return md.MentionedAccounts, md.MentionedGroups }
			},
		},
		{
			name:      "deployment planned",
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_PLANNED,
			newMetadata: func() (any, func() ([]string, []string)) {
				md := &model.NotificationEventDeploymentPlanned{
					Deployment:        deployment,
					Summary:           "planned",
					MentionedAccounts: makeMentions("event-user"),
					MentionedGroups:   makeMentions("event-group"),
				}
				return md, func() ([]string, []string) { return md.MentionedAccounts, md.MentionedGroups }
			},
		},
		{
			name:      "deployment started",
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_STARTED,
			newMetadata: func() (any, func() ([]string, []string)) {
				md := &model.NotificationEventDeploymentStarted{
					Deployment:        deployment,
					MentionedAccounts: makeMentions("event-user"),
					MentionedGroups:   makeMentions("event-group"),
				}
				return md, func() ([]string, []string) { return md.MentionedAccounts, md.MentionedGroups }
			},
		},
		{
			name:      "deployment wait approval",
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_WAIT_APPROVAL,
			newMetadata: func() (any, func() ([]string, []string)) {
				md := &model.NotificationEventDeploymentWaitApproval{
					Deployment:        deployment,
					MentionedAccounts: makeMentions("event-user"),
					MentionedGroups:   makeMentions("event-group"),
				}
				return md, func() ([]string, []string) { return md.MentionedAccounts, md.MentionedGroups }
			},
		},
		{
			name:      "deployment approved",
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_APPROVED,
			newMetadata: func() (any, func() ([]string, []string)) {
				md := &model.NotificationEventDeploymentApproved{
					Deployment:        deployment,
					Approver:          "bob",
					MentionedAccounts: makeMentions("event-user"),
					MentionedGroups:   makeMentions("event-group"),
				}
				return md, func() ([]string, []string) { return md.MentionedAccounts, md.MentionedGroups }
			},
		},
		{
			name:      "deployment succeeded",
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_SUCCEEDED,
			newMetadata: func() (any, func() ([]string, []string)) {
				md := &model.NotificationEventDeploymentSucceeded{
					Deployment:        deployment,
					MentionedAccounts: makeMentions("event-user"),
					MentionedGroups:   makeMentions("event-group"),
				}
				return md, func() ([]string, []string) { return md.MentionedAccounts, md.MentionedGroups }
			},
		},
		{
			name:      "deployment failed",
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_FAILED,
			newMetadata: func() (any, func() ([]string, []string)) {
				md := &model.NotificationEventDeploymentFailed{
					Deployment:        deployment,
					Reason:            "failed",
					MentionedAccounts: makeMentions("event-user"),
					MentionedGroups:   makeMentions("event-group"),
				}
				return md, func() ([]string, []string) { return md.MentionedAccounts, md.MentionedGroups }
			},
		},
		{
			name:      "deployment cancelled",
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_CANCELLED,
			newMetadata: func() (any, func() ([]string, []string)) {
				md := &model.NotificationEventDeploymentCancelled{
					Deployment:        deployment,
					Commander:         "alice",
					MentionedAccounts: makeMentions("event-user"),
					MentionedGroups:   makeMentions("event-group"),
				}
				return md, func() ([]string, []string) { return md.MentionedAccounts, md.MentionedGroups }
			},
		},
		{
			name:      "deployment trigger failed",
			eventType: model.NotificationEventType_EVENT_DEPLOYMENT_TRIGGER_FAILED,
			newMetadata: func() (any, func() ([]string, []string)) {
				md := &model.NotificationEventDeploymentTriggerFailed{
					Application:       app,
					CommitHash:        "0123456789abcdef",
					CommitMessage:     "trigger commit",
					Reason:            "trigger failed",
					MentionedAccounts: makeMentions("event-user"),
					MentionedGroups:   makeMentions("event-group"),
				}
				return md, func() ([]string, []string) { return md.MentionedAccounts, md.MentionedGroups }
			},
		},
	}

	s1, err := newSlackSender(
		"route-1",
		config.NotificationReceiverSlack{
			MentionedAccounts: []string{"route1-user"},
			MentionedGroups:   []string{"route1-group"},
		},
		"https://pipecd.example.com",
		zap.NewNop(),
	)
	require.NoError(t, err)

	s2, err := newSlackSender(
		"route-2",
		config.NotificationReceiverSlack{
			MentionedAccounts: []string{"route2-user"},
			MentionedGroups:   []string{"route2-group"},
		},
		"https://pipecd.example.com",
		zap.NewNop(),
	)
	require.NoError(t, err)

	findField := func(msg slackMessage, title string) string {
		for _, f := range msg.Attachments[0].Fields {
			if f.Title == title {
				return f.Value
			}
		}
		return ""
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			md, getMentions := tc.newMetadata()
			event := model.NotificationEvent{
				Type:     tc.eventType,
				Metadata: md,
			}

			var (
				msg1, msg2 slackMessage
				ok1, ok2   bool
				wg         sync.WaitGroup
			)
			wg.Add(2)
			go func() {
				defer wg.Done()
				msg1, ok1 = s1.buildSlackMessage(event, s1.webURL)
			}()
			go func() {
				defer wg.Done()
				msg2, ok2 = s2.buildSlackMessage(event, s2.webURL)
			}()
			wg.Wait()

			require.True(t, ok1)
			require.True(t, ok2)

			accounts, groups := getMentions()
			assert.Equal(t, []string{"event-user"}, accounts)
			assert.Equal(t, []string{"event-group"}, groups)

			assert.Equal(t, "<@event-user> <@route1-user>", findField(msg1, "Mention To Users"))
			assert.Equal(t, "<!subteam^event-group> <!subteam^route1-group>", findField(msg1, "Mention To Groups"))

			assert.Equal(t, "<@event-user> <@route2-user>", findField(msg2, "Mention To Users"))
			assert.Equal(t, "<!subteam^event-group> <!subteam^route2-group>", findField(msg2, "Mention To Groups"))
		})
	}
}
