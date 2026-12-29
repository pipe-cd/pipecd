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
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	slackgo "github.com/slack-go/slack"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	config "github.com/pipe-cd/pipecd/pkg/configv1"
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

func TestNewSlackSenderOAuthToken(t *testing.T) {
	t.Parallel()

	const expectedToken = "xoxb-test-token"
	dir := t.TempDir()

	tokenFileLF := filepath.Join(dir, "token-lf")
	require.NoError(t, os.WriteFile(tokenFileLF, []byte(expectedToken+"\n"), 0o600))
	tokenFileCRLF := filepath.Join(dir, "token-crlf")
	require.NoError(t, os.WriteFile(tokenFileCRLF, []byte(expectedToken+"\r\n"), 0o600))
	tokenFileSpaces := filepath.Join(dir, "token-spaces")
	require.NoError(t, os.WriteFile(tokenFileSpaces, []byte("  "+expectedToken+"\n\n"), 0o600))

	tests := []struct {
		name    string
		cfg     config.NotificationReceiverSlack
		wantErr bool
	}{
		{
			name: "oauthToken",
			cfg: config.NotificationReceiverSlack{
				ChannelID:  "C12345",
				OAuthToken: expectedToken,
			},
		},
		{
			name: "oauthTokenData without newline",
			cfg: config.NotificationReceiverSlack{
				ChannelID:      "C12345",
				OAuthTokenData: base64.StdEncoding.EncodeToString([]byte(expectedToken)),
			},
		},
		{
			name: "oauthTokenData with trailing LF",
			cfg: config.NotificationReceiverSlack{
				ChannelID:      "C12345",
				OAuthTokenData: base64.StdEncoding.EncodeToString([]byte(expectedToken + "\n")),
			},
		},
		{
			name: "oauthTokenData with trailing CRLF",
			cfg: config.NotificationReceiverSlack{
				ChannelID:      "C12345",
				OAuthTokenData: base64.StdEncoding.EncodeToString([]byte(expectedToken + "\r\n")),
			},
		},
		{
			name: "oauthTokenFile with trailing LF",
			cfg: config.NotificationReceiverSlack{
				ChannelID:      "C12345",
				OAuthTokenFile: tokenFileLF,
			},
		},
		{
			name: "oauthTokenFile with trailing CRLF",
			cfg: config.NotificationReceiverSlack{
				ChannelID:      "C12345",
				OAuthTokenFile: tokenFileCRLF,
			},
		},
		{
			name: "oauthTokenFile with surrounding whitespace",
			cfg: config.NotificationReceiverSlack{
				ChannelID:      "C12345",
				OAuthTokenFile: tokenFileSpaces,
			},
		},
		{
			name: "invalid oauthTokenData",
			cfg: config.NotificationReceiverSlack{
				ChannelID:      "C12345",
				OAuthTokenData: "not-base64!",
			},
			wantErr: true,
		},
		{
			name: "missing oauthTokenFile",
			cfg: config.NotificationReceiverSlack{
				ChannelID:      "C12345",
				OAuthTokenFile: filepath.Join(dir, "missing"),
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sender, err := newSlackSender("test", tt.cfg, "", zap.NewNop())
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)

			type received struct {
				path    string
				token   string
				channel string
			}
			ch := make(chan received, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = r.ParseForm()
				token := r.FormValue("token")
				ch <- received{
					path:    r.URL.Path,
					token:   token,
					channel: r.FormValue("channel"),
				}
				w.Header().Set("Content-Type", "application/json")
				if token != expectedToken {
					_ = json.NewEncoder(w).Encode(map[string]any{
						"ok":    false,
						"error": "invalid_auth",
					})
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"ok":      true,
					"channel": r.FormValue("channel"),
					"ts":      "123456.789",
				})
			}))
			defer server.Close()

			slackgo.OptionAPIURL(server.URL + "/")(sender.slackClient)

			err = sender.sendMessageViaAPI(context.Background(), slackMessage{
				Username: slackUsername,
			})
			got := <-ch
			assert.Equal(t, "/chat.postMessage", got.path)
			assert.Equal(t, "C12345", got.channel)
			assert.Equal(t, expectedToken, got.token)
			assert.NoError(t, err)
		})
	}
}
