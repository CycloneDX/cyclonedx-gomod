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
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/package-url/packageurl-go"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CycloneDX/cyclonedx-gomod/internal/gocmd"
)

func TestModule_Coordinates(t *testing.T) {
	module := Module{
		Path:    "path",
		Version: "version",
	}
	assert.Equal(t, "path@version", module.Coordinates())

	module.Version = ""
	assert.Equal(t, "path", module.Coordinates())
}

func TestModule_Hash(t *testing.T) {
	// Download a specific version of a module
	cmd := exec.Command("go", "mod", "download", "github.com/google/uuid@v1.2.0")
	cmd.Dir = t.TempDir() // Just has to be outside of this module's directory to prevent modification of go.mod
	require.NoError(t, cmd.Run())

	// Locate the module on the file system
	modCacheDir, err := exec.Command("go", "env", "GOMODCACHE").Output()
	require.NoError(t, err)
	modDir := filepath.Join(string(bytes.TrimSpace(modCacheDir)), "github.com", "google", "uuid@v1.2.0")

	// Construct module instance
	module := Module{
		Path:    "github.com/google/uuid",
		Version: "v1.2.0",
		Dir:     modDir,
	}

	// Calculate a directory hash for the downloaded module
	hash, err := module.Hash()
	require.NoError(t, err)

	// The returned hash must match the one from sumdb
	// See https://sum.golang.org/lookup/github.com/google/uuid@v1.2.0
	require.Equal(t, "h1:qJYtXnJRWmpe7m/3XlyhrsLrEURqHRM2kxzoxXqyUDs=", hash)
}

func TestModule_BOMRef(t *testing.T) {

	module := Module{
		Path:    "github.com/CycloneDX/cyclonedx-go",
		Version: "v0.1.0",
	}
	assert.Equal(t, "pkg:golang/github.com/CycloneDX/cyclonedx-go@v0.1.0?type=module", module.BOMRef())
}

func TestModule_PackageURL(t *testing.T) {
	// To get value from "go env -json", cannot just use t.GetEnv() might return ""
	envMap, _ = gocmd.GetEnv(zerolog.Nop())
	goos := envMap["GOOS"]
	goarch := envMap["GOARCH"]

	module := Module{
		Path:    "github.com/CycloneDX/cyclonedx-go",
		Version: "v0.1.0",
	}

	qualifiers := packageurl.Qualifiers{
		{Key: "type", Value: "module"},
		{Key: "goos", Value: goos},
		{Key: "goarch", Value: goarch},
	}
	require.NoError(t, qualifiers.Normalize())

	assert.Equal(t, "pkg:golang/github.com/CycloneDX/cyclonedx-go@v0.1.0?"+qualifiers.String(), module.PackageURL())
}

func TestIsModule(t *testing.T) {
	t.Run("Positive", func(t *testing.T) {
		require.True(t, IsModule("../../"))
	})

	t.Run("Negative", func(t *testing.T) {
		require.False(t, IsModule(t.TempDir()))
	})
}

func TestParseModules(t *testing.T) {
	modulesJSON := `{
        "Path": "github.com/CycloneDX/cyclonedx-go",
        "Main": true,
        "Dir": "/path/to/cyclonedx-go",
        "GoMod": "/path/to/cyclonedx-go/go.mod",
        "GoVersion": "1.14"
}
{
        "Path": "github.com/davecgh/go-spew",
        "Version": "v1.1.1",
        "Time": "2018-02-21T23:26:28Z",
        "Indirect": true,
        "Dir": "/path/to/go/pkg/mod/github.com/davecgh/go-spew@v1.1.1",
        "GoMod": "/path/to/go/pkg/mod/cache/download/github.com/davecgh/go-spew/@v/v1.1.1.mod"
}`

	modules, err := parseModules(strings.NewReader(modulesJSON))
	require.NoError(t, err)

	assert.Len(t, modules, 2)

	assert.Equal(t, "github.com/CycloneDX/cyclonedx-go", modules[0].Path)
	assert.Empty(t, modules[0].Version)
	assert.True(t, modules[0].Main)
	assert.False(t, modules[0].Vendored)

	assert.Equal(t, "github.com/davecgh/go-spew", modules[1].Path)
	assert.Equal(t, "v1.1.1", modules[1].Version)
	assert.False(t, modules[1].Main)
	assert.False(t, modules[1].Vendored)
}

func TestSortModules(t *testing.T) {
	modules := []Module{
		{
			Path:    "path",
			Version: "v1.3.2",
		},
		{
			Path:    "path",
			Version: "v1.2.3",
		},
		{
			Path:    "path/v2",
			Version: "v2.0.0",
			Main:    true,
		},
	}

	sortModules(modules)

	require.Equal(t, "v2.0.0", modules[0].Version) // main
	require.Equal(t, "v1.2.3", modules[1].Version)
	require.Equal(t, "v1.3.2", modules[2].Version)
}

func TestResolveLocalReplacementPreservesResolvedDirectory(t *testing.T) {
	rootDir := t.TempDir()
	mainModuleDir := filepath.Join(rootDir, "app")
	replacementDir := filepath.Join(rootDir, "deploy")
	require.NoError(t, os.MkdirAll(mainModuleDir, 0o755))
	require.NoError(t, os.MkdirAll(replacementDir, 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(replacementDir, "go.mod"),
		[]byte("module example.com/org/project/deploy\n\ngo 1.24\n"),
		0o600,
	))

	modules := []Module{
		{
			Path: "example.com/org/app/deploy",
			Replace: &Module{
				Path: "../deploy",
				// Reproduce stale directory metadata when the module and replacement
				// directory have the same final segment.
				Dir: filepath.Join(replacementDir, "deploy"),
			},
		},
	}

	require.NoError(t, ResolveLocalReplacements(zerolog.Nop(), mainModuleDir, modules))
	require.Equal(t, "example.com/org/project/deploy", modules[0].Replace.Path)
	require.Equal(t, replacementDir, modules[0].Replace.Dir)
	require.True(t, modules[0].Replace.Local)
}

func TestResolveLocalReplacementVersion(t *testing.T) {
	t.Run("InsideMainRepository", func(t *testing.T) {
		mainModuleDir := t.TempDir()
		writeTestModule(t, mainModuleDir, "example.org/app")
		replacementDir := filepath.Join(mainModuleDir, "dep")
		writeTestModule(t, replacementDir, "example.org/dep")
		commitAndTagRepo(t, mainModuleDir, "v0.0.1")

		// v1.2.3 is the version required by the main module. It is intentionally
		// not copied: the local tree may not match that release. v0.0.1 is the
		// main module's tag and must not be inherited either.
		modules := []Module{{
			Path:    "example.org/dep",
			Version: "v1.2.3",
			Replace: &Module{Path: "./dep"},
		}}
		require.NoError(t, ResolveLocalReplacements(zerolog.Nop(), mainModuleDir, modules))

		require.Equal(t, "v1.2.3", modules[0].Version)
		require.Equal(t, "example.org/dep", modules[0].Replace.Path)
		require.Empty(t, modules[0].Replace.Version)
		require.True(t, modules[0].Replace.Local)

		mainVersion, err := GetModuleVersion(zerolog.Nop(), mainModuleDir)
		require.NoError(t, err)
		require.Equal(t, "v0.0.1", mainVersion)
	})

	t.Run("OwnRepository", func(t *testing.T) {
		mainModuleDir := t.TempDir()
		writeTestModule(t, mainModuleDir, "example.org/app")
		commitAndTagRepo(t, mainModuleDir, "v0.0.1")

		replacementDir := filepath.Join(mainModuleDir, "dep")
		writeTestModule(t, replacementDir, "example.org/dep")
		commitAndTagRepo(t, replacementDir, "v3.1.0")

		modules := []Module{{
			Replace: &Module{Path: "./dep"},
		}}
		require.NoError(t, ResolveLocalReplacements(zerolog.Nop(), mainModuleDir, modules))

		require.Equal(t, "example.org/dep", modules[0].Replace.Path)
		require.Equal(t, "v3.1.0", modules[0].Replace.Version)
		require.True(t, modules[0].Replace.Local)
	})

	t.Run("NestedInOwnRepository", func(t *testing.T) {
		root := t.TempDir()
		mainModuleDir := filepath.Join(root, "app")
		writeTestModule(t, mainModuleDir, "example.org/app")
		commitAndTagRepo(t, mainModuleDir, "v0.0.1")

		replacementDir := filepath.Join(root, "other", "nested", "dep")
		writeTestModule(t, replacementDir, "example.org/dep")
		commitAndTagRepo(t, filepath.Join(root, "other"), "v2.3.4")

		modules := []Module{{
			Replace: &Module{Path: filepath.Join("..", "other", "nested", "dep")},
		}}
		require.NoError(t, ResolveLocalReplacements(zerolog.Nop(), mainModuleDir, modules))

		require.Equal(t, "example.org/dep", modules[0].Replace.Path)
		require.Equal(t, "v2.3.4", modules[0].Replace.Version)
		require.True(t, modules[0].Replace.Local)
	})

	t.Run("RepositoryRoot", func(t *testing.T) {
		repoDir := t.TempDir()
		writeTestModule(t, repoDir, "example.org/dep")
		mainModuleDir := filepath.Join(repoDir, "app")
		require.NoError(t, os.MkdirAll(mainModuleDir, 0o755))
		commitAndTagRepo(t, repoDir, "v1.2.3")

		modules := []Module{{
			Replace: &Module{Path: "../"},
		}}
		require.NoError(t, ResolveLocalReplacements(zerolog.Nop(), mainModuleDir, modules))

		require.Equal(t, "example.org/dep", modules[0].Replace.Path)
		require.Equal(t, "v1.2.3", modules[0].Replace.Version)

		mainVersion, err := GetModuleVersion(zerolog.Nop(), mainModuleDir)
		require.NoError(t, err)
		require.Equal(t, "v1.2.3", mainVersion)
	})
}

func writeTestModule(t *testing.T, dir, modulePath string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	body := "module " + modulePath + "\n\ngo 1.22\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte(body), 0o600))
}

func commitAndTagRepo(t *testing.T, dir, tag string) {
	t.Helper()

	repo, err := git.PlainInit(dir, false)
	require.NoError(t, err)

	worktree, err := repo.Worktree()
	require.NoError(t, err)

	err = filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return relErr
		}
		_, addErr := worktree.Add(filepath.ToSlash(rel))
		return addErr
	})
	require.NoError(t, err)

	when := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	signature := &object.Signature{Name: "Test", Email: "test@example.com", When: when}
	hash, err := worktree.Commit("init", &git.CommitOptions{Author: signature, Committer: signature})
	require.NoError(t, err)
	_, err = repo.CreateTag(tag, hash, nil)
	require.NoError(t, err)
}
