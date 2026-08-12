# `components:vpc:Vpc`

An AWS VPC with its subnets, route tables and gateways. Modelled on
[`terraform-aws-modules/terraform-aws-vpc`][tf-vpc], with support for **AWS regional NAT
gateways**, which that module does not have.

[tf-vpc]: https://github.com/terraform-aws-modules/terraform-aws-vpc

## Quick start

```yaml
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
      tags:
        Environment: production
```

## NAT gateway strategies

**NAT is off by default.** `strategy` must be set explicitly — an unset strategy means
`None`. This is deliberate: NAT gateways cost roughly $32/month each plus data processing,
and a config that only sets `natGateway.tags` should not quietly provision several.

| Strategy | Gateways | Public subnets needed | Failure domain | Notes |
|---|---|---|---|---|
| `None` | 0 | no | — | Default. No egress from private subnets. |
| `Single` | 1 | ≥1 | Single AZ | Cheapest. Adds cross-AZ data transfer charges. |
| `OnePerAz` | one per AZ | ≥ AZ count | Per AZ | The usual production choice. |
| `PerSubnet` | one per subnet "row" | ≥1 | Per subnet | Row count is the largest of the private, public, database, elasticache and redshift subnet counts. |
| `Regional` | 1 (spans all AZs) | **none** | Multi-AZ | AWS-managed expansion. See below. |

Parsing is case-insensitive.

### Regional NAT gateways

A regional NAT gateway attaches to the **VPC** rather than to a subnet, and AWS expands it
across availability zones automatically as it detects network interfaces in them. It went
GA on 19 November 2025.

```yaml
      # No public subnets at all, and still full egress.
      private:
        cidrs: [10.0.1.0/24, 10.0.2.0/24, 10.0.3.0/24]
      natGateway:
        strategy: Regional
```

What you get: one NAT ID to route to, no public subnet, no per-AZ Elastic IP management,
32 IPs per AZ instead of 8, and 5 Gbps per AZ scaling to 100 Gbps.

Things worth knowing before you choose it:

- **It is not a cost saving.** Billing is still per-AZ-hour plus data processing, and AWS
  meters it per AZ it has expanded into. A regional gateway spanning three zones costs
  roughly what three zonal gateways cost. If you want a cheaper bill, `Single` is the
  cheap option — at the price of a single-AZ failure domain.
- **It still needs an internet gateway.** AWS gives the gateway its own managed route
  table with a default route to the VPC's internet gateway. Setting
  `internetGateway.create: false` alongside `strategy: Regional` is rejected at plan time,
  because otherwise everything would provision successfully and nothing would reach the
  internet.
- **AZ expansion takes 15 to 60 minutes.** Immediately after `pulumi up` the gateway may
  serve one zone, or none.
- **`natPublicIps` grows over time in automatic mode.** Do not feed it into a partner IP
  allowlist, a security group or a WAF rule: you will allowlist an incomplete set and it
  will break weeks later when AWS expands into another zone. Use manual mode if you need a
  stable, complete set of egress addresses.
- **Converting to or from Regional resets in-flight connections.** Schedule it.
- **No private NAT.** `connectivityType` must be `public`.
- **Not available** in the `aws-us-gov` or `aws-cn` partitions.

Automatic mode is the default and the recommendation. Setting either
`regional.availabilityZoneAddresses` or `regional.managedAvailabilityZones` selects manual
mode, which **permanently disables auto-expansion** for that gateway — you then own AZ
coverage, and workloads in a zone you did not list get no egress.

```yaml
      natGateway:
        strategy: Regional
        regional:
          # Manual mode with Elastic IPs you already own.
          availabilityZoneAddresses:
            - availabilityZone: eu-west-1a
              allocationIds: [eipalloc-0123456789abcdef0]
            - availabilityZone: eu-west-1b
              allocationIds: [eipalloc-0123456789abcdef1]
```

Or let the component allocate them while still pinning the zones:

```yaml
      natGateway:
        strategy: Regional
        regional:
          managedAvailabilityZones: [eu-west-1a, eu-west-1b]
          eipsPerAvailabilityZone: 2
```

## Subnet types

Seven families, each independently optional. Omit one and none of its resources exist.

| Family | Route tables | Notes |
|---|---|---|
| `public` | one shared, or one per subnet | Routes to the internet gateway. |
| `private` | count follows the NAT strategy | Routes to the NAT gateways. |
| `database` | own tables, or shares private | Optional RDS DB subnet group. |
| `redshift` | one own table, or shares private/public | `enablePublic` moves it to the public tables. |
| `elasticache` | one own table, or shares private | Optional ElastiCache subnet group. |
| `intra` | one shared, or one per subnet | **Fully isolated — never gets a NAT route.** |
| `outpost` | shares private | All subnets sit in one zone (`outpostAz`). |

`cidrs` is spread across `azs` in order, wrapping if there are more subnets than zones.
`names` overrides the generated `Name` tag per subnet and may be shorter than `cidrs`;
subnets past its end fall back to `<vpcName>-<suffix>-<az>`.

When a family has more members than there are zones, the zone would repeat, so an
occurrence number is appended: six private subnets over three zones give
`vpc-private-eu-west-1a`, `-1b`, `-1c`, `vpc-private-eu-west-1a-2`, `-1b-2`, `-1c-2`. The
same applies to NAT gateways, Elastic IPs and route tables. Names stay unqualified in the
common case where there are no more resources than zones.

Each `azs` entry may be a zone **name** (`eu-west-1a`) or a zone **ID** (`euw1-az1`); the
two are told apart automatically. Zone IDs are stable across accounts, zone names are not.

### Intra subnets

Intra subnets get no route to a NAT gateway or the internet — only the VPC-local route AWS
creates automatically. The canonical use is Lambda-in-VPC, where the function needs VPC
networking but no egress. Their count is deliberately excluded from the "row count" that
sizes NAT gateways and private route tables, so adding intra subnets never provisions more
NAT capacity.

## Tags

Tags merge in this order, later winning:

```
{Name: <generated>}  →  tags  →  <family>.tags  →  <family>.tagsPerAz[az]
```

The generated `Name` goes **first**, so setting `Name` in any of the later maps overrides
it. That is the only way to override a generated resource name.

## Terraform to Pulumi

The upstream module's 236 flat variables are grouped here into nested specs. The mapping
for the ones people reach for most:

| Terraform | This component |
|---|---|
| `name`, `cidr`, `azs` | `name`, `cidr`, `azs` |
| `enable_nat_gateway = false` | omit `natGateway`, or `strategy: None` |
| `enable_nat_gateway = true` | `natGateway.strategy: PerSubnet` |
| `single_nat_gateway = true` | `natGateway.strategy: Single` |
| `one_nat_gateway_per_az = true` | `natGateway.strategy: OnePerAz` |
| both of the above | `Single` (upstream's precedence, made explicit) |
| *(no equivalent)* | `natGateway.strategy: Regional` |
| `reuse_nat_ips`, `external_nat_ip_ids` | `natGateway.reuseIps`, `natGateway.externalIpIds` |
| `nat_gateway_destination_cidr_block` | `natGateway.destinationCidrBlock` |
| `create_private_nat_gateway_route` | `natGateway.createPrivateRoute` |
| `public_subnets` | `public.cidrs` |
| `public_subnet_names`, `_suffix`, `_tags` | `public.names`, `.suffix`, `.tags` |
| `public_subnet_tags_per_az` | `public.tagsPerAz` |
| `map_public_ip_on_launch` | `public.mapPublicIpOnLaunch` |
| `create_multiple_public_route_tables` | `public.createMultipleRouteTables` |
| `database_subnets` | `database.cidrs` |
| `create_database_subnet_group` | `database.createSubnetGroup` |
| `create_database_subnet_route_table` | `database.createRouteTable` |
| `create_database_nat_gateway_route` | `database.createNatGatewayRoute` |
| `enable_public_redshift` | `redshift.enablePublic` |
| `intra_subnets` | `intra.cidrs` |
| `outpost_az`, `outpost_arn` | `outpost.outpostAz`, `outpost.outpostArn` |
| `enable_ipv6` | `ipv6.enabled` |
| `private_subnet_ipv6_prefixes` | `private.ipv6Prefixes` |
| `use_ipam_pool`, `ipv4_ipam_pool_id` | `ipam.ipv4PoolId` |
| `secondary_cidr_blocks` | `secondaryCidrBlocks` |
| `enable_dhcp_options`, `dhcp_options_*` | `dhcpOptions.*` |
| `manage_default_security_group` | `defaults.securityGroup.manage` |
| `manage_default_network_acl` | `defaults.networkAcl.manage` |
| `manage_default_route_table` | `defaults.routeTable.manage` |
| `enable_vpn_gateway` | `vpnGateway.create` |
| `customer_gateways` | `customerGateways` |
| `<type>_dedicated_network_acl` + rules | `<type>.networkAcl` |

### Deliberate differences

This is a Pulumi-first component with a matching feature set, not a byte-compatible port,
so upstream behaviour that is simply wrong has been fixed rather than reproduced.

**`one_nat_gateway_per_az` with too few public subnets is an error here.** Upstream
silently creates *zero* public subnets in that case, which is a well-known footgun. This
component reports it at plan time instead.

**Name tags are unique within each resource type.** Upstream derives them with
`element(var.azs, count.index)`, which wraps, so with more NAT gateways or subnets than
zones distinct resources end up sharing a Name tag — ambiguous in the console and in
tag-based cost allocation. Here an occurrence number disambiguates them.

**Regional NAT keeps per-AZ private route tables.** One gateway, but the route table
topology is unchanged from `PerSubnet`. Collapsing to a single table would be a one-way
door: it would destroy every per-AZ table and anything attached to them — gateway VPC
endpoint associations, per-AZ Transit Gateway and peering routes, routes managed in other
stacks — on a change the user thinks is only about NAT.

**`putin_khuylo` is not carried over.** Not instantiating the component achieves the same
thing as `create_vpc = false`.

## Reference

Full input and output listings are in the generated SDK for your language, and in
`pulumi package get-schema github.com/charlierm/pulumi-components`.

Outputs worth knowing about:

| Output | Notes |
|---|---|
| `natGatewayStrategy` | The canonical strategy applied, useful when the input was omitted or differently cased. |
| `regionalNatGatewayRouteTableId` | The AWS-managed route table for a regional gateway. Add routes to it for hybrid egress. Empty otherwise. |
| `natPublicIps` | See the regional NAT warning above before using this for allowlisting. |
| `databaseRouteTableIds` etc. | Fall back to the tables the subnets actually associate with, so they are usable whether or not a dedicated table was requested. |
