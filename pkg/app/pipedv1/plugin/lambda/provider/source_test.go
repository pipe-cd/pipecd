// Copyright 2026 The PipeCD Authors.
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

package provider

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrepareZipFromSource(t *testing.T) {
	t.Parallel()

	fakeClone := func(_ context.Context, _, _, dst string) error {
		srcDir := filepath.Join(dst, "fn")
		if err := os.MkdirAll(srcDir, 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(srcDir, "index.py"), []byte("def handler(event, ctx):\n    return 'ok'\n"), 0o644)
	}

	r, err := prepareZipFromSource(context.Background(), SourceCode{
		Git:  "https://github.com/pipe-cd/examples.git",
		Ref:  "v1.0.0",
		Path: "fn",
	}, fakeClone)
	require.NoError(t, err)

	data, err := io.ReadAll(r)
	require.NoError(t, err)

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)

	names := make([]string, 0, len(zr.File))
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	assert.Contains(t, names, "fn/")
	assert.Contains(t, names, "fn/index.py")
}

func TestPrepareZipFromSource_RejectsPathTraversal(t *testing.T) {
	t.Parallel()

	noopClone := func(_ context.Context, _, _, _ string) error { return nil }
	_, err := prepareZipFromSource(context.Background(), SourceCode{
		Git:  "https://github.com/pipe-cd/examples.git",
		Ref:  "main",
		Path: "../outside",
	}, noopClone)
	require.Error(t, err)
}
