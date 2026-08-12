package vpc

import "github.com/pulumi/pulumi-go-provider/infer"

// VpcArgs configures the Vpc component.
//
// Fields that determine resource COUNT or graph shape are plain eager Go types rather
// than pulumi.Input. Resources cannot be created inside an Apply without breaking
// previews, so these values must be known at construction time. In practice this costs
// nothing: aws.GetAvailabilityZones is an eager invoke in Go, so its result can be passed
// straight to Azs.
//
// Any Terraform variable whose default is true is modelled as *bool. A plain bool's zero
// value would silently invert the default.
//
// NOTE: no type reachable from here may use Go struct embedding. infer generates the
// schema with reflect.VisibleFields (which includes promoted fields) but unmarshals
// inputs without traversing embedded structs, so embedded fields arrive as zero values
// with no error. See docs/decisions.md and TestArgsTypesDoNotUseEmbedding.
type VpcArgs struct {
	// Name is used to derive the Name tag on every resource in the VPC.
	Name string `pulumi:"name"`

	// Cidr is the VPC's primary IPv4 CIDR block.
	Cidr string `pulumi:"cidr,optional"`

	// Azs are the availability zones to spread subnets across. Each entry may be a zone
	// name ("eu-west-1a") or a zone ID ("euw1-az1"); the two are distinguished
	// automatically.
	Azs []string `pulumi:"azs,optional"`

	InstanceTenancy                  string `pulumi:"instanceTenancy,optional"`
	EnableDnsHostnames               *bool  `pulumi:"enableDnsHostnames,optional"`
	EnableDnsSupport                 *bool  `pulumi:"enableDnsSupport,optional"`
	EnableNetworkAddressUsageMetrics *bool  `pulumi:"enableNetworkAddressUsageMetrics,optional"`

	// SecondaryCidrBlocks are additional IPv4 CIDR blocks associated with the VPC.
	SecondaryCidrBlocks []string `pulumi:"secondaryCidrBlocks,optional"`

	Ipam        *IpamSpec        `pulumi:"ipam,optional"`
	Ipv6        *Ipv6Spec        `pulumi:"ipv6,optional"`
	DhcpOptions *DhcpOptionsSpec `pulumi:"dhcpOptions,optional"`

	Public      *PublicSubnetSpec      `pulumi:"public,optional"`
	Private     *PrivateSubnetSpec     `pulumi:"private,optional"`
	Database    *DatabaseSubnetSpec    `pulumi:"database,optional"`
	Redshift    *RedshiftSubnetSpec    `pulumi:"redshift,optional"`
	Elasticache *ElasticacheSubnetSpec `pulumi:"elasticache,optional"`
	Intra       *IntraSubnetSpec       `pulumi:"intra,optional"`
	Outpost     *OutpostSubnetSpec     `pulumi:"outpost,optional"`

	InternetGateway           *InternetGatewaySpec `pulumi:"internetGateway,optional"`
	EgressOnlyInternetGateway *EgressOnlyIgwSpec   `pulumi:"egressOnlyInternetGateway,optional"`
	NatGateway                *NatGatewaySpec      `pulumi:"natGateway,optional"`

	VpnGateway       *VpnGatewaySpec                `pulumi:"vpnGateway,optional"`
	CustomerGateways map[string]CustomerGatewaySpec `pulumi:"customerGateways,optional"`

	// Defaults adopts and reconfigures the VPC's default security group, network ACL and
	// route table.
	Defaults *DefaultResourcesSpec `pulumi:"defaults,optional"`

	// Tags are applied to every resource the component creates. Note that a "Name" key
	// here overrides the generated Name tag, matching upstream's merge ordering.
	Tags map[string]string `pulumi:"tags,optional"`
}

// Annotate describes the VPC inputs and their defaults in the package schema.
func (a *VpcArgs) Annotate(an infer.Annotator) {
	an.Describe(&a.Name, "Name used to derive the Name tag on every resource in the VPC.")
	an.Describe(&a.Cidr, "The VPC's primary IPv4 CIDR block. Ignored when ipam is set.")
	an.SetDefault(&a.Cidr, "10.0.0.0/16")
	an.Describe(&a.Azs, "Availability zones to spread subnets across. Each entry may be a zone "+
		"name (\"eu-west-1a\") or a zone ID (\"euw1-az1\"); the two are distinguished "+
		"automatically using the same heuristic as the upstream Terraform module.")
	an.Describe(&a.InstanceTenancy, "Tenancy of instances launched into the VPC.")
	an.SetDefault(&a.InstanceTenancy, "default")
	an.Describe(&a.EnableDnsHostnames, "Whether instances receive public DNS hostnames. Defaults to true.")
	an.Describe(&a.EnableDnsSupport, "Whether the Amazon-provided DNS server is enabled. Defaults to true.")
	an.Describe(&a.EnableNetworkAddressUsageMetrics, "Whether Network Address Usage metrics are enabled.")
	an.Describe(&a.SecondaryCidrBlocks, "Additional IPv4 CIDR blocks to associate with the VPC.")
	an.Describe(&a.Ipam, "Derive the VPC CIDR from an IPAM pool instead of specifying it directly.")
	an.Describe(&a.Ipv6, "IPv6 configuration.")
	an.Describe(&a.DhcpOptions, "DHCP option set for the VPC.")
	an.Describe(&a.Public, "Public subnet configuration. Omit to create no public subnets.")
	an.Describe(&a.Private, "Private subnet configuration. Omit to create no private subnets.")
	an.Describe(&a.Database, "Database subnet configuration, for RDS and similar.")
	an.Describe(&a.Redshift, "Redshift subnet configuration.")
	an.Describe(&a.Elasticache, "ElastiCache subnet configuration.")
	an.Describe(&a.Intra, "Intra subnet configuration. Intra subnets are fully isolated and "+
		"never receive a NAT route; the canonical use case is Lambda-in-VPC.")
	an.Describe(&a.Outpost, "Outpost subnet configuration.")
	an.Describe(&a.InternetGateway, "Internet gateway configuration.")
	an.Describe(&a.EgressOnlyInternetGateway, "Egress-only internet gateway configuration, for IPv6.")
	an.Describe(&a.NatGateway, "NAT gateway configuration. Omit to create no NAT gateways.")
	an.Describe(&a.VpnGateway, "Virtual private gateway configuration.")
	an.Describe(&a.CustomerGateways, "Customer gateways, keyed by an arbitrary identifier.")
	an.Describe(&a.Defaults, "Adopt and reconfigure the VPC's default security group, network "+
		"ACL and route table.")
	an.Describe(&a.Tags, "Tags applied to every resource. A \"Name\" key here overrides the "+
		"generated Name tag, matching the upstream Terraform module's merge ordering.")
}

// InternetGatewaySpec configures the VPC's internet gateway.
type InternetGatewaySpec struct {
	// Create controls whether an internet gateway is created. Defaults to true.
	Create *bool             `pulumi:"create,optional"`
	Tags   map[string]string `pulumi:"tags,optional"`
}

// Annotate describes the internet gateway inputs and their defaults.
func (s *InternetGatewaySpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Create, "Whether to create an internet gateway. Defaults to true.")
	a.Describe(&s.Tags, "Additional tags for the internet gateway.")
}

// createInternetGateway reports whether an internet gateway should be created, applying
// the default-true semantics of a nil spec or a nil Create.
func (s *InternetGatewaySpec) createInternetGateway() bool {
	if s == nil || s.Create == nil {
		return true
	}
	return *s.Create
}

// EgressOnlyIgwSpec configures the VPC's egress-only internet gateway, which gives IPv6
// subnets outbound-only connectivity.
type EgressOnlyIgwSpec struct {
	// Create controls whether an egress-only internet gateway is created when IPv6 is
	// enabled. Defaults to true.
	Create *bool             `pulumi:"create,optional"`
	Tags   map[string]string `pulumi:"tags,optional"`
}

// Annotate describes the egress-only internet gateway inputs and their defaults.
func (s *EgressOnlyIgwSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Create, "Whether to create an egress-only internet gateway when IPv6 is "+
		"enabled. Defaults to true.")
	a.Describe(&s.Tags, "Additional tags for the egress-only internet gateway.")
}

func (s *EgressOnlyIgwSpec) createEgressOnlyIgw() bool {
	if s == nil || s.Create == nil {
		return true
	}
	return *s.Create
}
