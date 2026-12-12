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

package module

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	cdx "github.com/CycloneDX/cyclonedx-go"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CycloneDX/cyclonedx-gomod/internal/gocmd"
	"github.com/CycloneDX/cyclonedx-gomod/internal/gomod"
	"github.com/CycloneDX/cyclonedx-gomod/internal/sbom"
	"github.com/CycloneDX/cyclonedx-gomod/internal/testutil"
	"github.com/CycloneDX/cyclonedx-gomod/pkg/licensedetect/local"
)

func TestWithLicensesSourceDirectory(t *testing.T) {
	env, err := gocmd.GetEnv(zerolog.Nop())
	require.NoError(t, err)
	license, err := os.ReadFile(filepath.Join(env["GOROOT"], "LICENSE"))
	require.NoError(t, err)

	for _, tt := range []struct {
		name          string
		modulePath    string
		parentLicense bool
		moduleLicense bool
		wantLicense   bool
	}{
		{"Stdlib", gomod.StdlibModulePath, true, false, true},
		{"StdlibWithoutLicense", gomod.StdlibModulePath, false, false, false},
		{"Module", "example.com/module", false, true, true},
		{"ModuleWithParentLicenseOnly", "example.com/module", true, false, false},
		{"ModuleWithoutLicense", "example.com/module", false, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			src := filepath.Join(root, "src")
			rootDir, err := os.OpenRoot(root)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, rootDir.Close()) })
			require.NoError(t, rootDir.Mkdir("src", 0o700))
			if tt.parentLicense {
				require.NoError(t, rootDir.WriteFile("LICENSE", license, 0o600))
			}
			if tt.moduleLicense {
				require.NoError(t, rootDir.WriteFile("src/LICENSE", license, 0o600))
			}
			module := gomod.Module{Path: tt.modulePath, Dir: src, Local: true}
			component := new(cdx.Component)
			detector := local.NewDetector(zerolog.Nop(), local.DefaultMinDetectionConfidence)

			err = WithLicenses(detector)(zerolog.Nop(), module, component)
			require.NoError(t, err)
			assert.Equal(t, src, module.Dir)
			if !tt.wantLicense {
				require.Nil(t, component.Evidence)
				return
			}
			require.NotNil(t, component.Evidence)
			require.NotNil(t, component.Evidence.Licenses)
			require.Len(t, *component.Evidence.Licenses, 1)
			assert.Equal(t, "BSD-3-Clause", (*component.Evidence.Licenses)[0].License.ID)
		})
	}
}

func TestStdlibLicenseBOM(t *testing.T) {
	module, err := gomod.LoadStdlibModule(zerolog.Nop())
	require.NoError(t, err)
	assert.Equal(t, "src", filepath.Base(module.Dir))

	for _, format := range []cdx.BOMFileFormat{cdx.BOMFileFormatJSON, cdx.BOMFileFormatXML} {
		formatName := "JSON"
		if format == cdx.BOMFileFormatXML {
			formatName = "XML"
		}
		t.Run(formatName, func(t *testing.T) {
			for _, asserted := range []bool{false, true} {
				name := "Evidence"
				if asserted {
					name = "Asserted"
				}
				t.Run(name, func(t *testing.T) {
					detector := local.NewDetector(zerolog.Nop(), local.DefaultMinDetectionConfidence)
					component, err := ToComponent(zerolog.Nop(), *module, WithLicenses(detector))
					require.NoError(t, err)
					bom := cdx.NewBOM()
					bom.Components = &[]cdx.Component{*component}
					if asserted {
						sbom.AssertLicenses(bom)
					}
					if format == cdx.BOMFileFormatJSON {
						testutil.RequireValidSBOM(t, bom, format)
					}

					var encoded bytes.Buffer
					require.NoError(t, cdx.NewBOMEncoder(&encoded, format).Encode(bom))
					var decoded cdx.BOM
					require.NoError(t, cdx.NewBOMDecoder(&encoded, format).Decode(&decoded))
					require.NotNil(t, decoded.Components)
					require.Len(t, *decoded.Components, 1)
					got := (*decoded.Components)[0]
					licenses := got.Licenses
					if !asserted {
						require.NotNil(t, got.Evidence)
						licenses = got.Evidence.Licenses
					} else {
						assert.Nil(t, got.Evidence)
					}
					require.NotNil(t, licenses)
					require.Len(t, *licenses, 1)
					assert.Equal(t, "BSD-3-Clause", (*licenses)[0].License.ID)
				})
			}
		})
	}
}
