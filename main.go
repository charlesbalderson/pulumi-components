// Command pulumi-components is a Pulumi source-based plugin package providing a
// collection of reusable infrastructure components.
//
// Consumers install it with:
//
//	pulumi package add github.com/charlierm/pulumi-components@v0.1.0
//
// Pulumi clones this repository, builds it, reads the schema, and generates an SDK in
// the consuming program's own language. main.go must stay at the repository root and in
// package main: pulumi-language-go compiles the plugin by globbing <root>/*.go.
package main

import (
	"context"
	"fmt"
	"os"

	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"

	"github.com/charlierm/pulumi-components/pkg/vpc"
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
// change here plus a new directory under pkg/. The type token is derived as
// <packageName>:<lastGoPackageSegment>:<TypeName>, so pkg/vpc yields components:vpc:Vpc.
func provider() (p.Provider, error) {
	return infer.NewProviderBuilder().
		WithNamespace("charlierm").
		WithDisplayName("Pulumi Components").
		WithDescription("A collection of reusable Pulumi components for AWS.").
		WithRepository("https://github.com/charlierm/pulumi-components").
		WithGoImportPath("github.com/charlierm/pulumi-components/sdk/go/components").
		WithLicense("Apache-2.0").
		WithComponents(
			infer.ComponentF(vpc.NewVpc),
		).
		Build()
}
