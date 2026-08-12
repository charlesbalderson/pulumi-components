package vpc

import (
	"fmt"

	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/ec2"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

// createPublicRouteTables creates the public route tables, their default route to the
// internet gateway, and the subnet associations.
//
// Upstream creates either one table per public subnet or a single shared one, gated on
// create_multiple_public_route_tables.
func (b *builder) createPublicRouteTables() error {
	spec := b.args.Public

	count := 1
	if spec.CreateMultipleRouteTables {
		count = len(b.publicSubnets)
	}

	suffix := suffixOr(spec.Suffix, "public")

	for i := 0; i < count; i++ {
		// A shared table needs no zone suffix; per-subnet tables get one.
		name := fmt.Sprintf("%s-%s", b.args.Name, suffix)
		if spec.CreateMultipleRouteTables {
			name = zoneName(fmt.Sprintf("%s-%s", b.args.Name, suffix), b.azs, i)
		}

		rt, err := ec2.NewRouteTable(b.ctx,
			fmt.Sprintf("%s-public-rt-%d", b.name, i),
			&ec2.RouteTableArgs{
				VpcId: b.vpcResource.ID(),
				Tags:  b.tags(name, spec.RouteTableTags),
			}, b.parentOpt)
		if err != nil {
			return fmt.Errorf("failed to create public route table %d in VPC %q: %w",
				i, b.args.Name, err)
		}
		b.publicRouteTables = append(b.publicRouteTables, rt)

		if b.internetGateway != nil {
			if _, err := ec2.NewRoute(b.ctx,
				fmt.Sprintf("%s-public-igw-route-%d", b.name, i),
				&ec2.RouteArgs{
					RouteTableId:         rt.ID(),
					DestinationCidrBlock: pulumi.String("0.0.0.0/0"),
					GatewayId:            b.internetGateway.ID(),
				},
				b.parentOpt,
				pulumi.Timeouts(&pulumi.CustomTimeouts{Create: "5m"}),
			); err != nil {
				return fmt.Errorf("failed to create public internet route %d in VPC %q: %w",
					i, b.args.Name, err)
			}

			if b.args.Ipv6.enabled() {
				if _, err := ec2.NewRoute(b.ctx,
					fmt.Sprintf("%s-public-ipv6-igw-route-%d", b.name, i),
					&ec2.RouteArgs{
						RouteTableId:             rt.ID(),
						DestinationIpv6CidrBlock: pulumi.String("::/0"),
						GatewayId:                b.internetGateway.ID(),
					},
					b.parentOpt,
					pulumi.Timeouts(&pulumi.CustomTimeouts{Create: "5m"}),
				); err != nil {
					return fmt.Errorf("failed to create public IPv6 internet route %d in VPC %q: %w",
						i, b.args.Name, err)
				}
			}
		}
	}

	for i := range b.publicSubnets {
		// A shared table means every subnet associates with index 0; per-subnet tables
		// mean each associates with its own.
		rtIndex := 0
		if spec.CreateMultipleRouteTables {
			rtIndex = i
		}
		if _, err := ec2.NewRouteTableAssociation(b.ctx,
			fmt.Sprintf("%s-public-rta-%d", b.name, i),
			&ec2.RouteTableAssociationArgs{
				SubnetId:     b.publicSubnets[i].ID(),
				RouteTableId: atIndex(b.publicRouteTables, rtIndex).ID(),
			}, b.parentOpt); err != nil {
			return fmt.Errorf("failed to associate public subnet %d in VPC %q: %w",
				i, b.args.Name, err)
		}
	}

	return nil
}

// createPrivateRouteTables creates the private route tables and their associations.
//
// The table count is privateRouteTableCount, which is derived from the NAT strategy
// rather than from the number of private subnets. Under OnePerAz with more private
// subnets than availability zones there are fewer tables than subnets, and the
// associations wrap around via atIndex.
func (b *builder) createPrivateRouteTables() error {
	spec := b.args.Private
	suffix := suffixOr(spec.Suffix, "private")

	count := b.privateRtCount
	if count == 0 {
		count = len(b.privateSubnets)
	}

	for i := 0; i < count; i++ {
		// A single shared table needs no zone suffix.
		name := zoneName(fmt.Sprintf("%s-%s", b.args.Name, suffix), b.azs, i)
		if b.strategy == NatGatewayStrategySingle {
			name = fmt.Sprintf("%s-%s", b.args.Name, suffix)
		}

		rt, err := ec2.NewRouteTable(b.ctx,
			fmt.Sprintf("%s-private-rt-%d", b.name, i),
			&ec2.RouteTableArgs{
				VpcId: b.vpcResource.ID(),
				Tags:  b.tags(name, spec.RouteTableTags),
			}, b.parentOpt)
		if err != nil {
			return fmt.Errorf("failed to create private route table %d in VPC %q: %w",
				i, b.args.Name, err)
		}
		b.privateRouteTables = append(b.privateRouteTables, rt)
	}

	for i := range b.privateSubnets {
		rtIndex := i
		if b.strategy == NatGatewayStrategySingle {
			rtIndex = 0
		}
		if _, err := ec2.NewRouteTableAssociation(b.ctx,
			fmt.Sprintf("%s-private-rta-%d", b.name, i),
			&ec2.RouteTableAssociationArgs{
				SubnetId:     b.privateSubnets[i].ID(),
				RouteTableId: atIndex(b.privateRouteTables, rtIndex).ID(),
			}, b.parentOpt); err != nil {
			return fmt.Errorf("failed to associate private subnet %d in VPC %q: %w",
				i, b.args.Name, err)
		}
	}

	return nil
}
