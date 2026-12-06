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
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// gitRunner clones a repository into dst and checks out ref.
type gitRunner func(ctx context.Context, repoURL, ref, dst string) error

func defaultGitRunner(ctx context.Context, repoURL, ref, dst string) error {
	if out, err := exec.CommandContext(ctx, "git", "clone", "--no-checkout", repoURL, dst).CombinedOutput(); err != nil {
		return fmt.Errorf("git clone %s failed: %w (%s)", repoURL, err, strings.TrimSpace(string(out)))
	}
	if out, err := exec.CommandContext(ctx, "git", "-C", dst, "checkout", ref).CombinedOutput(); err != nil {
		return fmt.Errorf("git checkout %s failed: %w (%s)", ref, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// PrepareZipFromSource clones the configured Git repository at src.Ref and zips src.Path.
func PrepareZipFromSource(ctx context.Context, src SourceCode) (io.Reader, error) {
	return prepareZipFromSource(ctx, src, defaultGitRunner)
}

func prepareZipFromSource(ctx context.Context, src SourceCode, clone gitRunner) (io.Reader, error) {
	tmpDir, err := os.MkdirTemp("", "lambda-source-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	if err := clone(ctx, src.Git, src.Ref, tmpDir); err != nil {
		return nil, err
	}

	source, err := resolveSourcePath(tmpDir, src.Path)
	if err != nil {
		return nil, err
	}

	return zipDirectory(source, src.Path == "" || src.Path == ".")
}

func resolveSourcePath(repoRoot, subPath string) (string, error) {
	cleanRoot := filepath.Clean(repoRoot)
	source := filepath.Clean(filepath.Join(cleanRoot, filepath.FromSlash(subPath)))
	rel, err := filepath.Rel(cleanRoot, source)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("source path %q escapes repository root", subPath)
	}
	return source, nil
}

func zipDirectory(source string, repoRoot bool) (io.Reader, error) {
	buf := &bytes.Buffer{}
	w := zip.NewWriter(buf)

	baseDir := filepath.Dir(source)
	if repoRoot {
		baseDir = source
	}
	err := filepath.Walk(source, func(fp string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(baseDir, fp)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}

		header, err := zip.FileInfoHeader(fi)
		if err != nil {
			return err
		}
		header.Method = zip.Deflate
		header.Name = filepath.ToSlash(rel)
		if fi.IsDir() {
			header.Name += "/"
		}

		headerWriter, err := w.CreateHeader(header)
		if err != nil {
			return err
		}
		if fi.IsDir() {
			return nil
		}

		f, err := os.Open(fp)
		if err != nil {
			return err
		}
		defer f.Close()

		_, err = io.Copy(headerWriter, f)
		return err
	})
	if err != nil {
		_ = w.Close()
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}

	return buf, nil
}
