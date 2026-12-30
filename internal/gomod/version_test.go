// This file is part of CycloneDX GoMod
//
// Licensed under the Apache License, Version 2.0 (the “License”);
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an “AS IS” BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0
// Copyright (c) OWASP Foundation. All Rights Reserved.

package gomod

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

func TestGetLatestTag(t *testing.T) {
	repo, err := git.PlainClone(t.TempDir(), false, &git.CloneOptions{
		URL: "https://github.com/CycloneDX/cyclonedx-go.git",
	})
	require.NoError(t, err)

	headCommit, err := repo.CommitObject(plumbing.NewHash("a20be9f00d406e7b792973ee1826e637e58a23d7"))
	require.NoError(t, err)

	tag, err := GetLatestTag(zerolog.Nop(), repo, headCommit)
	require.NoError(t, err)
	require.NotNil(t, tag)

	require.Equal(t, "v0.3.0", tag.name)
	require.Equal(t, "a20be9f00d406e7b792973ee1826e637e58a23d7", tag.commit.Hash.String())
}

// initTestRepository creates a local git repository in a temp dir with a single
// untagged commit whose go.mod declares the given module path.
func initTestRepository(t *testing.T, modulePath string) (string, *git.Repository, *object.Commit) {
	t.Helper()

	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	require.NoError(t, err)

	err = os.WriteFile(filepath.Join(dir, "go.mod"),
		[]byte("module "+modulePath+"\n\ngo 1.21\n"), 0o600)
	require.NoError(t, err)

	wt, err := repo.Worktree()
	require.NoError(t, err)

	_, err = wt.Add("go.mod")
	require.NoError(t, err)

	author := &object.Signature{
		Name:  "test",
		Email: "test@example.com",
		When:  time.Now().UTC(),
	}

	hash, err := wt.Commit("initial commit", &git.CommitOptions{Author: author})
	require.NoError(t, err)

	commit, err := repo.CommitObject(hash)
	require.NoError(t, err)

	return dir, repo, commit
}

func TestGetModuleVersionUntaggedMajorVersion(t *testing.T) {
	tests := []struct {
		name       string
		modulePath string
		wantMajor  string
	}{
		{name: "no major suffix", modulePath: "example.com/foo", wantMajor: "v0"},
		{name: "major suffix v2", modulePath: "example.com/foo/v2", wantMajor: "v2"},
		{name: "major suffix v3", modulePath: "example.com/foo/v3", wantMajor: "v3"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, _, commit := initTestRepository(t, tt.modulePath)

			version, err := GetModuleVersion(zerolog.Nop(), dir)
			require.NoError(t, err)

			require.Truef(t, module.IsPseudoVersion(version),
				"expected a pseudo-version, got %q", version)

			major := semver.Major(version)
			require.Equalf(t, tt.wantMajor, major,
				"expected pseudo-version based on %s, got %q", tt.wantMajor, version)

			require.Truef(t, strings.HasSuffix(version, commit.Hash.String()[:12]),
				"expected version to embed commit hash, got %q", version)
		})
	}
}
