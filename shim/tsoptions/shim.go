// Package tsoptions re-exports tsgo's config-parsing surface needed to build
// a typed program from a (possibly synthesized) tsconfig.
package tsoptions

import (
	"github.com/microsoft/typescript-go/internal/core"
	"github.com/microsoft/typescript-go/internal/tsoptions"
	"github.com/microsoft/typescript-go/internal/tspath"
)

type (
	ParsedCommandLine   = tsoptions.ParsedCommandLine
	ParseConfigHost     = tsoptions.ParseConfigHost
	ExtendedConfigCache = tsoptions.ExtendedConfigCache
	FileExtensionInfo   = tsoptions.FileExtensionInfo
)

// ParseJsonConfigFileContent parses an in-memory tsconfig JSON object into a
// ParsedCommandLine. json is typically a map[string]any describing
// compilerOptions / include / files.
func ParseJsonConfigFileContent(
	json any,
	host ParseConfigHost,
	basePath string,
	existingOptions *core.CompilerOptions,
	configFileName string,
	resolutionStack []tspath.Path,
	extraFileExtensions []FileExtensionInfo,
	extendedConfigCache ExtendedConfigCache,
) *ParsedCommandLine {
	return tsoptions.ParseJsonConfigFileContent(json, host, basePath, existingOptions, configFileName, resolutionStack, extraFileExtensions, extendedConfigCache)
}
