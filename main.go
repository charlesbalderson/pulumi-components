// Command pulumi-resource-components is a Pulumi plugin providing a collection of
// reusable infrastructure components.
//
// Local and YAML consumers can generate an SDK directly from source with:
//
//	pulumi package add github.com/charlesbalderson/pulumi-components@v0.1.0
//
// Released language SDKs download the pre-built executable from GitHub Releases. main.go
// stays at the repository root so the source-based development path in PulumiPlugin.yaml
// can compile it too.
package main

import (
	"context"
	"fmt"
	"os"

	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"

	"github.com/charlesbalderson/pulumi-components/pkg/vpc"
)

// version is the package version reported to Pulumi. It is overridden at release time
// via -ldflags and must otherwise match the repository's latest semver tag.
var version = "0.1.0"

func main() {
	prov, err := provider()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to build provider: %s\n", err)
		os.Exit(1)
	}

	if err := prov.Run(context.Background(), "components", version); err != nil {
		fmt.Fprintf(os.Stderr, "failed to run provider: %s\n", err)
		os.Exit(1)
	}
}

// provider registers every component in the package. Adding a component is a one-line
// change here plus a new directory under pkg/. Components set their public type tokens
// explicitly so the Pulumi module can describe the target cloud rather than the Go package.
func provider() (p.Provider, error) {
	return infer.NewProviderBuilder().
		WithNamespace("charlesbalderson").
		WithDisplayName("Pulumi AWS Components").
		WithDescription("Reusable Pulumi components for building AWS infrastructure.").
		WithKeywords("category/network", "kind/component").
		WithHomepage("https://github.com/charlesbalderson/pulumi-components").
		WithRepository("https://github.com/charlesbalderson/pulumi-components").
		WithPublisher("charlesbalderson").
		WithLogoURL("https://raw.githubusercontent.com/charlesbalderson/pulumi-components/main/assets/logo.svg").
		WithPluginDownloadURL("github://api.github.com/charlesbalderson/pulumi-components").
		WithLanguageMap(map[string]any{
			"nodejs": map[string]any{
				"packageName":          "@charlesbalderson/pulumi-components",
				"respectSchemaVersion": true,
			},
			"python": map[string]any{
				"packageName":          "charlesbalderson_components",
				"respectSchemaVersion": true,
				"pyproject": map[string]any{
					"enabled": true,
				},
			},
			"csharp": map[string]any{
				"rootNamespace":        "Charlesbalderson",
				"respectSchemaVersion": true,
			},
			"java": map[string]any{
				"basePackage":                     "io.github.charlesbalderson",
				"buildFiles":                      "gradle",
				"gradleNexusPublishPluginVersion": "2.0.0",
			},
			"go": map[string]any{
				"generateResourceContainerTypes": true,
				"importBasePath":                 "github.com/charlesbalderson/pulumi-components/sdk/go/components",
				"respectSchemaVersion":           true,
			},
		}).
		WithLicense("Apache-2.0").
		WithComponents(
			infer.ComponentF(vpc.NewVpc),
		).
		Build()
}
