package vpc

import (
	"fmt"
	"strings"

	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/ec2"
	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/elasticache"
	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/rds"
	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/redshift"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

// createDatabaseSubnets creates the database subnets, their optional DB subnet group, and
// either a dedicated route table or an association with the private ones.
func (b *builder) createDatabaseSubnets() error {
	spec := b.args.Database
	if spec == nil || len(spec.Cidrs) == 0 {
		return nil
	}

	subnets, err := b.createSubnets(subnetParams{
		kind:                        "database",
		cidrs:                       spec.Cidrs,
		names:                       spec.Names,
		suffix:                      suffixOr(spec.Suffix, "db"),
		tags:                        spec.Tags,
		networkAcl:                  spec.NetworkAcl,
		ipv6Prefixes:                spec.Ipv6Prefixes,
		assignIpv6AddressOnCreation: spec.AssignIpv6AddressOnCreation,
		ipv6Native:                  spec.Ipv6Native,
		enableDns64:                 spec.EnableDns64,
	})
	if err != nil {
		return err
	}
	b.databaseSubnets = subnets

	if spec.createSubnetGroup() {
		name := spec.SubnetGroupName
		if name == "" {
			name = strings.ToLower(b.args.Name)
		}
		group, err := rds.NewSubnetGroup(b.ctx,
			fmt.Sprintf("%s-db-subnet-group", b.name),
			&rds.SubnetGroupArgs{
				Name:      pulumi.String(name),
				SubnetIds: subnetIds(subnets),
				Tags:      b.tags(name, spec.SubnetGroupTags),
			}, b.parentOpt)
		if err != nil {
			return fmt.Errorf("failed to create DB subnet group in VPC %q: %w", b.args.Name, err)
		}
		b.databaseSubnetGroup = group
	}

	if err := b.createDatabaseRouteTables(); err != nil {
		return err
	}

	// With no dedicated route table the subnets join the private ones.
	tables := firstNonEmpty(b.databaseRouteTables, b.privateRouteTables)
	return b.associateSubnets("database", subnets, tables, b.databaseRtIndex)
}

// databaseRtIndex mirrors how many dedicated database route tables exist: a single shared
// table when NAT is shared or the subnets route to the internet gateway, otherwise one per
// subnet.
func (b *builder) databaseRtIndex(i int) int {
	spec := b.args.Database
	if len(b.databaseRouteTables) == 0 {
		// Falling back to the private tables, which follow the NAT strategy.
		if b.strategy == NatGatewayStrategySingle {
			return 0
		}
		return i
	}
	if b.strategy == NatGatewayStrategySingle || spec.CreateInternetGatewayRoute {
		return 0
	}
	return i
}

func (b *builder) createDatabaseRouteTables() error {
	spec := b.args.Database
	if !spec.CreateRouteTable {
		return nil
	}

	count := len(b.databaseSubnets)
	if b.strategy == NatGatewayStrategySingle || spec.CreateInternetGatewayRoute {
		count = 1
	}

	suffix := suffixOr(spec.Suffix, "db")
	for i := 0; i < count; i++ {
		rt, err := ec2.NewRouteTable(b.ctx,
			fmt.Sprintf("%s-database-rt-%d", b.name, i),
			&ec2.RouteTableArgs{
				VpcId: b.vpcResource.ID(),
				Tags:  b.tags(fmt.Sprintf("%s-%s", b.args.Name, suffix), spec.RouteTableTags),
			}, b.parentOpt)
		if err != nil {
			return fmt.Errorf("failed to create database route table %d in VPC %q: %w",
				i, b.args.Name, err)
		}
		b.databaseRouteTables = append(b.databaseRouteTables, rt)
	}

	// A NAT route and an internet gateway route are mutually exclusive; NAT wins.
	switch {
	case spec.CreateNatGatewayRoute && len(b.natGateways) > 0:
		for i := range b.databaseRouteTables {
			if _, err := ec2.NewRoute(b.ctx,
				fmt.Sprintf("%s-database-nat-route-%d", b.name, i),
				&ec2.RouteArgs{
					RouteTableId:         b.databaseRouteTables[i].ID(),
					DestinationCidrBlock: pulumi.String(b.args.NatGateway.destinationCidrBlock()),
					NatGatewayId:         atIndex(b.natGateways, i).ID(),
				},
				b.parentOpt,
				pulumi.Timeouts(&pulumi.CustomTimeouts{Create: "5m"}),
			); err != nil {
				return fmt.Errorf("failed to create database NAT route %d in VPC %q: %w",
					i, b.args.Name, err)
			}
		}
	case spec.CreateInternetGatewayRoute && b.internetGateway != nil:
		for i := range b.databaseRouteTables {
			if _, err := ec2.NewRoute(b.ctx,
				fmt.Sprintf("%s-database-igw-route-%d", b.name, i),
				&ec2.RouteArgs{
					RouteTableId:         b.databaseRouteTables[i].ID(),
					DestinationCidrBlock: pulumi.String("0.0.0.0/0"),
					GatewayId:            b.internetGateway.ID(),
				},
				b.parentOpt,
				pulumi.Timeouts(&pulumi.CustomTimeouts{Create: "5m"}),
			); err != nil {
				return fmt.Errorf("failed to create database internet route %d in VPC %q: %w",
					i, b.args.Name, err)
			}
		}
	}

	return nil
}

// createRedshiftSubnets creates the Redshift subnets and their subnet group.
//
// Redshift is the one subnet type that can associate with the PUBLIC route tables, via
// EnablePublic. Its dedicated route table, when requested, is always a single table
// rather than one per zone.
func (b *builder) createRedshiftSubnets() error {
	spec := b.args.Redshift
	if spec == nil || len(spec.Cidrs) == 0 {
		return nil
	}

	subnets, err := b.createSubnets(subnetParams{
		kind:                        "redshift",
		cidrs:                       spec.Cidrs,
		names:                       spec.Names,
		suffix:                      suffixOr(spec.Suffix, "redshift"),
		tags:                        spec.Tags,
		networkAcl:                  spec.NetworkAcl,
		ipv6Prefixes:                spec.Ipv6Prefixes,
		assignIpv6AddressOnCreation: spec.AssignIpv6AddressOnCreation,
		ipv6Native:                  spec.Ipv6Native,
		enableDns64:                 spec.EnableDns64,
	})
	if err != nil {
		return err
	}
	b.redshiftSubnets = subnets

	if spec.createSubnetGroup() {
		name := spec.SubnetGroupName
		if name == "" {
			name = strings.ToLower(b.args.Name)
		}
		group, err := redshift.NewSubnetGroup(b.ctx,
			fmt.Sprintf("%s-redshift-subnet-group", b.name),
			&redshift.SubnetGroupArgs{
				Name:      pulumi.String(name),
				SubnetIds: subnetIds(subnets),
				Tags:      b.tags(name, spec.SubnetGroupTags),
			}, b.parentOpt)
		if err != nil {
			return fmt.Errorf("failed to create Redshift subnet group in VPC %q: %w", b.args.Name, err)
		}
		b.redshiftSubnetGroup = group
	}

	if spec.CreateRouteTable {
		suffix := suffixOr(spec.Suffix, "redshift")
		rt, err := ec2.NewRouteTable(b.ctx,
			fmt.Sprintf("%s-redshift-rt", b.name),
			&ec2.RouteTableArgs{
				VpcId: b.vpcResource.ID(),
				Tags:  b.tags(fmt.Sprintf("%s-%s", b.args.Name, suffix), spec.RouteTableTags),
			}, b.parentOpt)
		if err != nil {
			return fmt.Errorf("failed to create Redshift route table in VPC %q: %w", b.args.Name, err)
		}
		b.redshiftRouteTables = append(b.redshiftRouteTables, rt)
	}

	tables := firstNonEmpty(b.redshiftRouteTables, b.redshiftFallbackRouteTables())
	return b.associateSubnets("redshift", subnets, tables, func(i int) int {
		if len(b.redshiftRouteTables) > 0 || b.strategy == NatGatewayStrategySingle {
			return 0
		}
		return i
	})
}

// redshiftFallbackRouteTables picks the tables Redshift subnets join when they have none
// of their own: the public ones when EnablePublic is set, otherwise the private ones.
func (b *builder) redshiftFallbackRouteTables() []*ec2.RouteTable {
	if b.args.Redshift != nil && b.args.Redshift.EnablePublic {
		return b.publicRouteTables
	}
	return b.privateRouteTables
}

// createElasticacheSubnets creates the ElastiCache subnets and their subnet group. Like
// Redshift, a dedicated route table is always exactly one.
func (b *builder) createElasticacheSubnets() error {
	spec := b.args.Elasticache
	if spec == nil || len(spec.Cidrs) == 0 {
		return nil
	}

	subnets, err := b.createSubnets(subnetParams{
		kind:                        "elasticache",
		cidrs:                       spec.Cidrs,
		names:                       spec.Names,
		suffix:                      suffixOr(spec.Suffix, "elasticache"),
		tags:                        spec.Tags,
		networkAcl:                  spec.NetworkAcl,
		ipv6Prefixes:                spec.Ipv6Prefixes,
		assignIpv6AddressOnCreation: spec.AssignIpv6AddressOnCreation,
		ipv6Native:                  spec.Ipv6Native,
		enableDns64:                 spec.EnableDns64,
	})
	if err != nil {
		return err
	}
	b.elasticacheSubnets = subnets

	if spec.createSubnetGroup() {
		name := spec.SubnetGroupName
		if name == "" {
			name = strings.ToLower(b.args.Name)
		}
		group, err := elasticache.NewSubnetGroup(b.ctx,
			fmt.Sprintf("%s-elasticache-subnet-group", b.name),
			&elasticache.SubnetGroupArgs{
				Name:      pulumi.String(name),
				SubnetIds: subnetIds(subnets),
				Tags:      b.tags(name, spec.SubnetGroupTags),
			}, b.parentOpt)
		if err != nil {
			return fmt.Errorf("failed to create ElastiCache subnet group in VPC %q: %w",
				b.args.Name, err)
		}
		b.elasticacheSubnetGroup = group
	}

	if spec.CreateRouteTable {
		suffix := suffixOr(spec.Suffix, "elasticache")
		rt, err := ec2.NewRouteTable(b.ctx,
			fmt.Sprintf("%s-elasticache-rt", b.name),
			&ec2.RouteTableArgs{
				VpcId: b.vpcResource.ID(),
				Tags:  b.tags(fmt.Sprintf("%s-%s", b.args.Name, suffix), spec.RouteTableTags),
			}, b.parentOpt)
		if err != nil {
			return fmt.Errorf("failed to create ElastiCache route table in VPC %q: %w",
				b.args.Name, err)
		}
		b.elasticacheRouteTables = append(b.elasticacheRouteTables, rt)
	}

	tables := firstNonEmpty(b.elasticacheRouteTables, b.privateRouteTables)
	return b.associateSubnets("elasticache", subnets, tables, func(i int) int {
		if len(b.elasticacheRouteTables) > 0 || b.strategy == NatGatewayStrategySingle {
			return 0
		}
		return i
	})
}

// createIntraSubnets creates fully isolated subnets and their route tables.
//
// Intra subnets deliberately get NO route to a NAT gateway or the internet, so their route
// tables contain only the VPC-local route AWS creates automatically.
func (b *builder) createIntraSubnets() error {
	spec := b.args.Intra
	if spec == nil || len(spec.Cidrs) == 0 {
		return nil
	}

	subnets, err := b.createSubnets(subnetParams{
		kind:                        "intra",
		cidrs:                       spec.Cidrs,
		names:                       spec.Names,
		suffix:                      suffixOr(spec.Suffix, "intra"),
		tags:                        spec.Tags,
		networkAcl:                  spec.NetworkAcl,
		ipv6Prefixes:                spec.Ipv6Prefixes,
		assignIpv6AddressOnCreation: spec.AssignIpv6AddressOnCreation,
		ipv6Native:                  spec.Ipv6Native,
		enableDns64:                 spec.EnableDns64,
	})
	if err != nil {
		return err
	}
	b.intraSubnets = subnets

	count := 1
	if spec.CreateMultipleRouteTables {
		count = len(subnets)
	}

	suffix := suffixOr(spec.Suffix, "intra")
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("%s-%s", b.args.Name, suffix)
		if spec.CreateMultipleRouteTables {
			name = zoneName(fmt.Sprintf("%s-%s", b.args.Name, suffix), b.azs, i)
		}
		rt, err := ec2.NewRouteTable(b.ctx,
			fmt.Sprintf("%s-intra-rt-%d", b.name, i),
			&ec2.RouteTableArgs{
				VpcId: b.vpcResource.ID(),
				Tags:  b.tags(name, spec.RouteTableTags),
			}, b.parentOpt)
		if err != nil {
			return fmt.Errorf("failed to create intra route table %d in VPC %q: %w",
				i, b.args.Name, err)
		}
		b.intraRouteTables = append(b.intraRouteTables, rt)
	}

	return b.associateSubnets("intra", subnets, b.intraRouteTables, func(i int) int {
		if spec.CreateMultipleRouteTables {
			return i
		}
		return 0
	})
}

// createOutpostSubnets creates subnets on an AWS Outpost.
//
// Outpost subnets have no route table of their own and join the private ones. They also
// all sit in a single availability zone rather than spreading across the VPC's list.
func (b *builder) createOutpostSubnets() error {
	spec := b.args.Outpost
	if spec == nil || len(spec.Cidrs) == 0 {
		return nil
	}

	subnets, err := b.createSubnets(subnetParams{
		kind:                        "outpost",
		cidrs:                       spec.Cidrs,
		names:                       spec.Names,
		suffix:                      suffixOr(spec.Suffix, "outpost"),
		tags:                        spec.Tags,
		networkAcl:                  spec.NetworkAcl,
		fixedAz:                     spec.OutpostAz,
		outpostArn:                  spec.OutpostArn,
		customerOwnedIpv4Pool:       spec.CustomerOwnedIpv4Pool,
		mapCustomerOwnedIpOnLaunch:  spec.MapCustomerOwnedIpOnLaunch,
		ipv6Prefixes:                spec.Ipv6Prefixes,
		assignIpv6AddressOnCreation: spec.AssignIpv6AddressOnCreation,
		ipv6Native:                  spec.Ipv6Native,
		enableDns64:                 spec.EnableDns64,
	})
	if err != nil {
		return err
	}
	b.outpostSubnets = subnets

	return b.associateSubnets("outpost", subnets, b.privateRouteTables, func(i int) int {
		if b.strategy == NatGatewayStrategySingle {
			return 0
		}
		return i
	})
}

// associateSubnets attaches each subnet to a route table, using indexFn to choose which.
// It is a no-op when there are no tables to attach to.
func (b *builder) associateSubnets(
	kind string, subnets []*ec2.Subnet, tables []*ec2.RouteTable, indexFn func(int) int,
) error {
	if len(tables) == 0 {
		return nil
	}
	for i := range subnets {
		if _, err := ec2.NewRouteTableAssociation(b.ctx,
			fmt.Sprintf("%s-%s-rta-%d", b.name, kind, i),
			&ec2.RouteTableAssociationArgs{
				SubnetId:     subnets[i].ID(),
				RouteTableId: atIndex(tables, indexFn(i)).ID(),
			}, b.parentOpt); err != nil {
			return fmt.Errorf("failed to associate %s subnet %d in VPC %q: %w",
				kind, i, b.args.Name, err)
		}
	}
	return nil
}

// Subnet group name accessors, returning an empty string when the group was not created.

func subnetGroupName(g *rds.SubnetGroup) pulumi.StringOutput {
	if g == nil {
		return pulumi.String("").ToStringOutput()
	}
	return g.Name
}

func redshiftSubnetGroupName(g *redshift.SubnetGroup) pulumi.StringOutput {
	if g == nil {
		return pulumi.String("").ToStringOutput()
	}
	return g.Name
}

func elasticacheSubnetGroupName(g *elasticache.SubnetGroup) pulumi.StringOutput {
	if g == nil {
		return pulumi.String("").ToStringOutput()
	}
	return g.Name
}
