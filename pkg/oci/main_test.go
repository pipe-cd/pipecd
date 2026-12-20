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

package oci

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/ory/dockertest/v3"
	"github.com/ory/dockertest/v3/docker"
)

const (
	env        = "OCI_REGISTRY_HOST"
	port       = "5000"
	repository = "registry"
	tag        = "3.0.0"
)

var dockerSkipReason string

func isDockerUnavailable(err error) bool {
	return errors.Is(err, os.ErrNotExist) ||
		errors.Is(err, docker.ErrConnectionRefused) ||
		errors.Is(err, syscall.ECONNREFUSED)
}

func TestMain(m *testing.M) {
	pool, err := dockertest.NewPool("")
	if err != nil {
		log.Fatalf("Failed to create Docker client: %s", err)
	}

	if err := pool.Client.Ping(); err != nil {
		if isDockerUnavailable(err) {
			if os.Getenv("CI") == "true" {
				log.Fatalf("Docker is required in CI but is unavailable: %s", err)
			}
			dockerSkipReason = fmt.Sprintf("Docker is unavailable; skipping pkg/oci registry tests: %s", err)
			log.Print(dockerSkipReason)
			os.Exit(m.Run())
		}
		log.Fatalf("Failed to check Docker availability: %s", err)
	}

	wd, err := os.Getwd()
	if err != nil {
		log.Fatalf("Failed to get working directory: %s", err)
	}

	opts := &dockertest.RunOptions{
		Repository: repository,
		Tag:        tag,
		Env: []string{
			"REGISTRY_AUTH=htpasswd",
			"REGISTRY_AUTH_HTPASSWD_REALM=Registry Realm",
			"REGISTRY_AUTH_HTPASSWD_PATH=/auth/htpasswd",
		},
		Mounts: []string{
			filepath.Join(wd, "testdata", "auth") + ":/auth",
		},
	}
	hcOpts := func(config *docker.HostConfig) {
		config.AutoRemove = true
		config.RestartPolicy = docker.RestartPolicy{
			Name: "no",
		}
	}
	res, err := pool.RunWithOptions(opts, hcOpts)
	if err != nil {
		log.Fatalf("Failed to start resource: %s", err)
	}

	portID := fmt.Sprintf("%s/tcp", port)
	host := fmt.Sprintf("localhost:%s", res.GetPort(portID))
	os.Setenv(env, host)

	log.Printf("Waiting for registry to be ready: %s", host)
	time.Sleep(1 * time.Second)

	code := m.Run()

	if err := res.Close(); err != nil {
		log.Fatalf("Failed to purge resource: %s", err)
	}

	os.Exit(code)
}

func TestIsDockerUnavailable(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil error",
			err:  nil,
			want: false,
		},
		{
			name: "missing socket",
			err:  os.ErrNotExist,
			want: true,
		},
		{
			name: "wrapped enoent",
			err:  fmt.Errorf("dial unix /var/run/docker.sock: %w", syscall.ENOENT),
			want: true,
		},
		{
			name: "dockertest connection refused",
			err:  docker.ErrConnectionRefused,
			want: true,
		},
		{
			name: "wrapped syscall connection refused",
			err:  fmt.Errorf("dial tcp 127.0.0.1:2375: %w", syscall.ECONNREFUSED),
			want: true,
		},
		{
			name: "unexpected server error",
			err:  errors.New("API error (500): internal server error"),
			want: false,
		},
		{
			name: "invalid error",
			err:  os.ErrInvalid,
			want: false,
		},
		{
			name: "permission denied not masked",
			err:  os.ErrPermission,
			want: false,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := isDockerUnavailable(tc.err); got != tc.want {
				t.Errorf("isDockerUnavailable(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
