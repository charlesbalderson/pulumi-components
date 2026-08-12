package vpc

import "github.com/pulumi/pulumi-go-provider/infer"

// The seven subnet types each declare their common fields explicitly rather than sharing
// them through an embedded struct. infer emits embedded fields into the schema but never
// unmarshals them back, so their values are silently lost — see docs/decisions.md and
// TestArgsTypesDoNotUseEmbedding.
//
// The repetition is the price of a flat consumer surface: public.cidrs rather than
// public.common.cidrs, in every target language.

// PublicSubnetSpec configures the VPC's public subnets.
type PublicSubnetSpec struct {
	// Cidrs are the subnet CIDR blocks, one per availability zone.
	Cidrs []string `pulumi:"cidrs,optional"`

	// Names overrides the generated Name tag per subnet. May be shorter than Cidrs;
	// subnets past the end of this list fall back to the generated name.
	Names []string `pulumi:"names,optional"`

	// Suffix is inserted into the generated Name tag: <vpcName>-<suffix>-<az>.
	Suffix string `pulumi:"suffix,optional"`

	Tags           map[string]string            `pulumi:"tags,optional"`
	TagsPerAz      map[string]map[string]string `pulumi:"tagsPerAz,optional"`
	RouteTableTags map[string]string            `pulumi:"routeTableTags,optional"`

	// MapPublicIpOnLaunch auto-assigns a public IPv4 address to instances launched here.
	MapPublicIpOnLaunch bool `pulumi:"mapPublicIpOnLaunch,optional"`

	// CreateMultipleRouteTables creates one route table per public subnet instead of a
	// single shared one.
	CreateMultipleRouteTables bool `pulumi:"createMultipleRouteTables,optional"`

	NetworkAcl *NetworkAclSpec `pulumi:"networkAcl,optional"`

	// Ipv6Prefixes are /64 indices carved out of the VPC's /56, one per subnet.
	Ipv6Prefixes []int `pulumi:"ipv6Prefixes,optional"`

	// AssignIpv6AddressOnCreation gives instances an IPv6 address automatically.
	AssignIpv6AddressOnCreation bool `pulumi:"assignIpv6AddressOnCreation,optional"`

	// Ipv6Native makes these IPv6-only subnets, with no IPv4 CIDR at all.
	Ipv6Native bool `pulumi:"ipv6Native,optional"`

	// EnableDns64 synthesises AAAA records for IPv4-only destinations. Defaults to true
	// when IPv6 is enabled.
	EnableDns64 *bool `pulumi:"enableDns64,optional"`
}

// Annotate describes the public subnet inputs and their defaults.
func (s *PublicSubnetSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Cidrs, "Subnet CIDR blocks, one per availability zone.")
	a.Describe(&s.Names, "Overrides the generated Name tag per subnet. May be shorter than "+
		"cidrs; subnets past the end of this list fall back to the generated name.")
	a.Describe(&s.Suffix, "Inserted into the generated Name tag: <vpcName>-<suffix>-<az>.")
	a.SetDefault(&s.Suffix, "public")
	a.Describe(&s.Tags, "Additional tags for the public subnets.")
	a.Describe(&s.TagsPerAz, "Additional tags applied only to subnets in the keyed availability zone.")
	a.Describe(&s.RouteTableTags, "Additional tags for the public route tables.")
	a.Describe(&s.MapPublicIpOnLaunch, "Auto-assign a public IPv4 address on launch.")
	a.Describe(&s.CreateMultipleRouteTables, "Create one route table per public subnet instead "+
		"of a single shared one.")
	a.Describe(&s.NetworkAcl, "Dedicated network ACL for the public subnets.")
	a.Describe(&s.Ipv6Prefixes, "/64 indices carved out of the VPC's /56, one per subnet.")
	a.Describe(&s.AssignIpv6AddressOnCreation, "Give instances an IPv6 address automatically.")
	a.Describe(&s.Ipv6Native, "Make these IPv6-only subnets, with no IPv4 CIDR.")
	a.Describe(&s.EnableDns64, "Synthesise AAAA records for IPv4-only destinations. Defaults to true when IPv6 is enabled.")
}

// PrivateSubnetSpec configures the VPC's private subnets.
type PrivateSubnetSpec struct {
	Cidrs          []string                     `pulumi:"cidrs,optional"`
	Names          []string                     `pulumi:"names,optional"`
	Suffix         string                       `pulumi:"suffix,optional"`
	Tags           map[string]string            `pulumi:"tags,optional"`
	TagsPerAz      map[string]map[string]string `pulumi:"tagsPerAz,optional"`
	RouteTableTags map[string]string            `pulumi:"routeTableTags,optional"`
	NetworkAcl     *NetworkAclSpec              `pulumi:"networkAcl,optional"`

	// Ipv6Prefixes are /64 indices carved out of the VPC's /56, one per subnet.
	Ipv6Prefixes []int `pulumi:"ipv6Prefixes,optional"`

	// AssignIpv6AddressOnCreation gives instances an IPv6 address automatically.
	AssignIpv6AddressOnCreation bool `pulumi:"assignIpv6AddressOnCreation,optional"`

	// Ipv6Native makes these IPv6-only subnets, with no IPv4 CIDR at all.
	Ipv6Native bool `pulumi:"ipv6Native,optional"`

	// EnableDns64 synthesises AAAA records for IPv4-only destinations. Defaults to true
	// when IPv6 is enabled.
	EnableDns64 *bool `pulumi:"enableDns64,optional"`
}

// Annotate describes the private subnet inputs and their defaults.
func (s *PrivateSubnetSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Cidrs, "Subnet CIDR blocks, one per availability zone.")
	a.Describe(&s.Names, "Overrides the generated Name tag per subnet. May be shorter than "+
		"cidrs; subnets past the end of this list fall back to the generated name.")
	a.Describe(&s.Suffix, "Inserted into the generated Name tag: <vpcName>-<suffix>-<az>.")
	a.SetDefault(&s.Suffix, "private")
	a.Describe(&s.Tags, "Additional tags for the private subnets.")
	a.Describe(&s.TagsPerAz, "Additional tags applied only to subnets in the keyed availability zone.")
	a.Describe(&s.RouteTableTags, "Additional tags for the private route tables.")
	a.Describe(&s.NetworkAcl, "Dedicated network ACL for the private subnets.")
	a.Describe(&s.Ipv6Prefixes, "/64 indices carved out of the VPC's /56, one per subnet.")
	a.Describe(&s.AssignIpv6AddressOnCreation, "Give instances an IPv6 address automatically.")
	a.Describe(&s.Ipv6Native, "Make these IPv6-only subnets, with no IPv4 CIDR.")
	a.Describe(&s.EnableDns64, "Synthesise AAAA records for IPv4-only destinations. Defaults to true when IPv6 is enabled.")
}

// DatabaseSubnetSpec configures subnets for RDS and friends, optionally with their own
// route table and an aws_db_subnet_group.
type DatabaseSubnetSpec struct {
	Cidrs          []string          `pulumi:"cidrs,optional"`
	Names          []string          `pulumi:"names,optional"`
	Suffix         string            `pulumi:"suffix,optional"`
	Tags           map[string]string `pulumi:"tags,optional"`
	RouteTableTags map[string]string `pulumi:"routeTableTags,optional"`
	NetworkAcl     *NetworkAclSpec   `pulumi:"networkAcl,optional"`

	// CreateSubnetGroup creates an RDS DB subnet group. Defaults to true.
	CreateSubnetGroup *bool             `pulumi:"createSubnetGroup,optional"`
	SubnetGroupName   string            `pulumi:"subnetGroupName,optional"`
	SubnetGroupTags   map[string]string `pulumi:"subnetGroupTags,optional"`

	// CreateRouteTable gives the database subnets their own route tables instead of
	// sharing the private ones.
	CreateRouteTable bool `pulumi:"createRouteTable,optional"`

	// CreateInternetGatewayRoute makes the database subnets publicly reachable. Mutually
	// exclusive with CreateNatGatewayRoute, which takes precedence upstream.
	CreateInternetGatewayRoute bool `pulumi:"createInternetGatewayRoute,optional"`

	// CreateNatGatewayRoute gives the database subnets egress via the NAT gateways.
	CreateNatGatewayRoute bool `pulumi:"createNatGatewayRoute,optional"`

	// Ipv6Prefixes are /64 indices carved out of the VPC's /56, one per subnet.
	Ipv6Prefixes []int `pulumi:"ipv6Prefixes,optional"`

	// AssignIpv6AddressOnCreation gives instances an IPv6 address automatically.
	AssignIpv6AddressOnCreation bool `pulumi:"assignIpv6AddressOnCreation,optional"`

	// Ipv6Native makes these IPv6-only subnets, with no IPv4 CIDR at all.
	Ipv6Native bool `pulumi:"ipv6Native,optional"`

	// EnableDns64 synthesises AAAA records for IPv4-only destinations. Defaults to true
	// when IPv6 is enabled.
	EnableDns64 *bool `pulumi:"enableDns64,optional"`
}

// Annotate describes the database subnet inputs and their defaults.
func (s *DatabaseSubnetSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Cidrs, "Subnet CIDR blocks, one per availability zone.")
	a.Describe(&s.Names, "Overrides the generated Name tag per subnet.")
	a.Describe(&s.Suffix, "Inserted into the generated Name tag: <vpcName>-<suffix>-<az>.")
	// Upstream's default is "db", not "database".
	a.SetDefault(&s.Suffix, "db")
	a.Describe(&s.Tags, "Additional tags for the database subnets.")
	a.Describe(&s.RouteTableTags, "Additional tags for the database route tables.")
	a.Describe(&s.CreateSubnetGroup, "Create an RDS DB subnet group. Defaults to true.")
	a.Describe(&s.SubnetGroupName, "Name for the DB subnet group. Defaults to the VPC name, lowercased.")
	a.Describe(&s.SubnetGroupTags, "Additional tags for the DB subnet group.")
	a.Describe(&s.CreateRouteTable, "Give the database subnets their own route tables instead "+
		"of sharing the private ones.")
	a.Describe(&s.CreateInternetGatewayRoute, "Route the database subnets to the internet "+
		"gateway, making them publicly reachable. Ignored when createNatGatewayRoute is set.")
	a.Describe(&s.CreateNatGatewayRoute, "Route the database subnets through the NAT gateways.")
	a.Describe(&s.NetworkAcl, "Dedicated network ACL for the database subnets.")
	a.Describe(&s.Ipv6Prefixes, "/64 indices carved out of the VPC's /56, one per subnet.")
	a.Describe(&s.AssignIpv6AddressOnCreation, "Give instances an IPv6 address automatically.")
	a.Describe(&s.Ipv6Native, "Make these IPv6-only subnets, with no IPv4 CIDR.")
	a.Describe(&s.EnableDns64, "Synthesise AAAA records for IPv4-only destinations. Defaults to true when IPv6 is enabled.")
}

// RedshiftSubnetSpec configures subnets for Redshift clusters.
type RedshiftSubnetSpec struct {
	Cidrs          []string          `pulumi:"cidrs,optional"`
	Names          []string          `pulumi:"names,optional"`
	Suffix         string            `pulumi:"suffix,optional"`
	Tags           map[string]string `pulumi:"tags,optional"`
	RouteTableTags map[string]string `pulumi:"routeTableTags,optional"`
	NetworkAcl     *NetworkAclSpec   `pulumi:"networkAcl,optional"`

	CreateSubnetGroup *bool             `pulumi:"createSubnetGroup,optional"`
	SubnetGroupName   string            `pulumi:"subnetGroupName,optional"`
	SubnetGroupTags   map[string]string `pulumi:"subnetGroupTags,optional"`

	// CreateRouteTable gives the Redshift subnets their own route table. Upstream always
	// creates exactly one, never per-AZ.
	CreateRouteTable bool `pulumi:"createRouteTable,optional"`

	// EnablePublic associates the Redshift subnets with the PUBLIC route tables instead
	// of the private ones.
	EnablePublic bool `pulumi:"enablePublic,optional"`

	// Ipv6Prefixes are /64 indices carved out of the VPC's /56, one per subnet.
	Ipv6Prefixes []int `pulumi:"ipv6Prefixes,optional"`

	// AssignIpv6AddressOnCreation gives instances an IPv6 address automatically.
	AssignIpv6AddressOnCreation bool `pulumi:"assignIpv6AddressOnCreation,optional"`

	// Ipv6Native makes these IPv6-only subnets, with no IPv4 CIDR at all.
	Ipv6Native bool `pulumi:"ipv6Native,optional"`

	// EnableDns64 synthesises AAAA records for IPv4-only destinations. Defaults to true
	// when IPv6 is enabled.
	EnableDns64 *bool `pulumi:"enableDns64,optional"`
}

// Annotate describes the Redshift subnet inputs and their defaults.
func (s *RedshiftSubnetSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Cidrs, "Subnet CIDR blocks, one per availability zone.")
	a.Describe(&s.Names, "Overrides the generated Name tag per subnet.")
	a.Describe(&s.Suffix, "Inserted into the generated Name tag: <vpcName>-<suffix>-<az>.")
	a.SetDefault(&s.Suffix, "redshift")
	a.Describe(&s.Tags, "Additional tags for the Redshift subnets.")
	a.Describe(&s.RouteTableTags, "Additional tags for the Redshift route table.")
	a.Describe(&s.CreateSubnetGroup, "Create a Redshift subnet group. Defaults to true.")
	a.Describe(&s.SubnetGroupName, "Name for the Redshift subnet group. Defaults to the VPC name.")
	a.Describe(&s.SubnetGroupTags, "Additional tags for the Redshift subnet group.")
	a.Describe(&s.CreateRouteTable, "Give the Redshift subnets their own route table. Exactly "+
		"one is created, never one per availability zone.")
	a.Describe(&s.EnablePublic, "Associate the Redshift subnets with the public route tables "+
		"instead of the private ones.")
	a.Describe(&s.NetworkAcl, "Dedicated network ACL for the Redshift subnets.")
	a.Describe(&s.Ipv6Prefixes, "/64 indices carved out of the VPC's /56, one per subnet.")
	a.Describe(&s.AssignIpv6AddressOnCreation, "Give instances an IPv6 address automatically.")
	a.Describe(&s.Ipv6Native, "Make these IPv6-only subnets, with no IPv4 CIDR.")
	a.Describe(&s.EnableDns64, "Synthesise AAAA records for IPv4-only destinations. Defaults to true when IPv6 is enabled.")
}

// ElasticacheSubnetSpec configures subnets for ElastiCache clusters.
type ElasticacheSubnetSpec struct {
	Cidrs          []string          `pulumi:"cidrs,optional"`
	Names          []string          `pulumi:"names,optional"`
	Suffix         string            `pulumi:"suffix,optional"`
	Tags           map[string]string `pulumi:"tags,optional"`
	RouteTableTags map[string]string `pulumi:"routeTableTags,optional"`
	NetworkAcl     *NetworkAclSpec   `pulumi:"networkAcl,optional"`

	CreateSubnetGroup *bool             `pulumi:"createSubnetGroup,optional"`
	SubnetGroupName   string            `pulumi:"subnetGroupName,optional"`
	SubnetGroupTags   map[string]string `pulumi:"subnetGroupTags,optional"`

	// CreateRouteTable gives the ElastiCache subnets their own route table. Upstream
	// always creates exactly one.
	CreateRouteTable bool `pulumi:"createRouteTable,optional"`

	// Ipv6Prefixes are /64 indices carved out of the VPC's /56, one per subnet.
	Ipv6Prefixes []int `pulumi:"ipv6Prefixes,optional"`

	// AssignIpv6AddressOnCreation gives instances an IPv6 address automatically.
	AssignIpv6AddressOnCreation bool `pulumi:"assignIpv6AddressOnCreation,optional"`

	// Ipv6Native makes these IPv6-only subnets, with no IPv4 CIDR at all.
	Ipv6Native bool `pulumi:"ipv6Native,optional"`

	// EnableDns64 synthesises AAAA records for IPv4-only destinations. Defaults to true
	// when IPv6 is enabled.
	EnableDns64 *bool `pulumi:"enableDns64,optional"`
}

// Annotate describes the ElastiCache subnet inputs and their defaults.
func (s *ElasticacheSubnetSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Cidrs, "Subnet CIDR blocks, one per availability zone.")
	a.Describe(&s.Names, "Overrides the generated Name tag per subnet.")
	a.Describe(&s.Suffix, "Inserted into the generated Name tag: <vpcName>-<suffix>-<az>.")
	a.SetDefault(&s.Suffix, "elasticache")
	a.Describe(&s.Tags, "Additional tags for the ElastiCache subnets.")
	a.Describe(&s.RouteTableTags, "Additional tags for the ElastiCache route table.")
	a.Describe(&s.CreateSubnetGroup, "Create an ElastiCache subnet group. Defaults to true.")
	a.Describe(&s.SubnetGroupName, "Name for the ElastiCache subnet group. Defaults to the VPC name.")
	a.Describe(&s.SubnetGroupTags, "Additional tags for the ElastiCache subnet group.")
	a.Describe(&s.CreateRouteTable, "Give the ElastiCache subnets their own route table. Exactly "+
		"one is created, never one per availability zone.")
	a.Describe(&s.NetworkAcl, "Dedicated network ACL for the ElastiCache subnets.")
	a.Describe(&s.Ipv6Prefixes, "/64 indices carved out of the VPC's /56, one per subnet.")
	a.Describe(&s.AssignIpv6AddressOnCreation, "Give instances an IPv6 address automatically.")
	a.Describe(&s.Ipv6Native, "Make these IPv6-only subnets, with no IPv4 CIDR.")
	a.Describe(&s.EnableDns64, "Synthesise AAAA records for IPv4-only destinations. Defaults to true when IPv6 is enabled.")
}

// IntraSubnetSpec configures fully isolated subnets.
//
// Intra subnets never receive a NAT route. The canonical use case is Lambda-in-VPC, where
// the function needs VPC networking but no internet egress. Note that intra subnet counts
// are deliberately EXCLUDED from maxSubnetLength, so they never influence how many NAT
// gateways or private route tables are created.
type IntraSubnetSpec struct {
	Cidrs          []string          `pulumi:"cidrs,optional"`
	Names          []string          `pulumi:"names,optional"`
	Suffix         string            `pulumi:"suffix,optional"`
	Tags           map[string]string `pulumi:"tags,optional"`
	RouteTableTags map[string]string `pulumi:"routeTableTags,optional"`
	NetworkAcl     *NetworkAclSpec   `pulumi:"networkAcl,optional"`

	// CreateMultipleRouteTables creates one route table per intra subnet instead of a
	// single shared one.
	CreateMultipleRouteTables bool `pulumi:"createMultipleRouteTables,optional"`

	// Ipv6Prefixes are /64 indices carved out of the VPC's /56, one per subnet.
	Ipv6Prefixes []int `pulumi:"ipv6Prefixes,optional"`

	// AssignIpv6AddressOnCreation gives instances an IPv6 address automatically.
	AssignIpv6AddressOnCreation bool `pulumi:"assignIpv6AddressOnCreation,optional"`

	// Ipv6Native makes these IPv6-only subnets, with no IPv4 CIDR at all.
	Ipv6Native bool `pulumi:"ipv6Native,optional"`

	// EnableDns64 synthesises AAAA records for IPv4-only destinations. Defaults to true
	// when IPv6 is enabled.
	EnableDns64 *bool `pulumi:"enableDns64,optional"`
}

// Annotate describes the intra subnet inputs and their defaults.
func (s *IntraSubnetSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Cidrs, "Subnet CIDR blocks, one per availability zone.")
	a.Describe(&s.Names, "Overrides the generated Name tag per subnet.")
	a.Describe(&s.Suffix, "Inserted into the generated Name tag: <vpcName>-<suffix>-<az>.")
	a.SetDefault(&s.Suffix, "intra")
	a.Describe(&s.Tags, "Additional tags for the intra subnets.")
	a.Describe(&s.RouteTableTags, "Additional tags for the intra route tables.")
	a.Describe(&s.CreateMultipleRouteTables, "Create one route table per intra subnet instead "+
		"of a single shared one.")
	a.Describe(&s.NetworkAcl, "Dedicated network ACL for the intra subnets.")
	a.Describe(&s.Ipv6Prefixes, "/64 indices carved out of the VPC's /56, one per subnet.")
	a.Describe(&s.AssignIpv6AddressOnCreation, "Give instances an IPv6 address automatically.")
	a.Describe(&s.Ipv6Native, "Make these IPv6-only subnets, with no IPv4 CIDR.")
	a.Describe(&s.EnableDns64, "Synthesise AAAA records for IPv4-only destinations. Defaults to true when IPv6 is enabled.")
}

// OutpostSubnetSpec configures subnets on an AWS Outpost.
//
// Unlike every other subnet type, all outpost subnets live in a single availability zone
// (the one the Outpost is anchored to), so they take OutpostAz rather than spreading
// across the VPC's azs list. They have no route table of their own and associate with the
// private route tables.
type OutpostSubnetSpec struct {
	Cidrs      []string          `pulumi:"cidrs,optional"`
	Names      []string          `pulumi:"names,optional"`
	Suffix     string            `pulumi:"suffix,optional"`
	Tags       map[string]string `pulumi:"tags,optional"`
	NetworkAcl *NetworkAclSpec   `pulumi:"networkAcl,optional"`

	// OutpostArn is the ARN of the Outpost these subnets live on.
	OutpostArn string `pulumi:"outpostArn,optional"`

	// OutpostAz is the single availability zone the Outpost is anchored to.
	OutpostAz string `pulumi:"outpostAz,optional"`

	CustomerOwnedIpv4Pool      string `pulumi:"customerOwnedIpv4Pool,optional"`
	MapCustomerOwnedIpOnLaunch bool   `pulumi:"mapCustomerOwnedIpOnLaunch,optional"`

	// Ipv6Prefixes are /64 indices carved out of the VPC's /56, one per subnet.
	Ipv6Prefixes []int `pulumi:"ipv6Prefixes,optional"`

	// AssignIpv6AddressOnCreation gives instances an IPv6 address automatically.
	AssignIpv6AddressOnCreation bool `pulumi:"assignIpv6AddressOnCreation,optional"`

	// Ipv6Native makes these IPv6-only subnets, with no IPv4 CIDR at all.
	Ipv6Native bool `pulumi:"ipv6Native,optional"`

	// EnableDns64 synthesises AAAA records for IPv4-only destinations. Defaults to true
	// when IPv6 is enabled.
	EnableDns64 *bool `pulumi:"enableDns64,optional"`
}

// Annotate describes the Outpost subnet inputs and their defaults.
func (s *OutpostSubnetSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Cidrs, "Subnet CIDR blocks. All outpost subnets share a single availability "+
		"zone, given by outpostAz.")
	a.Describe(&s.Names, "Overrides the generated Name tag per subnet.")
	a.Describe(&s.Suffix, "Inserted into the generated Name tag: <vpcName>-<suffix>-<az>.")
	a.SetDefault(&s.Suffix, "outpost")
	a.Describe(&s.Tags, "Additional tags for the outpost subnets.")
	a.Describe(&s.OutpostArn, "ARN of the Outpost these subnets live on.")
	a.Describe(&s.OutpostAz, "The single availability zone the Outpost is anchored to. Unlike "+
		"other subnet types, outpost subnets do not spread across the VPC's azs list.")
	a.Describe(&s.CustomerOwnedIpv4Pool, "Customer-owned IPv4 address pool (CoIP).")
	a.Describe(&s.MapCustomerOwnedIpOnLaunch, "Auto-assign a customer-owned IP on launch.")
	a.Describe(&s.NetworkAcl, "Dedicated network ACL for the outpost subnets.")
	a.Describe(&s.Ipv6Prefixes, "/64 indices carved out of the VPC's /56, one per subnet.")
	a.Describe(&s.AssignIpv6AddressOnCreation, "Give instances an IPv6 address automatically.")
	a.Describe(&s.Ipv6Native, "Make these IPv6-only subnets, with no IPv4 CIDR.")
	a.Describe(&s.EnableDns64, "Synthesise AAAA records for IPv4-only destinations. Defaults to true when IPv6 is enabled.")
}

// createSubnetGroup helpers apply the default-true semantics of the upstream
// create_<type>_subnet_group variables.

func (s *DatabaseSubnetSpec) createSubnetGroup() bool {
	return s != nil && (s.CreateSubnetGroup == nil || *s.CreateSubnetGroup)
}

func (s *RedshiftSubnetSpec) createSubnetGroup() bool {
	return s != nil && (s.CreateSubnetGroup == nil || *s.CreateSubnetGroup)
}

func (s *ElasticacheSubnetSpec) createSubnetGroup() bool {
	return s != nil && (s.CreateSubnetGroup == nil || *s.CreateSubnetGroup)
}
