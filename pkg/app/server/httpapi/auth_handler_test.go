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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pipe-cd/pipecd/pkg/jwt"
)

func TestAuthHandlerFinishLogin(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		secureCookie bool
		wantSecure   bool
	}{
		{
			name:         "secure cookie",
			secureCookie: true,
			wantSecure:   true,
		},
		{
			name:         "insecure cookie",
			secureCookie: false,
			wantSecure:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := &authHandler{secureCookie: tt.secureCookie}
			w := httptest.NewRecorder()

			r := httptest.NewRequest(http.MethodGet, callbackPath, nil)
			h.finishLogin(w, r, "signed-token")

			cookies := w.Result().Cookies()
			require.Len(t, cookies, 2)
			assert.Equal(t, jwt.SignedTokenKey, cookies[0].Name)
			assert.Equal(t, "signed-token", cookies[0].Value)
			assert.Equal(t, tt.wantSecure, cookies[0].Secure)
			assert.True(t, cookies[0].HttpOnly)
			assert.Equal(t, rootPath, cookies[0].Path)

			// The state cookie is cleared on the same response and must follow the same setting.
			assert.Equal(t, stateCookieKey, cookies[1].Name)
			assert.Equal(t, tt.wantSecure, cookies[1].Secure)
			assert.Equal(t, http.StatusFound, w.Code)
			assert.Equal(t, rootPath, w.Header().Get("Location"))

			// A browser only sends the cookie back over plain HTTP when Secure is absent.
			headers := w.Header().Values("Set-Cookie")
			require.Len(t, headers, 2)
			assert.Equal(t, tt.wantSecure, strings.Contains(headers[0], "; Secure"))
			assert.Equal(t, tt.wantSecure, strings.Contains(headers[1], "; Secure"))
		})
	}
}
