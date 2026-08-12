package vpc

import "github.com/pulumi/pulumi-go-provider/infer"

const (
	defaultNatDestinationCidrBlock = "0.0.0.0/0"

	// "zonal" is the AWS default and is left unset rather than sent explicitly, so only
	// the regional value is needed here.
	availabilityModeRegional = "regional"

	connectivityTypePublic = "public"

	// maxEipsPerAzRegional is the AWS limit on Elastic IPs per availability zone for a
	// regional NAT gateway, current as of the 2025-11-19 GA. (The related limit of five
	// regional gateways per VPC is not enforced here: this component creates exactly
	// one, so it cannot breach it alone.)
	maxEipsPerAzRegional = 32
)

// NatGatewaySpec configures NAT egress for the VPC's private subnets.
//
// A nil spec, or a Strategy of "None", creates no NAT gateways.
type NatGatewaySpec struct {
	// Strategy selects the NAT topology. The zero value is "None".
	Strategy string `pulumi:"strategy,optional"`

	// DestinationCidrBlock is the IPv4 destination for the generated private routes.
	DestinationCidrBlock string `pulumi:"destinationCidrBlock,optional"`

	// CreatePrivateRoute controls whether the private route table routes pointing at the
	// NAT gateways are created. Defaults to true.
	CreatePrivateRoute *bool `pulumi:"createPrivateRoute,optional"`

	// ReuseIps adopts pre-existing Elastic IPs from ExternalIpIds instead of allocating
	// new ones.
	ReuseIps bool `pulumi:"reuseIps,optional"`

	// ExternalIpIds are Elastic IP allocation IDs used when ReuseIps is true. Its length
	// is compared against the NAT gateway count at construction time, so it is a plain
	// []string rather than an Input.
	ExternalIpIds []string `pulumi:"externalIpIds,optional"`

	// ExternalIps are the public addresses corresponding to ExternalIpIds. Output
	// plumbing only: they populate natPublicIps and create no resources.
	ExternalIps []string `pulumi:"externalIps,optional"`

	Tags    map[string]string `pulumi:"tags,optional"`
	EipTags map[string]string `pulumi:"eipTags,optional"`

	// Regional configures the AWS regional NAT gateway. Only valid with Strategy
	// "Regional".
	Regional *RegionalNatGatewaySpec `pulumi:"regional,optional"`
}

// Annotate describes the NAT gateway inputs and their defaults.
func (s *NatGatewaySpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Strategy, "NAT gateway topology. One of:\n"+
		"  None      - no NAT gateways (default). Terraform: enable_nat_gateway = false.\n"+
		"  Single    - one NAT gateway in the first public subnet, shared by all private\n"+
		"              subnets. Cheapest, but a single-AZ failure domain and cross-AZ data\n"+
		"              transfer charges. Terraform: single_nat_gateway = true.\n"+
		"  OnePerAz  - one NAT gateway per availability zone. Requires at least as many\n"+
		"              public subnets as AZs. Terraform: one_nat_gateway_per_az = true.\n"+
		"  PerSubnet - one NAT gateway per subnet row, where the row count is the largest\n"+
		"              of the private, public, database, elasticache and redshift subnet\n"+
		"              counts. Terraform: enable_nat_gateway = true alone.\n"+
		"  Regional  - a single AWS regional NAT gateway attached to the VPC. Requires no\n"+
		"              public subnet, but does require an internet gateway. AWS expands it\n"+
		"              across AZs automatically, which takes 15-60 minutes. NOT a cost\n"+
		"              saving: billing is still per-AZ-hour plus data processing.\n"+
		"              Unavailable in the aws-us-gov and aws-cn partitions.\n"+
		"Parsing is case-insensitive. Invalid values are rejected at construction time.")
	a.SetDefault(&s.Strategy, NatGatewayStrategyNone)

	a.Describe(&s.DestinationCidrBlock, "IPv4 destination CIDR for the routes pointing at the "+
		"NAT gateways. Terraform: nat_gateway_destination_cidr_block.")
	a.SetDefault(&s.DestinationCidrBlock, defaultNatDestinationCidrBlock)

	a.Describe(&s.CreatePrivateRoute, "Whether to create the private route table routes pointing "+
		"at the NAT gateways. Defaults to true. Set false when routing is managed elsewhere. "+
		"Terraform: create_private_nat_gateway_route.")
	a.Describe(&s.ReuseIps, "Reuse pre-existing Elastic IPs given in externalIpIds instead of "+
		"allocating new ones. Terraform: reuse_nat_ips.")
	a.Describe(&s.ExternalIpIds, "Elastic IP allocation IDs to attach, one per NAT gateway, when "+
		"reuseIps is true. Length must equal the NAT gateway count. Terraform: external_nat_ip_ids.")
	a.Describe(&s.ExternalIps, "Public IPv4 addresses corresponding to externalIpIds. Used only "+
		"to populate the natPublicIps output. Terraform: external_nat_ips.")
	a.Describe(&s.Tags, "Additional tags for the NAT gateways. Terraform: nat_gateway_tags.")
	a.Describe(&s.EipTags, "Additional tags for the NAT Elastic IPs. Terraform: nat_eip_tags.")
	a.Describe(&s.Regional, "Regional NAT gateway configuration. Only valid when strategy is \"Regional\".")
}

// strategy returns the canonical strategy for the spec, treating a nil spec as None.
func (s *NatGatewaySpec) strategy() (string, error) {
	if s == nil {
		return NatGatewayStrategyNone, nil
	}
	return parseNatGatewayStrategy(s.Strategy)
}

// destinationCidrBlock applies the 0.0.0.0/0 default.
func (s *NatGatewaySpec) destinationCidrBlock() string {
	if s == nil || s.DestinationCidrBlock == "" {
		return defaultNatDestinationCidrBlock
	}
	return s.DestinationCidrBlock
}

// createPrivateRoute applies the default-true semantics.
func (s *NatGatewaySpec) createPrivateRoute() bool {
	if s == nil || s.CreatePrivateRoute == nil {
		return true
	}
	return *s.CreatePrivateRoute
}

// RegionalNatGatewaySpec configures an AWS regional NAT gateway.
//
// Leaving both AvailabilityZoneAddresses and ManagedAvailabilityZones empty selects
// AUTOMATIC mode, which is recommended: AWS allocates the Elastic IPs and expands the
// gateway into new availability zones as it detects network interfaces there.
//
// Setting either selects MANUAL mode, which permanently disables auto-expansion for that
// gateway. Choose manual only when you need a stable, complete set of egress IPs, or
// precise per-AZ IP counts.
type RegionalNatGatewaySpec struct {
	// ConnectivityType must be "public". AWS regional NAT gateways do not support
	// private NAT. Present so the constraint is explicit rather than magic.
	ConnectivityType string `pulumi:"connectivityType,optional"`

	// AvailabilityZoneAddresses pins pre-existing Elastic IPs to specific zones.
	AvailabilityZoneAddresses []RegionalNatGatewayAzAddress `pulumi:"availabilityZoneAddresses,optional"`

	// ManagedAvailabilityZones puts the gateway in manual mode while letting this
	// component allocate the Elastic IPs. Mutually exclusive with
	// AvailabilityZoneAddresses.
	ManagedAvailabilityZones []string `pulumi:"managedAvailabilityZones,optional"`

	// EipsPerAvailabilityZone is how many Elastic IPs to allocate per zone in
	// ManagedAvailabilityZones. AWS supports up to 32 per zone for regional gateways.
	EipsPerAvailabilityZone int `pulumi:"eipsPerAvailabilityZone,optional"`
}

// Annotate describes the regional NAT gateway inputs and their defaults.
func (s *RegionalNatGatewaySpec) Annotate(a infer.Annotator) {
	a.Describe(&s.ConnectivityType, "Must be \"public\". AWS regional NAT gateways do not "+
		"support private NAT.")
	a.SetDefault(&s.ConnectivityType, connectivityTypePublic)
	a.Describe(&s.AvailabilityZoneAddresses, "Pin existing Elastic IP allocation IDs to specific "+
		"availability zones. Setting this selects MANUAL mode and permanently disables AWS "+
		"automatic AZ expansion for this gateway. Leave empty for automatic mode, in which AWS "+
		"allocates and associates Elastic IPs itself.")
	a.Describe(&s.ManagedAvailabilityZones, "Availability zones in which this component should "+
		"allocate Elastic IPs for the regional NAT gateway. Also selects manual mode. Mutually "+
		"exclusive with availabilityZoneAddresses.")
	a.Describe(&s.EipsPerAvailabilityZone, "Elastic IPs to allocate per zone in "+
		"managedAvailabilityZones. Maximum 32. Each Elastic IP provides roughly 55,000 "+
		"concurrent connections to a single destination.")
	a.SetDefault(&s.EipsPerAvailabilityZone, 1)
}

// isManualMode reports whether the caller has opted into manual AZ management, which
// disables AWS auto-expansion.
func (s *RegionalNatGatewaySpec) isManualMode() bool {
	if s == nil {
		return false
	}
	return len(s.AvailabilityZoneAddresses) > 0 || len(s.ManagedAvailabilityZones) > 0
}

// RegionalNatGatewayAzAddress binds Elastic IPs to one availability zone.
type RegionalNatGatewayAzAddress struct {
	// AvailabilityZone is a zone name such as "eu-west-1a". Exactly one of
	// AvailabilityZone or AvailabilityZoneId must be set.
	AvailabilityZone string `pulumi:"availabilityZone,optional"`

	// AvailabilityZoneId is a zone ID such as "euw1-az1". Prefer this in multi-account
	// architectures, where zone names are shuffled per account but zone IDs are stable.
	AvailabilityZoneId string `pulumi:"availabilityZoneId,optional"`

	// AllocationIds are the Elastic IP allocation IDs for this zone. Maximum 32.
	AllocationIds []string `pulumi:"allocationIds"`
}

// Annotate describes a regional NAT gateway availability-zone address.
func (s *RegionalNatGatewayAzAddress) Annotate(a infer.Annotator) {
	a.Describe(&s.AvailabilityZone, "Zone name, e.g. \"eu-west-1a\". Exactly one of "+
		"availabilityZone or availabilityZoneId must be set.")
	a.Describe(&s.AvailabilityZoneId, "Zone ID, e.g. \"euw1-az1\". Stable across accounts, "+
		"unlike zone names. Exactly one of availabilityZone or availabilityZoneId must be set.")
	a.Describe(&s.AllocationIds, "Elastic IP allocation IDs to use in this zone. Maximum 32.")
}
