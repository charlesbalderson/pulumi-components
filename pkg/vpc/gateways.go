package vpc

import (
	"fmt"
	"sort"

	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/ec2"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

// dns64Destination is the well-known NAT64 prefix. IPv6-only subnets with DNS64 enabled
// synthesise AAAA records inside it, and traffic to it must reach a NAT gateway to be
// translated back to IPv4.
const dns64Destination = "64:ff9b::/96"

// createSecondaryCidrBlocks associates additional IPv4 CIDR blocks with the VPC.
func (b *builder) createSecondaryCidrBlocks() error {
	for i, cidr := range b.args.SecondaryCidrBlocks {
		assoc, err := ec2.NewVpcIpv4CidrBlockAssociation(b.ctx,
			fmt.Sprintf("%s-secondary-cidr-%d", b.name, i),
			&ec2.VpcIpv4CidrBlockAssociationArgs{
				VpcId:     b.vpcResource.ID(),
				CidrBlock: pulumi.String(cidr),
			}, b.parentOpt)
		if err != nil {
			return fmt.Errorf("failed to associate secondary CIDR %q with VPC %q: %w",
				cidr, b.args.Name, err)
		}
		b.secondaryCidrAssociations = append(b.secondaryCidrAssociations, assoc)
	}
	return nil
}

// subnetDependsOn makes subnets wait for the secondary CIDR associations.
//
// Without it, a destroy can try to release a secondary CIDR block while subnets carved
// out of it still exist, which AWS rejects. Ordering the creation this way makes Pulumi
// reverse it correctly on the way down.
func (b *builder) subnetDependsOn() pulumi.ResourceOption {
	if len(b.secondaryCidrAssociations) == 0 {
		return pulumi.DependsOn(nil)
	}
	deps := make([]pulumi.Resource, len(b.secondaryCidrAssociations))
	for i, a := range b.secondaryCidrAssociations {
		deps[i] = a
	}
	return pulumi.DependsOn(deps)
}

// createDhcpOptions creates and associates a DHCP option set.
func (b *builder) createDhcpOptions() error {
	spec := b.args.DhcpOptions
	if spec == nil {
		return nil
	}

	args := &ec2.VpcDhcpOptionsArgs{
		Tags: b.tags(b.args.Name, spec.Tags),
	}
	if spec.DomainName != "" {
		args.DomainName = pulumi.String(spec.DomainName)
	}
	servers := spec.DomainNameServers
	if len(servers) == 0 {
		servers = []string{"AmazonProvidedDNS"}
	}
	args.DomainNameServers = pulumi.ToStringArray(servers)
	if len(spec.NtpServers) > 0 {
		args.NtpServers = pulumi.ToStringArray(spec.NtpServers)
	}
	if len(spec.NetbiosNameServers) > 0 {
		args.NetbiosNameServers = pulumi.ToStringArray(spec.NetbiosNameServers)
	}
	if spec.NetbiosNodeType != "" {
		args.NetbiosNodeType = pulumi.String(spec.NetbiosNodeType)
	}
	if spec.Ipv6AddressPreferredLeaseTime > 0 {
		args.Ipv6AddressPreferredLeaseTime = pulumi.String(
			fmt.Sprintf("%d", spec.Ipv6AddressPreferredLeaseTime))
	}

	opts, err := ec2.NewVpcDhcpOptions(b.ctx, fmt.Sprintf("%s-dhcp", b.name), args, b.parentOpt)
	if err != nil {
		return fmt.Errorf("failed to create DHCP options for VPC %q: %w", b.args.Name, err)
	}

	if _, err := ec2.NewVpcDhcpOptionsAssociation(b.ctx,
		fmt.Sprintf("%s-dhcp-assoc", b.name),
		&ec2.VpcDhcpOptionsAssociationArgs{
			VpcId:         b.vpcResource.ID(),
			DhcpOptionsId: opts.ID(),
		}, b.parentOpt); err != nil {
		return fmt.Errorf("failed to associate DHCP options with VPC %q: %w", b.args.Name, err)
	}

	return nil
}

// createEgressOnlyInternetGateway creates the IPv6 equivalent of a NAT gateway: outbound
// connectivity for IPv6 subnets, with no inbound.
//
// It is only meaningful with IPv6 enabled, so it is skipped otherwise regardless of the
// spec.
func (b *builder) createEgressOnlyInternetGateway() error {
	if !b.args.Ipv6.enabled() || !b.args.EgressOnlyInternetGateway.createEgressOnlyIgw() {
		return nil
	}

	var tags map[string]string
	if b.args.EgressOnlyInternetGateway != nil {
		tags = b.args.EgressOnlyInternetGateway.Tags
	}

	eigw, err := ec2.NewEgressOnlyInternetGateway(b.ctx,
		fmt.Sprintf("%s-eigw", b.name),
		&ec2.EgressOnlyInternetGatewayArgs{
			VpcId: b.vpcResource.ID(),
			Tags:  b.tags(b.args.Name, tags),
		}, b.parentOpt)
	if err != nil {
		return fmt.Errorf("failed to create egress-only internet gateway for VPC %q: %w",
			b.args.Name, err)
	}
	b.egressOnlyInternetGateway = eigw

	// Give every private route table an IPv6 default route through it.
	for i := range b.privateRouteTables {
		if _, err := ec2.NewRoute(b.ctx,
			fmt.Sprintf("%s-private-ipv6-egress-route-%d", b.name, i),
			&ec2.RouteArgs{
				RouteTableId:             b.privateRouteTables[i].ID(),
				DestinationIpv6CidrBlock: pulumi.String("::/0"),
				EgressOnlyGatewayId:      eigw.ID(),
			},
			b.parentOpt,
			pulumi.Timeouts(&pulumi.CustomTimeouts{Create: "5m"}),
		); err != nil {
			return fmt.Errorf("failed to create private IPv6 egress route %d in VPC %q: %w",
				i, b.args.Name, err)
		}
	}

	return nil
}

// createDns64Routes points the NAT64 prefix at the NAT gateways so that IPv6-only
// workloads using DNS64 can reach IPv4-only destinations.
func (b *builder) createDns64Routes() error {
	if !b.args.Ipv6.enabled() || len(b.natGateways) == 0 || len(b.privateRouteTables) == 0 {
		return nil
	}
	if !b.args.NatGateway.createPrivateRoute() {
		return nil
	}

	for i := range b.privateRouteTables {
		if _, err := ec2.NewRoute(b.ctx,
			fmt.Sprintf("%s-private-dns64-route-%d", b.name, i),
			&ec2.RouteArgs{
				RouteTableId:             b.privateRouteTables[i].ID(),
				DestinationIpv6CidrBlock: pulumi.String(dns64Destination),
				NatGatewayId:             atIndex(b.natGateways, i).ID(),
			},
			b.parentOpt,
			pulumi.Timeouts(&pulumi.CustomTimeouts{Create: "5m"}),
		); err != nil {
			return fmt.Errorf("failed to create private DNS64 route %d in VPC %q: %w",
				i, b.args.Name, err)
		}
	}
	return nil
}

// createVpnGateway creates or attaches a virtual private gateway and sets up route
// propagation into whichever route tables were requested.
func (b *builder) createVpnGateway() error {
	spec := b.args.VpnGateway
	if spec == nil {
		return nil
	}

	var vgwID pulumi.StringInput

	switch {
	case spec.Create:
		args := &ec2.VpnGatewayArgs{
			VpcId: b.vpcResource.ID(),
			Tags:  b.tags(b.args.Name, spec.Tags),
		}
		if spec.AmazonSideAsn != "" {
			args.AmazonSideAsn = pulumi.String(spec.AmazonSideAsn)
		}
		if spec.AvailabilityZone != "" {
			args.AvailabilityZone = pulumi.String(spec.AvailabilityZone)
		}
		vgw, err := ec2.NewVpnGateway(b.ctx, fmt.Sprintf("%s-vgw", b.name), args, b.parentOpt)
		if err != nil {
			return fmt.Errorf("failed to create VPN gateway for VPC %q: %w", b.args.Name, err)
		}
		b.vpnGateway = vgw
		vgwID = vgw.ID()

	case spec.ExistingId != "":
		if _, err := ec2.NewVpnGatewayAttachment(b.ctx,
			fmt.Sprintf("%s-vgw-attach", b.name),
			&ec2.VpnGatewayAttachmentArgs{
				VpcId:        b.vpcResource.ID(),
				VpnGatewayId: pulumi.String(spec.ExistingId),
			}, b.parentOpt); err != nil {
			return fmt.Errorf("failed to attach VPN gateway %q to VPC %q: %w",
				spec.ExistingId, b.args.Name, err)
		}
		vgwID = pulumi.String(spec.ExistingId)

	default:
		return nil
	}

	propagations := []struct {
		enabled bool
		kind    string
		tables  []*ec2.RouteTable
	}{
		{spec.PropagateToPublicRouteTables, "public", b.publicRouteTables},
		{spec.PropagateToPrivateRouteTables, "private", b.privateRouteTables},
		{spec.PropagateToIntraRouteTables, "intra", b.intraRouteTables},
	}

	for _, prop := range propagations {
		if !prop.enabled {
			continue
		}
		for i := range prop.tables {
			if _, err := ec2.NewVpnGatewayRoutePropagation(b.ctx,
				fmt.Sprintf("%s-vgw-propagation-%s-%d", b.name, prop.kind, i),
				&ec2.VpnGatewayRoutePropagationArgs{
					RouteTableId: prop.tables[i].ID(),
					VpnGatewayId: vgwID,
				}, b.parentOpt); err != nil {
				return fmt.Errorf("failed to propagate VPN routes into %s route table %d in VPC %q: %w",
					prop.kind, i, b.args.Name, err)
			}
		}
	}

	return nil
}

// createCustomerGateways creates the on-premises ends of VPN connections.
//
// These are keyed by an arbitrary identifier rather than positional, because they
// describe distinct named sites and adding one should not renumber the others.
func (b *builder) createCustomerGateways() error {
	for _, key := range sortedCustomerGatewayKeys(b.args.CustomerGateways) {
		spec := b.args.CustomerGateways[key]
		asn := spec.BgpAsn
		if asn == 0 {
			asn = 65000
		}

		args := &ec2.CustomerGatewayArgs{
			Type:      pulumi.String("ipsec.1"),
			IpAddress: pulumi.String(spec.IpAddress),
			BgpAsn:    pulumi.String(fmt.Sprintf("%d", asn)),
			Tags:      b.tags(fmt.Sprintf("%s-%s", b.args.Name, key), spec.Tags),
		}
		if spec.BgpAsnExtended > 0 {
			args.BgpAsnExtended = pulumi.String(fmt.Sprintf("%d", spec.BgpAsnExtended))
		}
		if spec.DeviceName != "" {
			args.DeviceName = pulumi.String(spec.DeviceName)
		}

		cgw, err := ec2.NewCustomerGateway(b.ctx,
			fmt.Sprintf("%s-cgw-%s", b.name, key), args, b.parentOpt)
		if err != nil {
			return fmt.Errorf("failed to create customer gateway %q for VPC %q: %w",
				key, b.args.Name, err)
		}
		b.customerGateways = append(b.customerGateways, cgw)
	}
	return nil
}

func sortedCustomerGatewayKeys(gateways map[string]CustomerGatewaySpec) []string {
	keys := make([]string, 0, len(gateways))
	for key := range gateways {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
