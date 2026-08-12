# Design decisions

## M0: Go struct embedding must not be used in args types

**Status:** decided, verified empirically on 2026-08-11 against `pulumi-go-provider v1.5.0` / `pulumi/sdk/v3 v3.256.0`.

### The finding

`infer` generates the package schema using `reflect.VisibleFields`, which **includes promoted
(embedded) fields**. So given:

```go
type SubnetSpec struct {
    Cidrs []string `pulumi:"cidrs,optional"`
}

type PublicSubnetSpec struct {
    SubnetSpec
    MapPublicIpOnLaunch bool `pulumi:"mapPublicIpOnLaunch,optional"`
}
```

the emitted schema for `PublicSubnetSpec` correctly contains `cidrs` **and**
`mapPublicIpOnLaunch`, with `Annotate` descriptions and `SetDefault` values from the embedded
type carried through intact. Consumers can set `public.cidrs` and Pulumi accepts it.

But at construct time `infer` unmarshals inputs via `ConstructInputs.CopyTo`, which walks
`pulumi:"..."` struct tags **without traversing embedded structs**. The promoted fields
therefore arrive in Go as **zero values**.

There is no error and no warning. A user sets `public.cidrs` to three CIDR blocks, the schema
validates, the preview succeeds, and the component creates zero subnets.

### Reproduction

`pkg/spike` (deleted after M0) round-tripped values through a real `pulumi preview`:

| Field | Declared via | Value sent | Value seen in Go |
|---|---|---|---|
| `mapPublicIpOnLaunch` | direct field | `true` | `true` |
| `cidrs` | **embedded** | 3 CIDRs | `[]` — **lost** |
| `suffix` | **embedded** | `"web"` | `""` — **lost** |

### Decision

**No Go embedding in any type that participates in the schema.** The seven subnet types each
declare the common fields explicitly. This costs roughly twelve repeated field declarations per
type; it buys the flattest possible consumer surface (`public.cidrs`, not
`public.common.cidrs`) and immunity from the silent-loss trap.

The alternative — composition via a named field, `Common *CommonSpec` — was also verified
working, and is the right choice if the duplication ever becomes unmanageable. It was rejected
only because it pushes an extra level of nesting onto every consumer in every language.

### Guardrail

`pkg/vpc/args_test.go` walks every args type reflectively and fails if any contains an anonymous
field. The trap is silent at runtime, so it must be caught at test time.

## M0: other verified infer behaviours

- **`optional` structs need pointer indirection.** `Common CommonSpec \`pulumi:"common,optional"\``
  fails schema generation with `cannot specify a optional struct without pointer indirection`.
  Use `*CommonSpec`. This one fails loudly, unlike embedding.
- **`*bool` round-trips correctly and distinguishes "explicitly false" from "unset".** This is
  what makes it safe to model the Terraform variables whose default is `true` — a plain `bool`
  would silently invert them.
- **Slices of structs (`[]AclRule`) and maps of structs (`map[string]CustomerGatewaySpec`) work**
  and generate proper `$ref` types.
- **Plain Go scalars become `plain: true` in the schema**, i.e. eager. Nested object properties
  do not carry `plain`, but their values are still resolved before `Construct` is called, so
  count-determining fields inside nested specs behave correctly.
- **Type tokens** default to `<packageName>:<lastGoPackageSegment>:<TypeName>`, confirmed:
  `pkg/spike` + package name `components` produced `components:spike:Spike`. Public components
  set their token explicitly with `Annotator.SetToken` when the Pulumi module should differ
  from the Go package name.

## Go version floor is 1.25.11, not 1.24

`pulumi-go-provider v1.5.0` and `pulumi/pulumi/sdk/v3 v3.256.0` both declare `go 1.25.11` in
their own `go.mod`. Setting this module to `go 1.24` fails with `updates to go.mod needed`.

This matters for contributors and direct source consumers because Pulumi compiles the plugin
on their machine during `pulumi package add`. Consumers of a released SDK download a pre-built
plugin and do not need a Go toolchain.

## Upstream behaviour is matched on features, not on bugs

**Status:** decided 2026-08-12.

The goal is a Pulumi-first component with a feature set matching
`terraform-aws-modules/terraform-aws-vpc`, not a byte-compatible port for migrating
existing Terraform state. Where upstream behaviour is simply a defect, it is fixed.

Applied so far:

- **Name tag collisions.** Upstream names zone-scoped resources with
  `element(var.azs, count.index)`, which wraps. With more NAT gateways, subnets or route
  tables than availability zones, distinct resources receive identical Name tags —
  ambiguous in the console and in tag-based cost allocation, exactly when there is most to
  disambiguate. `zoneName` appends an occurrence number instead
  (`vpc-private-eu-west-1a-2`), leaving the common case unqualified.

  Uniqueness is scoped **per resource type**. A subnet and a route table sharing
  `vpc-private-eu-west-1a` is conventional and unambiguous; two NAT gateways sharing a name
  is not. `TestNameTagsAreUniqueWithinEachResourceType` asserts the scoped property.

- **Silent zero-subnet footgun.** `one_nat_gateway_per_az` with fewer public subnets than
  zones makes upstream create no public subnets at all. This component errors at plan time.

Deliberately **kept**, because they are correct rather than accidental:

- Round-robin wrapping itself (`atIndex`) — spreading six subnets over three zones as
  a, b, c, a, b, c is the right behaviour; only the *naming* was wrong.
- Tag merge order putting the generated `Name` first, so a caller-supplied `Name` wins.
  That is the only way to override a generated resource name.
- Intra and outpost counts excluded from the value that sizes NAT gateways and private
  route tables. Intra subnets never get a NAT route, so counting them would provision
  capacity nothing uses.
