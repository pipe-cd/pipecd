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

package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"github.com/pipe-cd/pipecd/pkg/config"
	"github.com/pipe-cd/pipecd/pkg/jwt"
)

// fixedSigner returns a fixed token so a test can inspect the cookie.
type fixedSigner struct{}

func (fixedSigner) Sign(claims *jwt.Claims) (string, error) { return "signed-token", nil }

func TestHandleStaticAdminLoginTokenCookieFollowsInsecureCookieFlag(t *testing.T) {
	t.Parallel()

	const (
		projectID = "project-id"
		username  = "admin"
		password  = "a-password"
	)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	require.NoError(t, err)

	tests := []struct {
		name         string
		secureCookie bool
		wantSecure   bool
	}{
		{
			name:         "secure cookie by default",
			secureCookie: true,
			wantSecure:   true,
		},
		{
			name:         "insecure cookie with --insecure-cookie",
			secureCookie: false,
			wantSecure:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := &authHandler{
				signer:   fixedSigner{},
				stateKey: "state-key",
				projectsInConfig: map[string]config.ControlPlaneProject{
					projectID: {
						StaticAdmin: config.ProjectStaticUser{
							Username:     username,
							PasswordHash: string(hash),
						},
					},
				},
				secureCookie: tt.secureCookie,
				logger:       zap.NewNop(),
			}

			form := url.Values{
				projectFormKey:  {projectID},
				usernameFormKey: {username},
				passwordFormKey: {password},
			}
			r := httptest.NewRequest(http.MethodPost, staticLoginPath, strings.NewReader(form.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()

			h.handleStaticAdminLogin(w, r)

			require.Equal(t, http.StatusFound, w.Code)
			assert.Equal(t, rootPath, w.Header().Get("Location"))

			cookies := w.Result().Cookies()
			require.Len(t, cookies, 1)
			token := cookies[0]
			assert.Equal(t, jwt.SignedTokenKey, token.Name)
			assert.Equal(t, "signed-token", token.Value)
			assert.Equal(t, rootPath, token.Path)
			assert.True(t, token.HttpOnly)
			assert.Equal(t, tt.wantSecure, token.Secure)

			// The header is what the browser acts on, so check it as well as the parsed cookie.
			headers := w.Header().Values("Set-Cookie")
			require.Len(t, headers, 1)
			assert.Equal(t, tt.wantSecure, strings.Contains(headers[0], "; Secure"))
		})
	}

	t.Run("wrong password", func(t *testing.T) {
		t.Parallel()

		h := &authHandler{
			signer:   fixedSigner{},
			stateKey: "state-key",
			projectsInConfig: map[string]config.ControlPlaneProject{
				projectID: {
					StaticAdmin: config.ProjectStaticUser{
						Username:     username,
						PasswordHash: string(hash),
					},
				},
			},
			logger: zap.NewNop(),
		}

		form := url.Values{
			projectFormKey:  {projectID},
			usernameFormKey: {username},
			passwordFormKey: {"wrong-password"},
		}
		r := httptest.NewRequest(http.MethodPost, staticLoginPath, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		h.handleStaticAdminLogin(w, r)

		require.Equal(t, http.StatusSeeOther, w.Code)
		cookies := w.Result().Cookies()
		require.Len(t, cookies, 1)
		assert.Equal(t, errorCookieKey, cookies[0].Name)
	})
}

func TestMakeTokenCookieSecureFollowsHandler(t *testing.T) {
	t.Parallel()

	assert.True(t, (&authHandler{secureCookie: true}).makeTokenCookie("token").Secure)
	assert.False(t, (&authHandler{secureCookie: false}).makeTokenCookie("token").Secure)

	c := (&authHandler{secureCookie: true}).makeTokenCookie("token")
	assert.Equal(t, defaultTokenCookieMaxAge, c.MaxAge)
	assert.Equal(t, http.SameSiteStrictMode, c.SameSite)
}
