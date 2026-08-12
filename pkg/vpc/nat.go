package vpc

import (
	"fmt"

	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/ec2"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

// createNatGateways provisions Elastic IPs, NAT gateways, and the private route table
// routes that point at them.
func (b *builder) createNatGateways() error {
	if b.strategy == NatGatewayStrategyNone || b.natCount == 0 {
		return nil
	}

	if err := b.createNatEips(); err != nil {
		return err
	}
	if err := b.createNatGatewayResources(); err != nil {
		return err
	}
	return b.createNatRoutes()
}

// natDependsOn reproduces upstream's `depends_on = [aws_internet_gateway.this]` on both
// the Elastic IPs and the NAT gateways. There is no data flow between them, so the
// dependency has to be explicit or AWS may reject the allocation.
func (b *builder) natDependsOn() pulumi.ResourceOption {
	if b.internetGateway == nil {
		return pulumi.ResourceOption(pulumi.DependsOn(nil))
	}
	return pulumi.DependsOn([]pulumi.Resource{b.internetGateway})
}

// createNatEips allocates the Elastic IPs for zonal NAT gateways.
//
// Regional gateways in automatic mode allocate no Elastic IPs here at all: AWS allocates
// and associates them itself, and that is the recommended mode. Regional gateways in
// managed-manual mode allocate one batch per listed availability zone instead.
func (b *builder) createNatEips() error {
	spec := b.args.NatGateway

	if b.strategy == NatGatewayStrategyRegional {
		return b.createRegionalNatEips()
	}
	if spec != nil && spec.ReuseIps {
		// The caller owns the addresses; validation has already checked the count.
		return nil
	}

	var eipTags map[string]string
	if spec != nil {
		eipTags = spec.EipTags
	}

	for i := 0; i < b.natCount; i++ {
		eip, err := ec2.NewEip(b.ctx,
			fmt.Sprintf("%s-nat-eip-%d", b.name, i),
			&ec2.EipArgs{
				Domain: pulumi.String("vpc"),
				Tags:   b.tags(natResourceName(b.args.Name, b.strategy, b.azs, i), eipTags),
			},
			b.parentOpt,
			b.natDependsOn(),
		)
		if err != nil {
			return fmt.Errorf("failed to allocate NAT Elastic IP %d in VPC %q: %w",
				i, b.args.Name, err)
		}
		b.natEips = append(b.natEips, eip)
	}

	return nil
}

// createRegionalNatEips allocates Elastic IPs for a regional gateway in managed-manual
// mode, where the caller names the availability zones and this component owns the
// addresses.
func (b *builder) createRegionalNatEips() error {
	spec := b.args.NatGateway
	if spec == nil || spec.Regional == nil || len(spec.Regional.ManagedAvailabilityZones) == 0 {
		// Automatic mode, or manual mode with caller-supplied allocation IDs. Either
		// way there is nothing for us to allocate.
		return nil
	}

	r := spec.Regional
	perAz := r.EipsPerAvailabilityZone
	if perAz == 0 {
		perAz = 1
	}

	for _, az := range r.ManagedAvailabilityZones {
		for j := 0; j < perAz; j++ {
			eip, err := ec2.NewEip(b.ctx,
				fmt.Sprintf("%s-nat-eip-%s-%d", b.name, az, j),
				&ec2.EipArgs{
					Domain: pulumi.String("vpc"),
					Tags:   b.tags(fmt.Sprintf("%s-%s", b.args.Name, az), spec.EipTags),
				},
				b.parentOpt,
				b.natDependsOn(),
			)
			if err != nil {
				return fmt.Errorf("failed to allocate regional NAT Elastic IP in zone %s for VPC %q: %w",
					az, b.args.Name, err)
			}
			b.natEips = append(b.natEips, eip)
		}
	}

	return nil
}

func (b *builder) createNatGatewayResources() error {
	if b.strategy == NatGatewayStrategyRegional {
		return b.createRegionalNatGateway()
	}
	return b.createZonalNatGateways()
}

// createZonalNatGateways reproduces upstream's aws_nat_gateway.this.
func (b *builder) createZonalNatGateways() error {
	spec := b.args.NatGateway

	var natTags map[string]string
	if spec != nil {
		natTags = spec.Tags
	}

	for i := 0; i < b.natCount; i++ {
		// Upstream: element(local.nat_gateway_ips, single ? 0 : count.index)
		// and       element(aws_subnet.public[*].id, single ? 0 : count.index).
		idx := natIndex(b.strategy, i)

		var allocationID pulumi.StringInput
		if spec != nil && spec.ReuseIps {
			allocationID = pulumi.String(atIndex(spec.ExternalIpIds, idx))
		} else {
			allocationID = atIndex(b.natEips, idx).AllocationId
		}

		nat, err := ec2.NewNatGateway(b.ctx,
			fmt.Sprintf("%s-nat-%d", b.name, i),
			&ec2.NatGatewayArgs{
				AllocationId: allocationID,
				SubnetId:     atIndex(b.publicSubnets, idx).ID(),
				Tags:         b.tags(natResourceName(b.args.Name, b.strategy, b.azs, i), natTags),
			},
			b.parentOpt,
			b.natDependsOn(),
		)
		if err != nil {
			return fmt.Errorf("failed to create NAT gateway %d in VPC %q: %w", i, b.args.Name, err)
		}
		b.natGateways = append(b.natGateways, nat)
	}

	return nil
}

// createRegionalNatGateway creates a single AWS regional NAT gateway.
//
// A regional gateway attaches to the VPC rather than to a subnet: VpcId is set and
// SubnetId must be left unset. AWS creates a managed route table for it, pre-configured
// with a default route to the internet gateway, exposed as RouteTableId.
func (b *builder) createRegionalNatGateway() error {
	spec := b.args.NatGateway

	var natTags map[string]string
	if spec != nil {
		natTags = spec.Tags
	}

	args := &ec2.NatGatewayArgs{
		AvailabilityMode: pulumi.String(availabilityModeRegional),
		ConnectivityType: pulumi.String(connectivityTypePublic),
		VpcId:            b.vpcResource.ID(),
		Tags:             b.tags(natResourceName(b.args.Name, b.strategy, b.azs, 0), natTags),
	}

	// Supplying availability zone addresses selects MANUAL mode and permanently disables
	// AWS auto-expansion. Omitting them entirely selects automatic mode, which is the
	// recommended default.
	if addrs := b.regionalAzAddresses(); addrs != nil {
		args.AvailabilityZoneAddresses = addrs
	}

	nat, err := ec2.NewNatGateway(b.ctx,
		fmt.Sprintf("%s-nat-regional", b.name),
		args,
		b.parentOpt,
		b.natDependsOn(),
	)
	if err != nil {
		return fmt.Errorf("failed to create regional NAT gateway in VPC %q: %w", b.args.Name, err)
	}
	b.natGateways = append(b.natGateways, nat)

	return nil
}

// regionalAzAddresses builds the manual-mode zone-to-Elastic-IP bindings, from either
// caller-supplied allocation IDs or the addresses this component allocated. Returns nil
// for automatic mode.
func (b *builder) regionalAzAddresses() ec2.NatGatewayAvailabilityZoneAddressArrayInput {
	spec := b.args.NatGateway
	if spec == nil || spec.Regional == nil || !spec.Regional.isManualMode() {
		return nil
	}

	r := spec.Regional

	if len(r.AvailabilityZoneAddresses) > 0 {
		out := make(ec2.NatGatewayAvailabilityZoneAddressArray, 0, len(r.AvailabilityZoneAddresses))
		for _, addr := range r.AvailabilityZoneAddresses {
			entry := &ec2.NatGatewayAvailabilityZoneAddressArgs{
				AllocationIds: pulumi.ToStringArray(addr.AllocationIds),
			}
			// Validation guarantees exactly one of the two is set.
			if addr.AvailabilityZone != "" {
				entry.AvailabilityZone = pulumi.String(addr.AvailabilityZone)
			} else {
				entry.AvailabilityZoneId = pulumi.String(addr.AvailabilityZoneId)
			}
			out = append(out, entry)
		}
		return out
	}

	// Managed-manual mode: bind the Elastic IPs we allocated back to the zones they were
	// allocated for, in the same order createRegionalNatEips produced them.
	perAz := r.EipsPerAvailabilityZone
	if perAz == 0 {
		perAz = 1
	}

	out := make(ec2.NatGatewayAvailabilityZoneAddressArray, 0, len(r.ManagedAvailabilityZones))
	for i, az := range r.ManagedAvailabilityZones {
		ids := make(pulumi.StringArray, 0, perAz)
		for j := 0; j < perAz; j++ {
			ids = append(ids, atIndex(b.natEips, i*perAz+j).AllocationId)
		}
		out = append(out, &ec2.NatGatewayAvailabilityZoneAddressArgs{
			AvailabilityZone: pulumi.String(az),
			AllocationIds:    ids,
		})
	}
	return out
}

// createNatRoutes points each private route table at a NAT gateway.
//
// There is deliberately no Regional special case. atIndex wraps and the regional
// gateway count is one, so i % 1 == 0 for every i and every route targets the single
// gateway. The same loop serves all five strategies.
func (b *builder) createNatRoutes() error {
	spec := b.args.NatGateway
	if !spec.createPrivateRoute() {
		return nil
	}
	if len(b.privateRouteTables) == 0 || len(b.natGateways) == 0 {
		return nil
	}

	destination := spec.destinationCidrBlock()

	for i := range b.privateRouteTables {
		if _, err := ec2.NewRoute(b.ctx,
			fmt.Sprintf("%s-private-nat-route-%d", b.name, i),
			&ec2.RouteArgs{
				RouteTableId:         b.privateRouteTables[i].ID(),
				DestinationCidrBlock: pulumi.String(destination),
				NatGatewayId:         atIndex(b.natGateways, i).ID(),
			},
			b.parentOpt,
			// Upstream sets timeouts { create = "5m" } on this route.
			pulumi.Timeouts(&pulumi.CustomTimeouts{Create: "5m"}),
		); err != nil {
			return fmt.Errorf("failed to create private NAT route %d in VPC %q: %w",
				i, b.args.Name, err)
		}
	}

	return nil
}

// assignNatOutputs populates the NAT-related outputs.
//
// Under the Regional strategy the per-zone detail lives in RegionalNatGatewayAddresses
// rather than in the top-level scalars, which are meaningless for a gateway that spans
// zones. Those lists are sorted before being emitted because AWS does not guarantee
// their order, and unsorted output produces a spurious diff on every refresh.
func (b *builder) assignNatOutputs(v *Vpc) {
	v.RegionalNatGatewayRouteTableId = pulumi.String("").ToStringOutput()

	if len(b.natGateways) == 0 {
		empty := pulumi.StringArray{}.ToStringArrayOutput()
		v.NatGatewayIds = empty
		v.NatAllocationIds = empty
		v.NatPublicIps = empty
		v.NatGatewayInterfaceIds = empty
		return
	}

	ids := make(pulumi.StringArray, len(b.natGateways))
	for i, n := range b.natGateways {
		ids[i] = n.ID()
	}
	v.NatGatewayIds = ids.ToStringArrayOutput()

	if b.strategy == NatGatewayStrategyRegional {
		nat := b.natGateways[0]
		v.RegionalNatGatewayRouteTableId = nat.RouteTableId
		v.NatAllocationIds = regionalAddressField(nat, func(a ec2.NatGatewayRegionalNatGatewayAddress) *string {
			return a.AllocationId
		})
		v.NatPublicIps = regionalAddressField(nat, func(a ec2.NatGatewayRegionalNatGatewayAddress) *string {
			return a.PublicIp
		})
		v.NatGatewayInterfaceIds = regionalAddressField(nat, func(a ec2.NatGatewayRegionalNatGatewayAddress) *string {
			return a.NetworkInterfaceId
		})
		return
	}

	spec := b.args.NatGateway

	allocations := make(pulumi.StringArray, 0, b.natCount)
	publicIps := make(pulumi.StringArray, 0, b.natCount)
	if spec != nil && spec.ReuseIps {
		for _, id := range spec.ExternalIpIds {
			allocations = append(allocations, pulumi.String(id))
		}
		for _, ip := range spec.ExternalIps {
			publicIps = append(publicIps, pulumi.String(ip))
		}
	} else {
		for _, e := range b.natEips {
			allocations = append(allocations, e.AllocationId)
			publicIps = append(publicIps, e.PublicIp)
		}
	}
	v.NatAllocationIds = allocations.ToStringArrayOutput()
	v.NatPublicIps = publicIps.ToStringArrayOutput()

	enis := make(pulumi.StringArray, len(b.natGateways))
	for i, n := range b.natGateways {
		enis[i] = n.NetworkInterfaceId
	}
	v.NatGatewayInterfaceIds = enis.ToStringArrayOutput()
}

// regionalAddressField projects one field out of a regional gateway's per-zone address
// list, dropping nils and sorting for stability.
func regionalAddressField(
	nat *ec2.NatGateway,
	pick func(ec2.NatGatewayRegionalNatGatewayAddress) *string,
) pulumi.StringArrayOutput {
	return nat.RegionalNatGatewayAddresses.ApplyT(
		func(addrs []ec2.NatGatewayRegionalNatGatewayAddress) []string {
			out := make([]string, 0, len(addrs))
			for _, a := range addrs {
				if v := pick(a); v != nil && *v != "" {
					out = append(out, *v)
				}
			}
			sortStrings(out)
			return out
		},
	).(pulumi.StringArrayOutput)
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
