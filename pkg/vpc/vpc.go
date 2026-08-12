// Package vpc provides a Pulumi component that builds an AWS VPC, modelled on
// terraform-aws-modules/terraform-aws-vpc, with first-class support for AWS regional
// NAT gateways.
package vpc

import (
	"fmt"

	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/ec2"
	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/elasticache"
	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/rds"
	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/redshift"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"

	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
)

// Vpc is an AWS VPC with its subnets, route tables and gateways.
type Vpc struct {
	pulumi.ResourceState

	VpcId         pulumi.StringOutput `pulumi:"vpcId"`
	VpcArn        pulumi.StringOutput `pulumi:"vpcArn"`
	VpcCidrBlock  pulumi.StringOutput `pulumi:"vpcCidrBlock"`
	DefaultSgId   pulumi.StringOutput `pulumi:"defaultSecurityGroupId"`
	MainRouteTbl  pulumi.StringOutput `pulumi:"mainRouteTableId"`
	InternetGwId  pulumi.StringOutput `pulumi:"internetGatewayId"`
	InternetGwArn pulumi.StringOutput `pulumi:"internetGatewayArn"`

	PublicSubnetIds     pulumi.StringArrayOutput `pulumi:"publicSubnetIds"`
	PublicSubnetArns    pulumi.StringArrayOutput `pulumi:"publicSubnetArns"`
	PublicRouteTableIds pulumi.StringArrayOutput `pulumi:"publicRouteTableIds"`

	PrivateSubnetIds     pulumi.StringArrayOutput `pulumi:"privateSubnetIds"`
	PrivateSubnetArns    pulumi.StringArrayOutput `pulumi:"privateSubnetArns"`
	PrivateRouteTableIds pulumi.StringArrayOutput `pulumi:"privateRouteTableIds"`

	DatabaseSubnetIds       pulumi.StringArrayOutput `pulumi:"databaseSubnetIds"`
	DatabaseSubnetArns      pulumi.StringArrayOutput `pulumi:"databaseSubnetArns"`
	DatabaseSubnetGroupName pulumi.StringOutput      `pulumi:"databaseSubnetGroupName"`

	RedshiftSubnetIds       pulumi.StringArrayOutput `pulumi:"redshiftSubnetIds"`
	RedshiftSubnetArns      pulumi.StringArrayOutput `pulumi:"redshiftSubnetArns"`
	RedshiftSubnetGroupName pulumi.StringOutput      `pulumi:"redshiftSubnetGroupName"`

	ElasticacheSubnetIds       pulumi.StringArrayOutput `pulumi:"elasticacheSubnetIds"`
	ElasticacheSubnetArns      pulumi.StringArrayOutput `pulumi:"elasticacheSubnetArns"`
	ElasticacheSubnetGroupName pulumi.StringOutput      `pulumi:"elasticacheSubnetGroupName"`

	IntraSubnetIds     pulumi.StringArrayOutput `pulumi:"intraSubnetIds"`
	IntraSubnetArns    pulumi.StringArrayOutput `pulumi:"intraSubnetArns"`
	IntraRouteTableIds pulumi.StringArrayOutput `pulumi:"intraRouteTableIds"`

	OutpostSubnetIds  pulumi.StringArrayOutput `pulumi:"outpostSubnetIds"`
	OutpostSubnetArns pulumi.StringArrayOutput `pulumi:"outpostSubnetArns"`

	// The data-tier route table outputs fall back to the tables the subnets actually
	// associate with, so they are usable whether or not a dedicated table was requested.
	DatabaseRouteTableIds    pulumi.StringArrayOutput `pulumi:"databaseRouteTableIds"`
	RedshiftRouteTableIds    pulumi.StringArrayOutput `pulumi:"redshiftRouteTableIds"`
	ElasticacheRouteTableIds pulumi.StringArrayOutput `pulumi:"elasticacheRouteTableIds"`

	// NatGatewayIds contains one entry per NAT gateway. Under the Regional strategy it
	// always has exactly one entry, because a single regional gateway serves every zone.
	NatGatewayIds pulumi.StringArrayOutput `pulumi:"natGatewayIds"`

	// NatAllocationIds are the Elastic IP allocation IDs in use.
	NatAllocationIds pulumi.StringArrayOutput `pulumi:"natAllocationIds"`

	// NatPublicIps are the public addresses egress traffic appears to come from.
	//
	// WARNING: under the Regional strategy in automatic mode this list GROWS over time.
	// AWS expands the gateway into new availability zones as it detects network
	// interfaces there, which takes 15 to 60 minutes, and allocates fresh Elastic IPs as
	// it does. Never feed this into a partner IP allowlist, security group or WAF rule
	// from an automatic-mode regional gateway: you will allowlist an incomplete set and
	// it will break silently weeks later. Use manual mode if you need a stable set.
	NatPublicIps pulumi.StringArrayOutput `pulumi:"natPublicIps"`

	// NatGatewayInterfaceIds are the ENIs backing the NAT gateways.
	NatGatewayInterfaceIds pulumi.StringArrayOutput `pulumi:"natGatewayInterfaceIds"`

	// RegionalNatGatewayRouteTableId is the AWS-managed route table created for a
	// regional NAT gateway, pre-configured with a default route to the internet gateway.
	// Add routes to it for hybrid egress. Empty for every other strategy.
	RegionalNatGatewayRouteTableId pulumi.StringOutput `pulumi:"regionalNatGatewayRouteTableId"`

	// NatGatewayStrategy echoes back the canonical strategy that was applied, which is
	// useful when the input was omitted or supplied in a different case.
	NatGatewayStrategy pulumi.StringOutput `pulumi:"natGatewayStrategy"`

	// Ipv6CidrBlock is the VPC's IPv6 CIDR block, empty when IPv6 is not enabled.
	Ipv6CidrBlock pulumi.StringOutput `pulumi:"ipv6CidrBlock"`

	// EgressOnlyInternetGatewayId is empty when IPv6 is not enabled.
	EgressOnlyInternetGatewayId pulumi.StringOutput `pulumi:"egressOnlyInternetGatewayId"`

	VpnGatewayId       pulumi.StringOutput      `pulumi:"vpnGatewayId"`
	CustomerGatewayIds pulumi.StringArrayOutput `pulumi:"customerGatewayIds"`

	// Azs echoes back the availability zones used.
	Azs pulumi.StringArrayOutput `pulumi:"azs"`
}

// Annotate sets the component token and describes its notable outputs.
func (v *Vpc) Annotate(a infer.Annotator) {
	a.SetToken("aws", "Vpc")
	a.Describe(&v.NatPublicIps, "Public IPv4 addresses that egress traffic appears to originate "+
		"from. WARNING: with the Regional strategy in automatic mode this list grows over time as "+
		"AWS expands the gateway into new availability zones (15-60 minutes). Do not use it to "+
		"populate partner IP allowlists or security group rules unless you are in manual mode.")
	a.Describe(&v.RegionalNatGatewayRouteTableId, "The AWS-managed route table created for a "+
		"regional NAT gateway, pre-configured with a default route to the internet gateway. Add "+
		"routes to it for hybrid egress. Empty for all other strategies.")
	a.Describe(&v.NatGatewayIds, "One entry per NAT gateway. Exactly one entry under the "+
		"Regional strategy.")
}

// TypeToken is the component's Pulumi type token. It is declared here so the component
// also works when constructed directly as a Go library, or under pulumi.WithMocks in
// tests, where infer's context value is absent.
const TypeToken = "components:aws:Vpc"

// typeToken prefers the token infer put on the context, falling back to the constant.
func typeToken(ctx *pulumi.Context) string {
	if tk := p.GetTypeToken(ctx); tk != "" {
		return tk
	}
	return TypeToken
}

// builder carries the resolved, eager configuration through the construction of the
// component's subsystems. Everything on it is known before any resource is created.
type builder struct {
	ctx  *pulumi.Context
	name string
	args *VpcArgs

	// parentOpt parents every child resource on the component.
	parentOpt pulumi.ResourceOption

	azs      []string
	strategy string

	publicCidrs      []string
	privateCidrs     []string
	databaseCidrs    []string
	redshiftCidrs    []string
	elasticacheCidrs []string
	intraCidrs       []string
	outpostCidrs     []string

	// maxSubnetLength drives both the NAT gateway count under PerSubnet and the private
	// route table count. It is the largest of the private, public, database, elasticache
	// and redshift subnet counts, and deliberately EXCLUDES intra and outpost: intra
	// subnets never get a NAT route, and outpost subnets share the private route tables
	// rather than driving how many exist.
	maxSubnetLength int

	natCount        int
	privateRtCount  int
	createIgw       bool
	vpcResource     *ec2.Vpc
	internetGateway *ec2.InternetGateway

	publicSubnets      []*ec2.Subnet
	privateSubnets     []*ec2.Subnet
	databaseSubnets    []*ec2.Subnet
	redshiftSubnets    []*ec2.Subnet
	elasticacheSubnets []*ec2.Subnet
	intraSubnets       []*ec2.Subnet
	outpostSubnets     []*ec2.Subnet

	publicRouteTables      []*ec2.RouteTable
	privateRouteTables     []*ec2.RouteTable
	databaseRouteTables    []*ec2.RouteTable
	redshiftRouteTables    []*ec2.RouteTable
	elasticacheRouteTables []*ec2.RouteTable
	intraRouteTables       []*ec2.RouteTable

	natGateways []*ec2.NatGateway
	natEips     []*ec2.Eip

	secondaryCidrAssociations []*ec2.VpcIpv4CidrBlockAssociation
	egressOnlyInternetGateway *ec2.EgressOnlyInternetGateway
	vpnGateway                *ec2.VpnGateway
	customerGateways          []*ec2.CustomerGateway

	defaultSecurityGroup *ec2.DefaultSecurityGroup
	defaultNetworkAcl    *ec2.DefaultNetworkAcl
	defaultRouteTable    *ec2.DefaultRouteTable

	databaseSubnetGroup    *rds.SubnetGroup
	redshiftSubnetGroup    *redshift.SubnetGroup
	elasticacheSubnetGroup *elasticache.SubnetGroup
}

// NewVpc builds an AWS VPC.
func NewVpc(
	ctx *pulumi.Context, name string, args *VpcArgs, opts ...pulumi.ResourceOption,
) (*Vpc, error) {
	if args == nil {
		args = &VpcArgs{}
	}

	comp := &Vpc{}
	if err := ctx.RegisterComponentResource(typeToken(ctx), name, comp, opts...); err != nil {
		return nil, fmt.Errorf("failed to register component resource: %w", err)
	}

	b, err := newBuilder(ctx, name, args, comp)
	if err != nil {
		return nil, err
	}

	if err := b.build(); err != nil {
		return nil, err
	}

	b.assignOutputs(comp)
	return comp, nil
}

// newBuilder resolves and validates all eager configuration.
//
// The NAT strategy is parsed and validated HERE rather than inside the NAT subsystem,
// because the subnet subsystem needs privateRouteTableCount, which depends on it. Doing
// it lazily inside createNatGateways would create a circular dependency between the two
// subsystems.
func newBuilder(ctx *pulumi.Context, name string, args *VpcArgs, parent pulumi.Resource) (*builder, error) {
	b := &builder{
		ctx:       ctx,
		name:      name,
		args:      args,
		parentOpt: pulumi.Parent(parent),
		azs:       args.Azs,
		createIgw: args.InternetGateway.createInternetGateway(),
	}

	if args.Public != nil {
		b.publicCidrs = args.Public.Cidrs
	}
	if args.Private != nil {
		b.privateCidrs = args.Private.Cidrs
	}
	if args.Database != nil {
		b.databaseCidrs = args.Database.Cidrs
	}
	if args.Redshift != nil {
		b.redshiftCidrs = args.Redshift.Cidrs
	}
	if args.Elasticache != nil {
		b.elasticacheCidrs = args.Elasticache.Cidrs
	}
	if args.Intra != nil {
		b.intraCidrs = args.Intra.Cidrs
	}
	if args.Outpost != nil {
		b.outpostCidrs = args.Outpost.Cidrs
	}

	// Intra and outpost are excluded on purpose; see the field comment.
	b.maxSubnetLength = max(
		len(b.privateCidrs), len(b.publicCidrs), len(b.databaseCidrs),
		len(b.elasticacheCidrs), len(b.redshiftCidrs),
	)

	strategy, err := args.NatGateway.strategy()
	if err != nil {
		return nil, fmt.Errorf("vpc %q: %w", args.Name, err)
	}
	b.strategy = strategy
	b.natCount = natGatewayCount(strategy, len(b.azs), b.maxSubnetLength)
	b.privateRtCount = privateRouteTableCount(strategy, len(b.azs), b.maxSubnetLength)

	if err := validateNatGateway(args.NatGateway, natValidationInput{
		VpcName:           args.Name,
		Strategy:          strategy,
		AzCount:           len(b.azs),
		PublicSubnetCount: len(b.publicCidrs),
		NatCount:          b.natCount,
		CreateIgw:         b.createIgw,
	}); err != nil {
		return nil, err
	}

	return b, nil
}

func (b *builder) build() error {
	if err := b.createVpc(); err != nil {
		return err
	}
	if err := b.createSecondaryCidrBlocks(); err != nil {
		return err
	}
	if err := b.createDhcpOptions(); err != nil {
		return err
	}
	if err := b.createInternetGateway(); err != nil {
		return err
	}
	if err := b.createPublicSubnets(); err != nil {
		return err
	}
	if err := b.createPrivateSubnets(); err != nil {
		return err
	}
	// NAT gateways come before the data-tier subnets because the database route table
	// may need to route through them.
	if err := b.createNatGateways(); err != nil {
		return err
	}
	if err := b.createDatabaseSubnets(); err != nil {
		return err
	}
	if err := b.createRedshiftSubnets(); err != nil {
		return err
	}
	if err := b.createElasticacheSubnets(); err != nil {
		return err
	}
	if err := b.createIntraSubnets(); err != nil {
		return err
	}
	if err := b.createOutpostSubnets(); err != nil {
		return err
	}
	// IPv6 egress and DNS64 need the private route tables and NAT gateways to exist.
	if err := b.createEgressOnlyInternetGateway(); err != nil {
		return err
	}
	if err := b.createDns64Routes(); err != nil {
		return err
	}
	// Route propagation needs every route table to exist.
	if err := b.createVpnGateway(); err != nil {
		return err
	}
	if err := b.createCustomerGateways(); err != nil {
		return err
	}
	return b.adoptDefaultResources()
}

func (b *builder) createVpc() error {
	cidr := b.args.Cidr
	if cidr == "" {
		cidr = "10.0.0.0/16"
	}
	tenancy := b.args.InstanceTenancy
	if tenancy == "" {
		tenancy = "default"
	}

	args := &ec2.VpcArgs{
		InstanceTenancy:    pulumi.String(tenancy),
		EnableDnsHostnames: pulumi.Bool(boolOrTrue(b.args.EnableDnsHostnames)),
		EnableDnsSupport:   pulumi.Bool(boolOrTrue(b.args.EnableDnsSupport)),
		Tags:               b.tags(b.args.Name),
	}

	// An IPAM pool and an explicit CIDR are mutually exclusive; the pool wins.
	if ipam := b.args.Ipam; ipam != nil && ipam.Ipv4PoolId != "" {
		args.Ipv4IpamPoolId = pulumi.String(ipam.Ipv4PoolId)
		if ipam.Ipv4NetmaskLength > 0 {
			args.Ipv4NetmaskLength = pulumi.Int(ipam.Ipv4NetmaskLength)
		}
	} else {
		args.CidrBlock = pulumi.String(cidr)
	}

	if b.args.EnableNetworkAddressUsageMetrics != nil {
		args.EnableNetworkAddressUsageMetrics = pulumi.Bool(*b.args.EnableNetworkAddressUsageMetrics)
	}

	if v6 := b.args.Ipv6; v6.enabled() {
		switch {
		case v6.IpamPoolId != "":
			args.Ipv6IpamPoolId = pulumi.String(v6.IpamPoolId)
			if v6.CidrBlock != "" {
				args.Ipv6CidrBlock = pulumi.String(v6.CidrBlock)
			}
			if v6.NetmaskLength > 0 {
				args.Ipv6NetmaskLength = pulumi.Int(v6.NetmaskLength)
			}
		default:
			// Ask AWS for a /56 from its own pool.
			args.AssignGeneratedIpv6CidrBlock = pulumi.Bool(true)
		}
		if v6.NetworkBorderGroup != "" {
			args.Ipv6CidrBlockNetworkBorderGroup = pulumi.String(v6.NetworkBorderGroup)
		}
	}

	v, err := ec2.NewVpc(b.ctx, b.name, args, b.parentOpt)
	if err != nil {
		return fmt.Errorf("failed to create VPC %q: %w", b.args.Name, err)
	}

	b.vpcResource = v
	return nil
}

func (b *builder) createInternetGateway() error {
	if !b.createIgw {
		return nil
	}

	var extra map[string]string
	if b.args.InternetGateway != nil {
		extra = b.args.InternetGateway.Tags
	}

	igw, err := ec2.NewInternetGateway(b.ctx, b.name, &ec2.InternetGatewayArgs{
		VpcId: b.vpcResource.ID(),
		Tags:  b.tags(b.args.Name, extra),
	}, b.parentOpt)
	if err != nil {
		return fmt.Errorf("failed to create internet gateway for VPC %q: %w", b.args.Name, err)
	}

	b.internetGateway = igw
	return nil
}

// tags merges the generated Name tag with the VPC-wide tags and any resource-specific
// overrides, in upstream's order. Note the Name map goes FIRST, so a caller-supplied
// "Name" wins — see tf.MergeTags.
func (b *builder) tags(name string, overrides ...map[string]string) pulumi.StringMap {
	maps := make([]map[string]string, 0, len(overrides)+2)
	maps = append(maps, map[string]string{"Name": name}, b.args.Tags)
	maps = append(maps, overrides...)
	return pulumiTags(mergeTags(maps...))
}

func pulumiTags(m map[string]string) pulumi.StringMap {
	out := pulumi.StringMap{}
	for k, v := range m {
		out[k] = pulumi.String(v)
	}
	return out
}

// boolOrTrue applies the default-true semantics used by every Terraform variable in the
// upstream module whose default is true.
func boolOrTrue(b *bool) bool {
	return b == nil || *b
}

func (b *builder) assignOutputs(v *Vpc) {
	v.VpcId = b.vpcResource.ID().ToStringOutput()
	v.VpcArn = b.vpcResource.Arn
	v.VpcCidrBlock = b.vpcResource.CidrBlock
	v.DefaultSgId = b.vpcResource.DefaultSecurityGroupId
	v.MainRouteTbl = b.vpcResource.MainRouteTableId
	v.Azs = pulumi.ToStringArray(b.azs).ToStringArrayOutput()
	v.NatGatewayStrategy = pulumi.String(b.strategy).ToStringOutput()

	if b.internetGateway != nil {
		v.InternetGwId = b.internetGateway.ID().ToStringOutput()
		v.InternetGwArn = b.internetGateway.Arn
	} else {
		v.InternetGwId = pulumi.String("").ToStringOutput()
		v.InternetGwArn = pulumi.String("").ToStringOutput()
	}

	v.PublicSubnetIds = subnetIds(b.publicSubnets)
	v.PublicSubnetArns = subnetArns(b.publicSubnets)
	v.PrivateSubnetIds = subnetIds(b.privateSubnets)
	v.PrivateSubnetArns = subnetArns(b.privateSubnets)
	v.DatabaseSubnetIds = subnetIds(b.databaseSubnets)
	v.DatabaseSubnetArns = subnetArns(b.databaseSubnets)
	v.RedshiftSubnetIds = subnetIds(b.redshiftSubnets)
	v.RedshiftSubnetArns = subnetArns(b.redshiftSubnets)
	v.ElasticacheSubnetIds = subnetIds(b.elasticacheSubnets)
	v.ElasticacheSubnetArns = subnetArns(b.elasticacheSubnets)
	v.IntraSubnetIds = subnetIds(b.intraSubnets)
	v.IntraSubnetArns = subnetArns(b.intraSubnets)
	v.OutpostSubnetIds = subnetIds(b.outpostSubnets)
	v.OutpostSubnetArns = subnetArns(b.outpostSubnets)

	v.PublicRouteTableIds = routeTableIds(b.publicRouteTables)
	v.PrivateRouteTableIds = routeTableIds(b.privateRouteTables)
	v.IntraRouteTableIds = routeTableIds(b.intraRouteTables)

	// Each data-tier type falls back to the route tables it actually associates with,
	// so consumers get usable IDs whether or not a dedicated table was requested.
	v.DatabaseRouteTableIds = routeTableIds(
		firstNonEmpty(b.databaseRouteTables, b.privateRouteTables))
	v.ElasticacheRouteTableIds = routeTableIds(
		firstNonEmpty(b.elasticacheRouteTables, b.privateRouteTables))
	v.RedshiftRouteTableIds = routeTableIds(
		firstNonEmpty(b.redshiftRouteTables, b.redshiftFallbackRouteTables()))

	v.DatabaseSubnetGroupName = subnetGroupName(b.databaseSubnetGroup)
	v.RedshiftSubnetGroupName = redshiftSubnetGroupName(b.redshiftSubnetGroup)
	v.ElasticacheSubnetGroupName = elasticacheSubnetGroupName(b.elasticacheSubnetGroup)

	v.Ipv6CidrBlock = b.vpcResource.Ipv6CidrBlock

	if b.egressOnlyInternetGateway != nil {
		v.EgressOnlyInternetGatewayId = b.egressOnlyInternetGateway.ID().ToStringOutput()
	} else {
		v.EgressOnlyInternetGatewayId = pulumi.String("").ToStringOutput()
	}
	if b.vpnGateway != nil {
		v.VpnGatewayId = b.vpnGateway.ID().ToStringOutput()
	} else {
		v.VpnGatewayId = pulumi.String("").ToStringOutput()
	}

	cgws := make(pulumi.StringArray, len(b.customerGateways))
	for i, c := range b.customerGateways {
		cgws[i] = c.ID()
	}
	v.CustomerGatewayIds = cgws.ToStringArrayOutput()

	b.assignNatOutputs(v)
}

func subnetIds(subnets []*ec2.Subnet) pulumi.StringArrayOutput {
	out := make(pulumi.StringArray, len(subnets))
	for i, s := range subnets {
		out[i] = s.ID()
	}
	return out.ToStringArrayOutput()
}

func subnetArns(subnets []*ec2.Subnet) pulumi.StringArrayOutput {
	out := make(pulumi.StringArray, len(subnets))
	for i, s := range subnets {
		out[i] = s.Arn
	}
	return out.ToStringArrayOutput()
}

func routeTableIds(tables []*ec2.RouteTable) pulumi.StringArrayOutput {
	out := make(pulumi.StringArray, len(tables))
	for i, t := range tables {
		out[i] = t.ID()
	}
	return out.ToStringArrayOutput()
}
