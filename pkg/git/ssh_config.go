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
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"text/template"

	configv1 "github.com/pipe-cd/pipecd/pkg/configv1"
)

const (
	defaultHost = "github.com"

	sshConfigTemplate = `
Host {{ .Host }}
    Hostname {{ .HostName }}
    User git
    IdentityFile {{ .IdentityFile }}
    UserKnownHostsFile /dev/null
    StrictHostKeyChecking no
`
)

var (
	sshConfigTmpl = template.Must(template.New("ssh-config").Parse(sshConfigTemplate))
)

type sshConfig struct {
	Host         string
	HostName     string
	IdentityFile string
}

func AddSSHConfig(cfg configv1.PipedGit) (string, error) {
	cfgPath := cfg.SSHConfigFilePath
	if cfgPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to detect the current user's home directory: %w", err)
		}
		cfgPath = path.Join(home, ".ssh", "config")
	}
	sshDir := filepath.Dir(cfgPath)

	if err := os.MkdirAll(sshDir, 0700); err != nil {
		return "", fmt.Errorf("failed to create a directory %s: %v", sshDir, err)
	}

	sshKey, err := cfg.LoadSSHKey()
	if err != nil {
		return "", err
	}

	sshKeyFile, err := os.CreateTemp(sshDir, "piped-ssh-key-*")
	if err != nil {
		return "", err
	}
	sshKeyPath := sshKeyFile.Name()
	needCleanUp := false
	defer func() {
		if needCleanUp {
			os.Remove(sshKeyPath)
		}
	}()

	if _, err := sshKeyFile.Write(sshKey); err != nil {
		_ = sshKeyFile.Close()
		needCleanUp = true
		return "", err
	}
	if err := sshKeyFile.Close(); err != nil {
		needCleanUp = true
		return "", err
	}

	configData, err := generateSSHConfig(cfg, sshKeyPath)
	if err != nil {
		needCleanUp = true
		return "", err
	}

	f, err := os.OpenFile(cfgPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		needCleanUp = true
		return "", fmt.Errorf("could not create/append to %s: %v", cfgPath, err)
	}

	if _, err := f.Write([]byte(configData)); err != nil {
		_ = f.Close()
		needCleanUp = true
		return "", fmt.Errorf("failed to write sshConfig to %s: %v", cfgPath, err)
	}
	if err := f.Close(); err != nil {
		needCleanUp = true
		return "", fmt.Errorf("failed to close %s: %v", cfgPath, err)
	}

	return sshKeyPath, nil
}

func generateSSHConfig(cfg configv1.PipedGit, sshKeyFile string) (string, error) {
	var (
		buffer bytes.Buffer
		data   = sshConfig{
			Host:         defaultHost,
			IdentityFile: sshKeyFile,
		}
	)

	if cfg.Host != "" {
		data.Host = cfg.Host
	}
	if cfg.HostName != "" {
		data.HostName = cfg.HostName
	} else {
		data.HostName = data.Host
	}

	if err := sshConfigTmpl.Execute(&buffer, data); err != nil {
		return "", err
	}
	return buffer.String(), nil
}
