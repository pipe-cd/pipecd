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

package git

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	configv1 "github.com/pipe-cd/pipecd/pkg/configv1"
)

func TestGenerateSSHConfig(t *testing.T) {
	testcases := []struct {
		name        string
		cfg         configv1.PipedGit
		expected    string
		expectedErr error
	}{
		{
			name: "default",
			cfg: configv1.PipedGit{
				SSHKeyFile: "/tmp/piped-secret/ssh-key",
			},
			expected: `
Host github.com
    Hostname github.com
    User git
    IdentityFile /etc/piped-secret/ssh-key
    UserKnownHostsFile /dev/null
    StrictHostKeyChecking no
`,
			expectedErr: nil,
		},
		{
			name: "host is configured",
			cfg: configv1.PipedGit{
				Host:       "gitlab.com",
				SSHKeyFile: "/tmp/piped-secret/ssh-key",
			},
			expected: `
Host gitlab.com
    Hostname gitlab.com
    User git
    IdentityFile /etc/piped-secret/ssh-key
    UserKnownHostsFile /dev/null
    StrictHostKeyChecking no
`,
			expectedErr: nil,
		},
		{
			name: "host and hostname are configured",
			cfg: configv1.PipedGit{
				Host:       "gitlab.com",
				HostName:   "gitlab.com",
				SSHKeyFile: "/tmp/piped-secret/ssh-key",
			},
			expected: `
Host gitlab.com
    Hostname gitlab.com
    User git
    IdentityFile /etc/piped-secret/ssh-key
    UserKnownHostsFile /dev/null
    StrictHostKeyChecking no
`,
			expectedErr: nil,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			sshKeyFile := "/etc/piped-secret/ssh-key"
			got, err := generateSSHConfig(tc.cfg, sshKeyFile)
			assert.Equal(t, tc.expected, got)
			assert.Equal(t, tc.expectedErr, err)
		})
	}
}

func TestAddSSHConfig(t *testing.T) {
	t.Parallel()

	const keyContent = "fake-ssh-private-key"

	t.Run("writes key and config and closes key file", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		keySrc := filepath.Join(dir, "id_rsa")
		require.NoError(t, os.WriteFile(keySrc, []byte(keyContent), 0600))
		cfgPath := filepath.Join(dir, "config")

		keyPath, err := AddSSHConfig(configv1.PipedGit{
			SSHKeyFile:        keySrc,
			SSHConfigFilePath: cfgPath,
		})
		require.NoError(t, err)

		gotKey, err := os.ReadFile(keyPath)
		require.NoError(t, err)
		assert.Equal(t, keyContent, string(gotKey))

		gotCfg, err := os.ReadFile(cfgPath)
		require.NoError(t, err)
		assert.Contains(t, string(gotCfg), "IdentityFile "+keyPath)

		require.NoError(t, os.Remove(keyPath))
	})

	t.Run("cleans up temp key file when config path fails to open", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		keySrc := filepath.Join(dir, "id_rsa")
		require.NoError(t, os.WriteFile(keySrc, []byte(keyContent), 0600))
		cfgDir := filepath.Join(dir, "config-is-a-dir")
		require.NoError(t, os.Mkdir(cfgDir, 0700))

		keyPath, err := AddSSHConfig(configv1.PipedGit{
			SSHKeyFile:        keySrc,
			SSHConfigFilePath: cfgDir,
		})
		require.Error(t, err)
		assert.Empty(t, keyPath)

		matches, globErr := filepath.Glob(filepath.Join(dir, "piped-ssh-key-*"))
		require.NoError(t, globErr)
		assert.Empty(t, matches)
	})
}
