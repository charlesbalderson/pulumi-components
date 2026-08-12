package vpc

import (
	"reflect"
	"strings"
	"testing"
)

const (
	typeNetworkAcl     = "aws:ec2/networkAcl:NetworkAcl"
	typeNetworkAclRule = "aws:ec2/networkAclRule:NetworkAclRule"
	typeDbSubnetGroup  = "aws:rds/subnetGroup:SubnetGroup"
	typeRedshiftGroup  = "aws:redshift/subnetGroup:SubnetGroup"
	typeElasticacheGrp = "aws:elasticache/subnetGroup:SubnetGroup"
	typeEgressOnlyIgw  = "aws:ec2/egressOnlyInternetGateway:EgressOnlyInternetGateway"
	typeVpnGateway     = "aws:ec2/vpnGateway:VpnGateway"
	typeVpnPropagation = "aws:ec2/vpnGatewayRoutePropagation:VpnGatewayRoutePropagation"
	typeCustomerGw     = "aws:ec2/customerGateway:CustomerGateway"
	typeDhcpOptions    = "aws:ec2/vpcDhcpOptions:VpcDhcpOptions"
	typeSecondaryCidr  = "aws:ec2/vpcIpv4CidrBlockAssociation:VpcIpv4CidrBlockAssociation"
	typeDefaultSg      = "aws:ec2/defaultSecurityGroup:DefaultSecurityGroup"
	typeDefaultAcl     = "aws:ec2/defaultNetworkAcl:DefaultNetworkAcl"
	typeDefaultRt      = "aws:ec2/defaultRouteTable:DefaultRouteTable"
)

func twoAzs() []string { return []string{"eu-west-1a", "eu-west-1b"} }

// TestDataTierSubnets covers the five subnet types added beyond public and private.
func TestDataTierSubnets(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name:    "test",
		Azs:     twoAzs(),
		Private: &PrivateSubnetSpec{Cidrs: []string{"10.0.1.0/24", "10.0.2.0/24"}},
		Database: &DatabaseSubnetSpec{
			Cidrs: []string{"10.0.10.0/24", "10.0.11.0/24"},
		},
		Redshift: &RedshiftSubnetSpec{
			Cidrs: []string{"10.0.20.0/24", "10.0.21.0/24"},
		},
		Elasticache: &ElasticacheSubnetSpec{
			Cidrs: []string{"10.0.30.0/24", "10.0.31.0/24"},
		},
		Intra: &IntraSubnetSpec{
			Cidrs: []string{"10.0.40.0/24", "10.0.41.0/24"},
		},
	})

	// 2 private + 2 database + 2 redshift + 2 elasticache + 2 intra.
	if got := rec.countOf(typeSubnet); got != 10 {
		t.Errorf("subnets = %d, want 10", got)
	}
	// Subnet groups default to created.
	for name, token := range map[string]string{
		"DB":          typeDbSubnetGroup,
		"Redshift":    typeRedshiftGroup,
		"ElastiCache": typeElasticacheGrp,
	} {
		if got := rec.countOf(token); got != 1 {
			t.Errorf("%s subnet groups = %d, want 1", name, got)
		}
	}
	// Private tables (2) plus one shared intra table. The data tiers share the private
	// tables since none asked for their own.
	if got := rec.countOf(typeRouteTable); got != 3 {
		t.Errorf("route tables = %d, want 3 (2 private + 1 intra)", got)
	}
	// Every subnet is associated exactly once.
	if got := rec.countOf(typeRtAssoc); got != 10 {
		t.Errorf("route table associations = %d, want 10", got)
	}
}

// TestIntraSubnetsNeverGetNatRoutes pins the defining property of intra subnets: they are
// isolated, and their counts must not influence NAT sizing either.
func TestIntraSubnetsNeverGetNatRoutes(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name:   "test",
		Azs:    twoAzs(),
		Public: &PublicSubnetSpec{Cidrs: []string{"10.0.101.0/24", "10.0.102.0/24"}},
		Private: &PrivateSubnetSpec{
			Cidrs: []string{"10.0.1.0/24", "10.0.2.0/24"},
		},
		Intra: &IntraSubnetSpec{
			// Deliberately more intra subnets than anything else. If intra counted
			// towards maxSubnetLength this would inflate the NAT gateway count.
			Cidrs: []string{"10.0.40.0/24", "10.0.41.0/24", "10.0.42.0/24", "10.0.43.0/24"},
		},
		NatGateway: &NatGatewaySpec{Strategy: NatGatewayStrategyPerSubnet},
	})

	if got := rec.countOf(typeNatGateway); got != 2 {
		t.Errorf("NAT gateways = %d, want 2; intra subnets must not affect NAT sizing", got)
	}

	// Routes: 1 public internet route + 2 private NAT routes. Nothing for intra.
	if got := rec.countOf(typeRoute); got != 3 {
		t.Errorf("routes = %d, want 3; intra subnets must get no routes of their own", got)
	}
}

func TestDatabaseSubnetsWithDedicatedRouteTableAndNat(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name:    "test",
		Azs:     twoAzs(),
		Public:  &PublicSubnetSpec{Cidrs: []string{"10.0.101.0/24", "10.0.102.0/24"}},
		Private: &PrivateSubnetSpec{Cidrs: []string{"10.0.1.0/24", "10.0.2.0/24"}},
		Database: &DatabaseSubnetSpec{
			Cidrs:                 []string{"10.0.10.0/24", "10.0.11.0/24"},
			CreateRouteTable:      true,
			CreateNatGatewayRoute: true,
		},
		NatGateway: &NatGatewaySpec{Strategy: NatGatewayStrategyOnePerAz},
	})

	// 1 public + 2 private + 2 database.
	if got := rec.countOf(typeRouteTable); got != 5 {
		t.Errorf("route tables = %d, want 5", got)
	}
	// 1 public internet + 2 private NAT + 2 database NAT.
	if got := rec.countOf(typeRoute); got != 5 {
		t.Errorf("routes = %d, want 5", got)
	}
}

// TestDatabaseNatRouteWinsOverInternetRoute pins the precedence between the two mutually
// exclusive database routing options.
func TestDatabaseNatRouteWinsOverInternetRoute(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name:    "test",
		Azs:     twoAzs(),
		Public:  &PublicSubnetSpec{Cidrs: []string{"10.0.101.0/24", "10.0.102.0/24"}},
		Private: &PrivateSubnetSpec{Cidrs: []string{"10.0.1.0/24", "10.0.2.0/24"}},
		Database: &DatabaseSubnetSpec{
			Cidrs:                      []string{"10.0.10.0/24", "10.0.11.0/24"},
			CreateRouteTable:           true,
			CreateNatGatewayRoute:      true,
			CreateInternetGatewayRoute: true,
		},
		NatGateway: &NatGatewaySpec{Strategy: NatGatewayStrategySingle},
	})

	var natRoutes, igwRoutes int
	for _, res := range rec.resources {
		if res.TypeToken != typeRoute || !strings.Contains(res.Name, "database") {
			continue
		}
		if res.Inputs["natGatewayId"].HasValue() {
			natRoutes++
		}
		if res.Inputs["gatewayId"].HasValue() {
			igwRoutes++
		}
	}

	if natRoutes == 0 {
		t.Error("expected the database subnets to route through the NAT gateway")
	}
	if igwRoutes != 0 {
		t.Errorf("expected no database internet gateway route when NAT routing is also "+
			"requested, got %d", igwRoutes)
	}
}

func TestSubnetGroupsCanBeDisabled(t *testing.T) {
	t.Parallel()

	no := false
	rec := buildGraph(t, &VpcArgs{
		Name:     "test",
		Azs:      twoAzs(),
		Private:  &PrivateSubnetSpec{Cidrs: []string{"10.0.1.0/24", "10.0.2.0/24"}},
		Database: &DatabaseSubnetSpec{Cidrs: []string{"10.0.10.0/24"}, CreateSubnetGroup: &no},
	})

	if got := rec.countOf(typeDbSubnetGroup); got != 0 {
		t.Errorf("DB subnet groups = %d, want 0", got)
	}
}

func TestRedshiftCanUsePublicRouteTables(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name:     "test",
		Azs:      twoAzs(),
		Public:   &PublicSubnetSpec{Cidrs: []string{"10.0.101.0/24", "10.0.102.0/24"}},
		Private:  &PrivateSubnetSpec{Cidrs: []string{"10.0.1.0/24", "10.0.2.0/24"}},
		Redshift: &RedshiftSubnetSpec{Cidrs: []string{"10.0.20.0/24"}, EnablePublic: true},
	})

	// The Redshift subnet should associate with the single public route table, which is
	// created first and so is the only table with a public internet route.
	if got := rec.countOf(typeRtAssoc); got != 5 {
		t.Errorf("route table associations = %d, want 5", got)
	}
}

func TestOutpostSubnetsShareOneZoneAndPrivateRouteTables(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name:    "test",
		Azs:     twoAzs(),
		Private: &PrivateSubnetSpec{Cidrs: []string{"10.0.1.0/24", "10.0.2.0/24"}},
		Outpost: &OutpostSubnetSpec{
			Cidrs:      []string{"10.0.50.0/24", "10.0.51.0/24"},
			OutpostAz:  "eu-west-1a",
			OutpostArn: "arn:aws:outposts:eu-west-1:123456789012:outpost/op-1234",
		},
	})

	var outpostSubnets int
	for _, res := range rec.resources {
		if res.TypeToken != typeSubnet || !strings.Contains(res.Name, "outpost") {
			continue
		}
		outpostSubnets++
		// All outpost subnets sit in the Outpost's single zone, not the VPC's az list.
		if got := res.Inputs["availabilityZone"].StringValue(); got != "eu-west-1a" {
			t.Errorf("outpost subnet availabilityZone = %q, want eu-west-1a", got)
		}
		if !res.Inputs["outpostArn"].HasValue() {
			t.Error("outpost subnets should carry the Outpost ARN")
		}
	}
	if outpostSubnets != 2 {
		t.Errorf("outpost subnets = %d, want 2", outpostSubnets)
	}

	// Only the two private tables; outpost subnets have none of their own.
	if got := rec.countOf(typeRouteTable); got != 2 {
		t.Errorf("route tables = %d, want 2", got)
	}
}

func TestNetworkAcls(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name: "test",
		Azs:  twoAzs(),
		Private: &PrivateSubnetSpec{
			Cidrs: []string{"10.0.1.0/24", "10.0.2.0/24"},
			NetworkAcl: &NetworkAclSpec{
				InboundRules: []NetworkAclRule{
					{RuleNumber: 100, Action: "allow", Protocol: "-1", CidrBlock: "0.0.0.0/0"},
				},
				OutboundRules: []NetworkAclRule{
					{RuleNumber: 100, Action: "allow", Protocol: "-1", CidrBlock: "0.0.0.0/0"},
					{RuleNumber: 110, Action: "deny", Protocol: "6", FromPort: 25, ToPort: 25,
						CidrBlock: "0.0.0.0/0"},
				},
			},
		},
	})

	if got := rec.countOf(typeNetworkAcl); got != 1 {
		t.Errorf("network ACLs = %d, want 1", got)
	}
	if got := rec.countOf(typeNetworkAclRule); got != 3 {
		t.Errorf("network ACL rules = %d, want 3", got)
	}

	// Port ranges must be omitted for protocol -1; AWS rejects them.
	for _, res := range rec.resources {
		if res.TypeToken != typeNetworkAclRule {
			continue
		}
		if res.Inputs["protocol"].StringValue() == "-1" && res.Inputs["fromPort"].HasValue() {
			t.Error("fromPort must not be set when protocol is -1")
		}
	}
}

func TestDefaultResourceAdoption(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name:    "test",
		Azs:     twoAzs(),
		Private: &PrivateSubnetSpec{Cidrs: []string{"10.0.1.0/24"}},
		Defaults: &DefaultResourcesSpec{
			// No rules: the point of adopting the default security group is usually to
			// revoke its permissive defaults.
			SecurityGroup: &DefaultSecurityGroupSpec{Manage: true},
			NetworkAcl: &DefaultNetworkAclSpec{
				Manage: true,
				InboundRules: []NetworkAclRule{
					{RuleNumber: 100, Action: "allow", Protocol: "icmp", CidrBlock: "0.0.0.0/0",
						IcmpType: 8, IcmpCode: 0},
				},
				OutboundRules: []NetworkAclRule{
					{RuleNumber: 100, Action: "allow", Protocol: "icmp", CidrBlock: "0.0.0.0/0",
						IcmpType: 0, IcmpCode: 3},
				},
			},
			RouteTable: &DefaultRouteTableSpec{Manage: true},
		},
	})

	for name, token := range map[string]string{
		"default security group": typeDefaultSg,
		"default network ACL":    typeDefaultAcl,
		"default route table":    typeDefaultRt,
	} {
		if got := rec.countOf(token); got != 1 {
			t.Errorf("%s adoptions = %d, want 1", name, got)
		}
	}

	for _, res := range rec.resources {
		if res.TypeToken != typeDefaultAcl {
			continue
		}
		ingress := res.Inputs["ingress"].ArrayValue()[0].ObjectValue()
		if got := ingress["icmpType"].NumberValue(); got != 8 {
			t.Errorf("default ACL ingress ICMP type = %v, want 8", got)
		}
		egress := res.Inputs["egress"].ArrayValue()[0].ObjectValue()
		if got := egress["icmpCode"].NumberValue(); got != 3 {
			t.Errorf("default ACL egress ICMP code = %v, want 3", got)
		}
	}
}

func TestDefaultResourcesNotAdoptedUnlessAsked(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name:    "test",
		Azs:     twoAzs(),
		Private: &PrivateSubnetSpec{Cidrs: []string{"10.0.1.0/24"}},
	})

	for _, token := range []string{typeDefaultSg, typeDefaultAcl, typeDefaultRt} {
		if got := rec.countOf(token); got != 0 {
			t.Errorf("%s should not be adopted by default, got %d", token, got)
		}
	}
}

func TestIpv6EnablesEgressOnlyGatewayAndDns64(t *testing.T) {
	t.Parallel()

	yes := true
	rec := buildGraph(t, &VpcArgs{
		Name: "test",
		Azs:  twoAzs(),
		Ipv6: &Ipv6Spec{Enabled: true},
		Public: &PublicSubnetSpec{
			Cidrs:        []string{"10.0.101.0/24", "10.0.102.0/24"},
			Ipv6Prefixes: []int{0, 1},
		},
		Private: &PrivateSubnetSpec{
			Cidrs:        []string{"10.0.1.0/24", "10.0.2.0/24"},
			Ipv6Prefixes: []int{2, 3},
			EnableDns64:  &yes,
		},
		NatGateway: &NatGatewaySpec{Strategy: NatGatewayStrategyOnePerAz},
	})

	if got := rec.countOf(typeEgressOnlyIgw); got != 1 {
		t.Errorf("egress-only internet gateways = %d, want 1", got)
	}

	// 1 public IPv4 internet + 1 public IPv6 internet + 2 private NAT +
	// 2 IPv6 egress + 2 DNS64.
	if got := rec.countOf(typeRoute); got != 8 {
		t.Errorf("routes = %d, want 8", got)
	}

	var publicIpv6Routes int
	for _, res := range rec.resources {
		if res.TypeToken != typeRoute {
			continue
		}
		destination := res.Inputs["destinationIpv6CidrBlock"]
		if destination.HasValue() && destination.StringValue() == "::/0" &&
			res.Inputs["gatewayId"].HasValue() {
			publicIpv6Routes++
		}
	}
	if publicIpv6Routes != 1 {
		t.Errorf("public IPv6 internet routes = %d, want 1", publicIpv6Routes)
	}

	// The VPC must request an Amazon-provided IPv6 block.
	for _, res := range rec.resources {
		if res.TypeToken == "aws:ec2/vpc:Vpc" {
			if !res.Inputs["assignGeneratedIpv6CidrBlock"].HasValue() {
				t.Error("expected the VPC to request an Amazon-provided IPv6 CIDR block")
			}
		}
	}
}

func TestNoEgressOnlyGatewayWithoutIpv6(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name:    "test",
		Azs:     twoAzs(),
		Private: &PrivateSubnetSpec{Cidrs: []string{"10.0.1.0/24"}},
	})

	if got := rec.countOf(typeEgressOnlyIgw); got != 0 {
		t.Errorf("egress-only internet gateways = %d, want 0 without IPv6", got)
	}
}

func TestIpv6NativeSubnetsHaveNoIpv4Cidr(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name: "test",
		Azs:  twoAzs(),
		Ipv6: &Ipv6Spec{Enabled: true},
		Private: &PrivateSubnetSpec{
			Cidrs:        []string{"10.0.1.0/24", "10.0.2.0/24"},
			Ipv6Prefixes: []int{0, 1},
			Ipv6Native:   true,
		},
	})

	for _, res := range rec.resources {
		if res.TypeToken != typeSubnet {
			continue
		}
		if res.Inputs["cidrBlock"].HasValue() {
			t.Error("an IPv6-native subnet must not carry an IPv4 CIDR block")
		}
		if !res.Inputs["ipv6Native"].HasValue() {
			t.Error("expected ipv6Native to be set")
		}
	}
}

func TestSecondaryCidrBlocksAndDhcpOptions(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name:                "test",
		Azs:                 twoAzs(),
		SecondaryCidrBlocks: []string{"10.1.0.0/16", "10.2.0.0/16"},
		DhcpOptions: &DhcpOptionsSpec{
			DomainName: "internal.example.com",
			NtpServers: []string{"169.254.169.123"},
		},
		Private: &PrivateSubnetSpec{Cidrs: []string{"10.0.1.0/24"}},
	})

	if got := rec.countOf(typeSecondaryCidr); got != 2 {
		t.Errorf("secondary CIDR associations = %d, want 2", got)
	}
	if got := rec.countOf(typeDhcpOptions); got != 1 {
		t.Errorf("DHCP option sets = %d, want 1", got)
	}
}

func TestIpamPoolReplacesExplicitCidr(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name: "test",
		Cidr: "10.0.0.0/16",
		Azs:  twoAzs(),
		Ipam: &IpamSpec{Ipv4PoolId: "ipam-pool-123", Ipv4NetmaskLength: 16},
	})

	for _, res := range rec.resources {
		if res.TypeToken != "aws:ec2/vpc:Vpc" {
			continue
		}
		if res.Inputs["cidrBlock"].HasValue() {
			t.Error("cidrBlock must not be set when an IPAM pool is configured")
		}
		if !res.Inputs["ipv4IpamPoolId"].HasValue() {
			t.Error("expected ipv4IpamPoolId to be set")
		}
	}
}

func TestVpnGatewayAndPropagation(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name:    "test",
		Azs:     twoAzs(),
		Private: &PrivateSubnetSpec{Cidrs: []string{"10.0.1.0/24", "10.0.2.0/24"}},
		VpnGateway: &VpnGatewaySpec{
			Create:                        true,
			PropagateToPrivateRouteTables: true,
		},
		CustomerGateways: map[string]CustomerGatewaySpec{
			"london": {IpAddress: "203.0.113.1", BgpAsn: 65001},
		},
	})

	if got := rec.countOf(typeVpnGateway); got != 1 {
		t.Errorf("VPN gateways = %d, want 1", got)
	}
	// One propagation per private route table.
	if got := rec.countOf(typeVpnPropagation); got != 2 {
		t.Errorf("route propagations = %d, want 2", got)
	}
	if got := rec.countOf(typeCustomerGw); got != 1 {
		t.Errorf("customer gateways = %d, want 1", got)
	}
}

func TestCustomerGatewayKeysAreStable(t *testing.T) {
	t.Parallel()

	gateways := map[string]CustomerGatewaySpec{
		"zurich": {IpAddress: "203.0.113.3"},
		"london": {IpAddress: "203.0.113.1"},
		"berlin": {IpAddress: "203.0.113.2"},
	}
	want := []string{"berlin", "london", "zurich"}
	if got := sortedCustomerGatewayKeys(gateways); !reflect.DeepEqual(got, want) {
		t.Fatalf("customer gateway keys = %v, want %v", got, want)
	}
}

func TestSubnetNameOverrides(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name: "test",
		Azs:  twoAzs(),
		Private: &PrivateSubnetSpec{
			Cidrs: []string{"10.0.1.0/24", "10.0.2.0/24"},
			// Deliberately shorter than cidrs: the second subnet falls through to the
			// generated name.
			Names: []string{"custom-first"},
		},
	})

	var names []string
	for _, res := range rec.resources {
		if res.TypeToken != typeSubnet {
			continue
		}
		names = append(names, res.Inputs["tags"].ObjectValue()["Name"].StringValue())
	}

	var sawCustom, sawGenerated bool
	for _, n := range names {
		if n == "custom-first" {
			sawCustom = true
		}
		if n == "test-private-eu-west-1b" {
			sawGenerated = true
		}
	}
	if !sawCustom {
		t.Errorf("expected the name override to be used, got %v", names)
	}
	if !sawGenerated {
		t.Errorf("expected a short override list to fall through to generated names, got %v", names)
	}
}

// TestNameTagsAreUniqueWithinEachResourceType is the user-facing guarantee behind
// zoneName: no two resources OF THE SAME TYPE share a Name tag, however lopsided the
// subnet-to-zone ratio.
//
// Uniqueness is scoped per resource type on purpose. A subnet and a route table sharing
// "vpc-private-eu-west-1a" is conventional and unambiguous — the console and cost
// allocation both scope by resource type. Two NAT gateways sharing a name is not, and
// that is what the upstream Terraform module produces once there are more gateways than
// zones.
//
// The configuration below is deliberately awkward — five subnets over three zones, with
// more NAT gateways than zones — because that is exactly where upstream collides.
func TestNameTagsAreUniqueWithinEachResourceType(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name: "test",
		Azs:  []string{"eu-west-1a", "eu-west-1b", "eu-west-1c"},
		Public: &PublicSubnetSpec{
			Cidrs: []string{
				"10.0.101.0/24", "10.0.102.0/24", "10.0.103.0/24",
				"10.0.104.0/24", "10.0.105.0/24",
			},
			CreateMultipleRouteTables: true,
		},
		Private: &PrivateSubnetSpec{
			Cidrs: []string{
				"10.0.1.0/24", "10.0.2.0/24", "10.0.3.0/24", "10.0.4.0/24", "10.0.5.0/24",
			},
		},
		Intra: &IntraSubnetSpec{
			Cidrs:                     []string{"10.0.40.0/24", "10.0.41.0/24", "10.0.42.0/24", "10.0.43.0/24"},
			CreateMultipleRouteTables: true,
		},
		// Five NAT gateways over three zones.
		NatGateway: &NatGatewaySpec{Strategy: NatGatewayStrategyPerSubnet},
	})

	// keyed by resource type, then by Name tag.
	seen := map[string]map[string]string{}
	total := 0

	for _, res := range rec.resources {
		tags := res.Inputs["tags"]
		if !tags.HasValue() || !tags.IsObject() {
			continue
		}
		name := tags.ObjectValue()["Name"]
		if !name.HasValue() {
			continue
		}
		n := name.StringValue()
		total++

		if seen[res.TypeToken] == nil {
			seen[res.TypeToken] = map[string]string{}
		}
		if prev, dup := seen[res.TypeToken][n]; dup {
			t.Errorf("%s resources %q and %q share the Name tag %q",
				res.TypeToken, prev, res.Name, n)
		}
		seen[res.TypeToken][n] = res.Name
	}

	if total < 20 {
		t.Errorf("expected many named resources, only saw %d; the test may not be exercising much",
			total)
	}
}
