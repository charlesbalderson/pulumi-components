package vpc

import (
	"fmt"

	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/ec2"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

// createNetworkAcl gives one subnet family its own network ACL, replacing the VPC's
// default for those subnets.
//
// A dedicated ACL denies everything it is not told to allow, so a spec with no rules
// makes the subnets unreachable. That is the caller's choice to make, but it is worth
// knowing; it is called out in NetworkAclSpec's documentation.
func (b *builder) createNetworkAcl(prm subnetParams, subnets []*ec2.Subnet) error {
	if prm.networkAcl == nil || len(subnets) == 0 {
		return nil
	}
	spec := prm.networkAcl

	acl, err := ec2.NewNetworkAcl(b.ctx,
		fmt.Sprintf("%s-%s-acl", b.name, prm.kind),
		&ec2.NetworkAclArgs{
			VpcId:     b.vpcResource.ID(),
			SubnetIds: subnetIds(subnets),
			Tags:      b.tags(fmt.Sprintf("%s-%s", b.args.Name, prm.suffix), spec.Tags),
		}, b.parentOpt)
	if err != nil {
		return fmt.Errorf("failed to create %s network ACL in VPC %q: %w",
			prm.kind, b.args.Name, err)
	}

	if err := b.createNetworkAclRules(acl, prm.kind, "inbound", spec.InboundRules, false); err != nil {
		return err
	}
	return b.createNetworkAclRules(acl, prm.kind, "outbound", spec.OutboundRules, true)
}

func (b *builder) createNetworkAclRules(
	acl *ec2.NetworkAcl, kind, direction string, rules []NetworkAclRule, egress bool,
) error {
	for i, rule := range rules {
		protocol := rule.Protocol
		if protocol == "" {
			protocol = "-1"
		}

		args := &ec2.NetworkAclRuleArgs{
			NetworkAclId: acl.ID(),
			RuleNumber:   pulumi.Int(rule.RuleNumber),
			RuleAction:   pulumi.String(rule.Action),
			Protocol:     pulumi.String(protocol),
			Egress:       pulumi.Bool(egress),
		}

		// Port ranges are meaningless for "all protocols" and AWS rejects them.
		if protocol != "-1" {
			args.FromPort = pulumi.Int(rule.FromPort)
			args.ToPort = pulumi.Int(rule.ToPort)
		}
		if rule.CidrBlock != "" {
			args.CidrBlock = pulumi.String(rule.CidrBlock)
		}
		if rule.Ipv6CidrBlock != "" {
			args.Ipv6CidrBlock = pulumi.String(rule.Ipv6CidrBlock)
		}
		if rule.IcmpType != 0 || rule.IcmpCode != 0 {
			args.IcmpType = pulumi.Int(rule.IcmpType)
			args.IcmpCode = pulumi.Int(rule.IcmpCode)
		}

		if _, err := ec2.NewNetworkAclRule(b.ctx,
			fmt.Sprintf("%s-%s-acl-%s-%d", b.name, kind, direction, i),
			args, b.parentOpt); err != nil {
			return fmt.Errorf("failed to create %s %s network ACL rule %d in VPC %q: %w",
				kind, direction, rule.RuleNumber, b.args.Name, err)
		}
	}
	return nil
}

// adoptDefaultResources brings the security group, network ACL and route table that AWS
// creates with every VPC under Pulumi's management.
//
// These resources cannot be created or destroyed — AWS makes them with the VPC and
// deletes them with it. Adopting them lets their configuration be managed; on destroy
// Pulumi simply stops tracking them.
func (b *builder) adoptDefaultResources() error {
	spec := b.args.Defaults
	if spec == nil {
		return nil
	}
	if err := b.adoptDefaultSecurityGroup(); err != nil {
		return err
	}
	if err := b.adoptDefaultNetworkAcl(); err != nil {
		return err
	}
	return b.adoptDefaultRouteTable()
}

// adoptDefaultSecurityGroup takes over the VPC's default security group.
//
// Adopting it with no rules revokes its defaults, which allow unrestricted traffic
// between everything assigned to the group. That is usually the point of adopting it.
func (b *builder) adoptDefaultSecurityGroup() error {
	spec := b.args.Defaults.SecurityGroup
	if spec == nil || !spec.Manage {
		return nil
	}

	name := spec.Name
	if name == "" {
		name = fmt.Sprintf("%s-default", b.args.Name)
	}

	sg, err := ec2.NewDefaultSecurityGroup(b.ctx,
		fmt.Sprintf("%s-default-sg", b.name),
		&ec2.DefaultSecurityGroupArgs{
			VpcId:   b.vpcResource.ID(),
			Ingress: defaultSecurityGroupRules(spec.Ingress),
			Egress:  defaultSecurityGroupEgressRules(spec.Egress),
			Tags:    b.tags(name, spec.Tags),
		}, b.parentOpt)
	if err != nil {
		return fmt.Errorf("failed to adopt the default security group in VPC %q: %w",
			b.args.Name, err)
	}

	b.defaultSecurityGroup = sg
	return nil
}

func defaultSecurityGroupRules(rules []DefaultSecurityGroupRule) ec2.DefaultSecurityGroupIngressArray {
	out := make(ec2.DefaultSecurityGroupIngressArray, 0, len(rules))
	for _, r := range rules {
		entry := &ec2.DefaultSecurityGroupIngressArgs{
			Protocol: pulumi.String(r.Protocol),
			FromPort: pulumi.Int(r.FromPort),
			ToPort:   pulumi.Int(r.ToPort),
		}
		if len(r.CidrBlocks) > 0 {
			entry.CidrBlocks = pulumi.ToStringArray(r.CidrBlocks)
		}
		if len(r.Ipv6Blocks) > 0 {
			entry.Ipv6CidrBlocks = pulumi.ToStringArray(r.Ipv6Blocks)
		}
		if r.Description != "" {
			entry.Description = pulumi.String(r.Description)
		}
		if r.Self {
			entry.Self = pulumi.Bool(true)
		}
		out = append(out, entry)
	}
	return out
}

func defaultSecurityGroupEgressRules(rules []DefaultSecurityGroupRule) ec2.DefaultSecurityGroupEgressArray {
	out := make(ec2.DefaultSecurityGroupEgressArray, 0, len(rules))
	for _, r := range rules {
		entry := &ec2.DefaultSecurityGroupEgressArgs{
			Protocol: pulumi.String(r.Protocol),
			FromPort: pulumi.Int(r.FromPort),
			ToPort:   pulumi.Int(r.ToPort),
		}
		if len(r.CidrBlocks) > 0 {
			entry.CidrBlocks = pulumi.ToStringArray(r.CidrBlocks)
		}
		if len(r.Ipv6Blocks) > 0 {
			entry.Ipv6CidrBlocks = pulumi.ToStringArray(r.Ipv6Blocks)
		}
		if r.Description != "" {
			entry.Description = pulumi.String(r.Description)
		}
		if r.Self {
			entry.Self = pulumi.Bool(true)
		}
		out = append(out, entry)
	}
	return out
}

func (b *builder) adoptDefaultNetworkAcl() error {
	spec := b.args.Defaults.NetworkAcl
	if spec == nil || !spec.Manage {
		return nil
	}

	name := spec.Name
	if name == "" {
		name = fmt.Sprintf("%s-default", b.args.Name)
	}

	ingress := make(ec2.DefaultNetworkAclIngressArray, 0, len(spec.InboundRules))
	for _, r := range spec.InboundRules {
		ingress = append(ingress, defaultAclIngress(r))
	}
	egress := make(ec2.DefaultNetworkAclEgressArray, 0, len(spec.OutboundRules))
	for _, r := range spec.OutboundRules {
		egress = append(egress, defaultAclEgress(r))
	}

	// SubnetIds is deliberately left unset: the default ACL owns whatever subnets are not
	// explicitly attached elsewhere, and managing that list here fights with the
	// dedicated ACLs created per subnet family.
	acl, err := ec2.NewDefaultNetworkAcl(b.ctx,
		fmt.Sprintf("%s-default-acl", b.name),
		&ec2.DefaultNetworkAclArgs{
			DefaultNetworkAclId: b.vpcResource.DefaultNetworkAclId,
			Ingress:             ingress,
			Egress:              egress,
			Tags:                b.tags(name, spec.Tags),
		},
		b.parentOpt,
		pulumi.IgnoreChanges([]string{"subnetIds"}),
	)
	if err != nil {
		return fmt.Errorf("failed to adopt the default network ACL in VPC %q: %w", b.args.Name, err)
	}

	b.defaultNetworkAcl = acl
	return nil
}

func defaultAclIngress(r NetworkAclRule) ec2.DefaultNetworkAclIngressInput {
	protocol := r.Protocol
	if protocol == "" {
		protocol = "-1"
	}
	entry := &ec2.DefaultNetworkAclIngressArgs{
		RuleNo:   pulumi.Int(r.RuleNumber),
		Action:   pulumi.String(r.Action),
		Protocol: pulumi.String(protocol),
		FromPort: pulumi.Int(r.FromPort),
		ToPort:   pulumi.Int(r.ToPort),
	}
	if r.CidrBlock != "" {
		entry.CidrBlock = pulumi.String(r.CidrBlock)
	}
	if r.Ipv6CidrBlock != "" {
		entry.Ipv6CidrBlock = pulumi.String(r.Ipv6CidrBlock)
	}
	if r.IcmpType != 0 || r.IcmpCode != 0 {
		entry.IcmpType = pulumi.Int(r.IcmpType)
		entry.IcmpCode = pulumi.Int(r.IcmpCode)
	}
	return entry
}

func defaultAclEgress(r NetworkAclRule) ec2.DefaultNetworkAclEgressInput {
	protocol := r.Protocol
	if protocol == "" {
		protocol = "-1"
	}
	entry := &ec2.DefaultNetworkAclEgressArgs{
		RuleNo:   pulumi.Int(r.RuleNumber),
		Action:   pulumi.String(r.Action),
		Protocol: pulumi.String(protocol),
		FromPort: pulumi.Int(r.FromPort),
		ToPort:   pulumi.Int(r.ToPort),
	}
	if r.CidrBlock != "" {
		entry.CidrBlock = pulumi.String(r.CidrBlock)
	}
	if r.Ipv6CidrBlock != "" {
		entry.Ipv6CidrBlock = pulumi.String(r.Ipv6CidrBlock)
	}
	if r.IcmpType != 0 || r.IcmpCode != 0 {
		entry.IcmpType = pulumi.Int(r.IcmpType)
		entry.IcmpCode = pulumi.Int(r.IcmpCode)
	}
	return entry
}

func (b *builder) adoptDefaultRouteTable() error {
	spec := b.args.Defaults.RouteTable
	if spec == nil || !spec.Manage {
		return nil
	}

	name := spec.Name
	if name == "" {
		name = fmt.Sprintf("%s-default", b.args.Name)
	}

	routes := make(ec2.DefaultRouteTableRouteArray, 0, len(spec.Routes))
	for _, r := range spec.Routes {
		entry := &ec2.DefaultRouteTableRouteArgs{}
		if r.CidrBlock != "" {
			entry.CidrBlock = pulumi.String(r.CidrBlock)
		}
		if r.Ipv6CidrBlock != "" {
			entry.Ipv6CidrBlock = pulumi.String(r.Ipv6CidrBlock)
		}
		if r.EgressOnlyGatewayId != "" {
			entry.EgressOnlyGatewayId = pulumi.String(r.EgressOnlyGatewayId)
		}
		if r.GatewayId != "" {
			entry.GatewayId = pulumi.String(r.GatewayId)
		}
		if r.NatGatewayId != "" {
			entry.NatGatewayId = pulumi.String(r.NatGatewayId)
		}
		if r.NetworkInterfaceId != "" {
			entry.NetworkInterfaceId = pulumi.String(r.NetworkInterfaceId)
		}
		if r.TransitGatewayId != "" {
			entry.TransitGatewayId = pulumi.String(r.TransitGatewayId)
		}
		if r.VpcEndpointId != "" {
			entry.VpcEndpointId = pulumi.String(r.VpcEndpointId)
		}
		if r.VpcPeeringConnectionId != "" {
			entry.VpcPeeringConnectionId = pulumi.String(r.VpcPeeringConnectionId)
		}
		routes = append(routes, entry)
	}

	args := &ec2.DefaultRouteTableArgs{
		DefaultRouteTableId: b.vpcResource.DefaultRouteTableId,
		Routes:              routes,
		Tags:                b.tags(name, spec.Tags),
	}
	if len(spec.PropagatingVgws) > 0 {
		args.PropagatingVgws = pulumi.ToStringArray(spec.PropagatingVgws)
	}

	rt, err := ec2.NewDefaultRouteTable(b.ctx,
		fmt.Sprintf("%s-default-rt", b.name), args, b.parentOpt)
	if err != nil {
		return fmt.Errorf("failed to adopt the default route table in VPC %q: %w", b.args.Name, err)
	}

	b.defaultRouteTable = rt
	return nil
}
