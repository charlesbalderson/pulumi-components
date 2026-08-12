package vpc

import (
	"fmt"
	"strings"
)

// NAT gateway strategies.
//
// infer does not synthesise enums from Go string constants, so the schema type is a
// plain string. These constants are the canonical spellings; parsing is
// case-insensitive, matching the precedent set by awsx.ec2.Vpc.
const (
	// NatGatewayStrategyNone creates no NAT gateways. This is the zero value.
	// Terraform: enable_nat_gateway = false.
	NatGatewayStrategyNone = "None"

	// NatGatewayStrategySingle creates one NAT gateway in the first public subnet,
	// shared by every private subnet. Cheapest, but a single-AZ failure domain and
	// cross-AZ data transfer charges. Terraform: single_nat_gateway = true.
	NatGatewayStrategySingle = "Single"

	// NatGatewayStrategyOnePerAz creates one NAT gateway per availability zone.
	// Terraform: one_nat_gateway_per_az = true.
	NatGatewayStrategyOnePerAz = "OnePerAz"

	// NatGatewayStrategyPerSubnet creates one NAT gateway per subnet row, where the row
	// count is maxSubnetLength. Terraform: enable_nat_gateway = true with both other
	// booleans false.
	NatGatewayStrategyPerSubnet = "PerSubnet"

	// NatGatewayStrategyRegional creates a single AWS regional NAT gateway attached to
	// the VPC rather than to a subnet. AWS expands it across availability zones
	// automatically. No Terraform equivalent — the upstream module declined this
	// feature twice (issues #1269 and #1281).
	NatGatewayStrategyRegional = "Regional"
)

// natGatewayStrategyAliases maps lower-cased user input to canonical strategy names.
var natGatewayStrategyAliases = map[string]string{
	"":          NatGatewayStrategyNone,
	"none":      NatGatewayStrategyNone,
	"single":    NatGatewayStrategySingle,
	"oneperaz":  NatGatewayStrategyOnePerAz,
	"persubnet": NatGatewayStrategyPerSubnet,
	"regional":  NatGatewayStrategyRegional,
}

// parseNatGatewayStrategy canonicalises a user-supplied strategy string.
//
// The empty string maps to None rather than PerSubnet deliberately. If it defaulted to
// PerSubnet, a user who set only natGateway.tags would silently provision one NAT
// gateway per subnet at roughly $32/month each. Upstream defaults enable_nat_gateway to
// false for the same reason; PerSubnet must be asked for explicitly.
func parseNatGatewayStrategy(s string) (string, error) {
	if canonical, ok := natGatewayStrategyAliases[strings.ToLower(strings.TrimSpace(s))]; ok {
		return canonical, nil
	}
	return "", fmt.Errorf(
		"unknown natGateway.strategy %q; valid values are "+
			"%q (terraform: enable_nat_gateway = false), "+
			"%q (terraform: single_nat_gateway = true), "+
			"%q (terraform: one_nat_gateway_per_az = true), "+
			"%q (terraform: enable_nat_gateway = true with both other booleans false), "+
			"and %q (AWS regional NAT gateway; no terraform equivalent)",
		s,
		NatGatewayStrategyNone, NatGatewayStrategySingle, NatGatewayStrategyOnePerAz,
		NatGatewayStrategyPerSubnet, NatGatewayStrategyRegional)
}

// natGatewayCount is upstream's local.nat_gateway_count, extended with Regional.
//
//	nat_gateway_count = var.single_nat_gateway ? 1
//	                  : var.one_nat_gateway_per_az ? length(var.azs)
//	                  : local.max_subnet_length
//
// Note the upstream precedence: single_nat_gateway wins over one_nat_gateway_per_az.
// The strategy enum makes that precedence explicit rather than implicit.
func natGatewayCount(strategy string, azCount, maxSubnetLength int) int {
	switch strategy {
	case NatGatewayStrategySingle, NatGatewayStrategyRegional:
		return 1
	case NatGatewayStrategyOnePerAz:
		return azCount
	case NatGatewayStrategyPerSubnet:
		return maxSubnetLength
	default: // None
		return 0
	}
}

// privateRouteTableCount is upstream's aws_route_table.private count.
//
// Upstream ties this to local.nat_gateway_count, so the two are the same number there.
// Regional is the first strategy where they diverge: one gateway serves every zone, but
// we keep per-AZ private route tables regardless.
//
// Collapsing Regional to a single route table would be a one-way door. Users attach
// things to per-AZ route tables — gateway VPC endpoint associations, per-AZ Transit
// Gateway and peering routes, out-of-band routes managed in other stacks — and
// collapsing destroys all of it on what the user believes is a NAT-only change.
// Switching back would be a second destructive reshape. Route tables are free; the only
// cost of keeping maxSubnetLength of them is that many routes pointing at one gateway.
//
// Note this is computed regardless of whether NAT is enabled: upstream creates private
// route tables even with enable_nat_gateway = false.
func privateRouteTableCount(strategy string, azCount, maxSubnetLength int) int {
	switch strategy {
	case NatGatewayStrategySingle:
		return 1
	case NatGatewayStrategyOnePerAz:
		return azCount
	default: // None, PerSubnet, Regional
		return maxSubnetLength
	}
}

// natResourceName derives the Name tag for a NAT gateway and its Elastic IP.
//
// Under PerSubnet there can be more gateways than availability zones, in which case
// zoneName appends an occurrence number so distinct gateways never share a Name tag.
func natResourceName(vpcName, strategy string, azs []string, index int) string {
	if strategy == NatGatewayStrategyRegional {
		// A regional gateway spans zones, so an AZ suffix would be actively misleading.
		return vpcName
	}
	return zoneName(vpcName, azs, natIndex(strategy, index))
}

// natIndex mirrors upstream's `var.single_nat_gateway ? 0 : count.index`, used to pick
// both the AZ for the Name tag and the public subnet the gateway lands in.
func natIndex(strategy string, index int) int {
	if strategy == NatGatewayStrategySingle {
		return 0
	}
	return index
}

// requiresPublicSubnet reports whether the strategy needs a public subnet to place NAT
// gateways in. Regional does not: it attaches to the VPC and gets its own AWS-managed
// route table. Being able to run a VPC with no public subnets and still have egress is
// the headline benefit of regional NAT.
func requiresPublicSubnet(strategy string) bool {
	switch strategy {
	case NatGatewayStrategySingle, NatGatewayStrategyOnePerAz, NatGatewayStrategyPerSubnet:
		return true
	default:
		return false
	}
}

// requiresInternetGateway reports whether the strategy needs an internet gateway.
//
// Regional does: its AWS-managed route table is pre-configured with a default route to
// the VPC's internet gateway. Without one, everything provisions successfully and
// nothing reaches the internet.
func requiresInternetGateway(strategy string) bool {
	return strategy != NatGatewayStrategyNone
}
