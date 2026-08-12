# pulumi-components

A collection of reusable Pulumi components, distributed as a **source-based plugin package**
so they can be consumed from TypeScript, Python, Go, .NET, Java and YAML.

| Component | Type token | Status |
|---|---|---|
| [VPC](docs/vpc.md) | `components:vpc:Vpc` | In development |

## Install

```bash
pulumi package add github.com/charlierm/pulumi-components@v0.1.0
```

Pulumi clones this repository, builds it, reads its schema, and generates an SDK in your
program's own language. Nothing is published to npm, PyPI or the Pulumi Registry.

### Prerequisites

- **Pulumi >= 3.200.0**
- **Go >= 1.25.11** on the machine running `pulumi up`. Source-based plugins are compiled
  on the consumer's machine, and `pulumi-go-provider` v1.5.0 and `pulumi/sdk/v3` v3.256.0
  both declare this floor in their own `go.mod`.

## Versioning

This repository is **one Pulumi package containing several components**, which Pulumi
permits (their own `pulumi-eks` works this way). The consequence is that **all components
share one version line**: the package version is the git tag on the repository, so a
breaking change in any component forces a major bump that every other component's
consumers also see.

That is a deliberate trade for the reduced overhead of a single repository. If a component
ever outgrows it, splitting it into its own repository is the escape hatch — and a
breaking change for its consumers, since the install URL changes.

## Quick start

```yaml
packages:
  components: github.com/charlierm/pulumi-components@v0.1.0

resources:
  network:
    type: components:vpc:Vpc
    properties:
      name: my-vpc
      cidr: 10.0.0.0/16
      azs: [eu-west-1a, eu-west-1b, eu-west-1c]
      public:
        cidrs: [10.0.101.0/24, 10.0.102.0/24, 10.0.103.0/24]
      private:
        cidrs: [10.0.1.0/24, 10.0.2.0/24, 10.0.3.0/24]
      natGateway:
        strategy: OnePerAz
```

See [docs/vpc.md](docs/vpc.md) for the full reference, including the Terraform-to-Pulumi
mapping table and the AWS regional NAT gateway support, and [examples/](examples/) for
runnable programs.

The headline capability the upstream Terraform module lacks is **regional NAT gateways** —
private egress from a VPC with no public subnets at all:

```yaml
      private:
        cidrs: [10.0.1.0/24, 10.0.2.0/24, 10.0.3.0/24]
      natGateway:
        strategy: Regional
```

## Development

```bash
make build             # compile the plugin
make unit-test         # unit and graph-shape tests
make integration-test  # preview a real consumer program through `pulumi package add`
make schema            # print the generated Pulumi schema
```

Design decisions and the constraints they came from are recorded in
[docs/decisions.md](docs/decisions.md). The most important one: **args types must not use
Go struct embedding** — infer emits embedded fields into the schema but never unmarshals
them back, losing their values silently. `TestArgsTypesDoNotUseEmbedding` guards against
reintroducing it.
