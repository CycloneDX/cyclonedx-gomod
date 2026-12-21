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
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/memory"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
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

func TestGetLatestTag_UnusualTagTargets(t *testing.T) {
	storeObject := func(t *testing.T, repo *git.Repository, obj interface {
		Encode(plumbing.EncodedObject) error
	}) plumbing.Hash {
		encObj := repo.Storer.NewEncodedObject()
		require.NoError(t, obj.Encode(encObj))
		hash, err := repo.Storer.SetEncodedObject(encObj)
		require.NoError(t, err)
		return hash
	}

	setTag := func(t *testing.T, repo *git.Repository, name string, hash plumbing.Hash) {
		ref := plumbing.NewHashReference(plumbing.NewTagReferenceName(name), hash)
		require.NoError(t, repo.Storer.SetReference(ref))
	}

	// setupRepo creates a repository with two commits. The first commit is tagged
	// with the lightweight tag v0.1.0. The second commit is tagged with v0.2.0,
	// an annotated tag that points to another annotated tag (a tag of a tag).
	setupRepo := func(t *testing.T) (*git.Repository, plumbing.Hash, *object.Commit) {
		repo, err := git.Init(memory.NewStorage(), nil)
		require.NoError(t, err)

		treeHash := storeObject(t, repo, &object.Tree{})
		sig := func(when time.Time) object.Signature {
			return object.Signature{Name: "test", Email: "test@example.com", When: when}
		}
		baseTime := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

		firstCommitHash := storeObject(t, repo, &object.Commit{
			Author:    sig(baseTime),
			Committer: sig(baseTime),
			Message:   "first",
			TreeHash:  treeHash,
		})
		secondCommitHash := storeObject(t, repo, &object.Commit{
			Author:       sig(baseTime.Add(time.Hour)),
			Committer:    sig(baseTime.Add(time.Hour)),
			Message:      "second",
			TreeHash:     treeHash,
			ParentHashes: []plumbing.Hash{firstCommitHash},
		})

		innerTagHash := storeObject(t, repo, &object.Tag{
			Name:       "v0.2.0",
			Tagger:     sig(baseTime.Add(time.Hour)),
			Message:    "inner",
			TargetType: plumbing.CommitObject,
			Target:     secondCommitHash,
		})
		outerTagHash := storeObject(t, repo, &object.Tag{
			Name:       "v0.2.0",
			Tagger:     sig(baseTime.Add(time.Hour)),
			Message:    "outer",
			TargetType: plumbing.TagObject,
			Target:     innerTagHash,
		})

		setTag(t, repo, "v0.1.0", firstCommitHash)
		setTag(t, repo, "v0.2.0", outerTagHash)

		headCommit, err := repo.CommitObject(secondCommitHash)
		require.NoError(t, err)

		return repo, treeHash, headCommit
	}

	t.Run("TagOfTag", func(t *testing.T) {
		repo, _, headCommit := setupRepo(t)

		tag, err := GetLatestTag(zerolog.Nop(), repo, headCommit)
		require.NoError(t, err)
		require.NotNil(t, tag)

		require.Equal(t, "v0.2.0", tag.name)
		require.Equal(t, headCommit.Hash, tag.commit.Hash)
	})

	t.Run("TagOfTree", func(t *testing.T) {
		repo, treeHash, headCommit := setupRepo(t)

		treeTagHash := storeObject(t, repo, &object.Tag{
			Name:       "v0.3.0",
			Tagger:     headCommit.Committer,
			Message:    "tree",
			TargetType: plumbing.TreeObject,
			Target:     treeHash,
		})
		setTag(t, repo, "v0.3.0", treeTagHash)

		tag, err := GetLatestTag(zerolog.Nop(), repo, headCommit)
		require.NoError(t, err)
		require.NotNil(t, tag)

		require.Equal(t, "v0.2.0", tag.name)
		require.Equal(t, headCommit.Hash, tag.commit.Hash)
	})
}
