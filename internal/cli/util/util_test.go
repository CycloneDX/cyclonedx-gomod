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

package util

import (
	"bytes"
	"testing"

	"github.com/CycloneDX/cyclonedx-go"
	"github.com/CycloneDX/cyclonedx-gomod/internal/cli/options"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

func TestSetSerialNumber(t *testing.T) {
	t.Run("NoSerialNumber", func(t *testing.T) {
		require.NoError(t, SetSerialNumber(nil, options.SBOMOptions{
			SerialNumber:   "",
			NoSerialNumber: true,
		}))
	})

	t.Run("DefaultRandomSerialNumber", func(t *testing.T) {
		bom := new(cyclonedx.BOM)

		require.NoError(t, SetSerialNumber(bom, options.SBOMOptions{
			SerialNumber:   "",
			NoSerialNumber: false,
		}))
		require.Regexp(t, `^urn:uuid:[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`, bom.SerialNumber)
	})

	t.Run("CustomSerialNumber", func(t *testing.T) {
		bom := new(cyclonedx.BOM)

		require.NoError(t, SetSerialNumber(bom, options.SBOMOptions{
			SerialNumber:   "00000000-0000-0000-0000-000000000000",
			NoSerialNumber: false,
		}))
		require.Equal(t, "urn:uuid:00000000-0000-0000-0000-000000000000", bom.SerialNumber)
	})

	t.Run("InvalidCustomSerialNumber", func(t *testing.T) {
		require.Error(t, SetSerialNumber(new(cyclonedx.BOM), options.SBOMOptions{
			SerialNumber:   "invalid",
			NoSerialNumber: false,
		}))
	})
}

func TestAddCommonMetadata(t *testing.T) {
	t.Parallel()

	t.Run("Timestamp", func(t *testing.T) {
		t.Parallel()
		bom := new(cyclonedx.BOM)

		require.NoError(t, AddCommonMetadata(zerolog.New(zerolog.NewTestWriter(t)), bom, options.SBOMOptions{
			NoTimestamp: false,
		}))
		require.NotEmpty(t, bom.Metadata.Timestamp)
	})

	t.Run("NoTimestamp", func(t *testing.T) {
		t.Parallel()
		bom := new(cyclonedx.BOM)

		require.NoError(t, AddCommonMetadata(zerolog.New(zerolog.NewTestWriter(t)), bom, options.SBOMOptions{
			NoTimestamp: true,
		}))
		require.Empty(t, bom.Metadata.Timestamp)
	})
}

func TestToolMetadataVersions(t *testing.T) {
	for _, version := range []cyclonedx.SpecVersion{cyclonedx.SpecVersion1_4, cyclonedx.SpecVersion1_5, cyclonedx.SpecVersion1_6, cyclonedx.SpecVersion1_7} {
		t.Run(version.String(), func(t *testing.T) {
			bom := cyclonedx.NewBOM()
			require.NoError(t, AddCommonMetadata(zerolog.Nop(), bom, options.SBOMOptions{}))
			var buf bytes.Buffer
			require.NoError(t, cyclonedx.NewBOMEncoder(&buf, cyclonedx.BOMFileFormatJSON).EncodeVersion(bom, version))
			var decoded cyclonedx.BOM
			require.NoError(t, cyclonedx.NewBOMDecoder(&buf, cyclonedx.BOMFileFormatJSON).Decode(&decoded))
			require.NotNil(t, decoded.Metadata)
			tools := decoded.Metadata.Tools
			require.NotNil(t, tools)
			if version == cyclonedx.SpecVersion1_4 {
				require.NotNil(t, tools.Tools)                          //nolint:staticcheck
				require.Len(t, *tools.Tools, 1)                         //nolint:staticcheck
				require.Equal(t, "CycloneDX", (*tools.Tools)[0].Vendor) //nolint:staticcheck
				return
			}
			require.NotNil(t, tools.Components)
			require.Len(t, *tools.Components, 1)
			tool := (*tools.Components)[0]
			require.Equal(t, cyclonedx.ComponentTypeApplication, tool.Type)
			require.Equal(t, "cyclonedx-gomod", tool.Name)
			require.NotNil(t, tool.Supplier)
			require.Equal(t, "CycloneDX", tool.Supplier.Name)
			require.NotNil(t, tool.Hashes)
			require.NotEmpty(t, *tool.Hashes)
		})
	}
}
