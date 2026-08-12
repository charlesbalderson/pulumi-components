package vpc

import (
	"fmt"

	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/ec2"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

// subnetParams describes one family of subnets. The seven upstream subnet types all
// reduce to this plus a handful of type-specific extras.
type subnetParams struct {
	// kind is the Pulumi logical-name segment, e.g. "public".
	kind string

	cidrs     []string
	names     []string
	suffix    string
	tags      map[string]string
	tagsPerAz map[string]map[string]string

	mapPublicIpOnLaunch bool

	// fixedAz pins every subnet to one availability zone instead of spreading them over
	// the VPC's list. Only outpost subnets use this.
	fixedAz                    string
	outpostArn                 string
	customerOwnedIpv4Pool      string
	mapCustomerOwnedIpOnLaunch bool

	// networkAcl, when set, gives this subnet family a dedicated network ACL.
	networkAcl *NetworkAclSpec

	ipv6Prefixes                []int
	assignIpv6AddressOnCreation bool
	ipv6Native                  bool
	enableDns64                 *bool
}

// createSubnets creates one subnet per CIDR block, spreading them across the configured
// availability zones.
func (b *builder) createSubnets(prm subnetParams) ([]*ec2.Subnet, error) {
	subnets := make([]*ec2.Subnet, 0, len(prm.cidrs))

	for i, cidr := range prm.cidrs {
		az := atIndex(b.azs, i)
		if prm.fixedAz != "" {
			az = prm.fixedAz
		}

		args := &ec2.SubnetArgs{
			VpcId: b.vpcResource.ID(),
			Tags:  b.subnetTags(prm, i, az),
		}

		// An IPv6-only subnet must not carry an IPv4 CIDR.
		if prm.ipv6Native {
			args.Ipv6Native = pulumi.Bool(true)
			args.EnableDns64 = pulumi.Bool(boolOrTrue(prm.enableDns64))
		} else {
			args.CidrBlock = pulumi.String(cidr)
		}

		if b.args.Ipv6.enabled() {
			if i < len(prm.ipv6Prefixes) {
				// Carve a /64 out of the VPC's /56 at the requested index.
				args.Ipv6CidrBlock = ipv6Subnet(b.vpcResource.Ipv6CidrBlock, prm.ipv6Prefixes[i])
			}
			if prm.assignIpv6AddressOnCreation {
				args.AssignIpv6AddressOnCreation = pulumi.Bool(true)
			}
			if prm.enableDns64 != nil && !prm.ipv6Native {
				args.EnableDns64 = pulumi.Bool(*prm.enableDns64)
			}
		}
		if prm.mapPublicIpOnLaunch {
			args.MapPublicIpOnLaunch = pulumi.Bool(true)
		}
		if prm.outpostArn != "" {
			args.OutpostArn = pulumi.String(prm.outpostArn)
		}
		if prm.customerOwnedIpv4Pool != "" {
			args.CustomerOwnedIpv4Pool = pulumi.String(prm.customerOwnedIpv4Pool)
		}
		if prm.mapCustomerOwnedIpOnLaunch {
			args.MapCustomerOwnedIpOnLaunch = pulumi.Bool(true)
		}

		// Upstream distinguishes an availability zone NAME from an availability zone ID
		// with a ^[a-z]{2}- prefix test and sets whichever field matches, leaving the
		// other null. Setting both is an error in the AWS API.
		if az != "" {
			if isAvailabilityZoneName(az) {
				args.AvailabilityZone = pulumi.String(az)
			} else {
				args.AvailabilityZoneId = pulumi.String(az)
			}
		}

		s, err := ec2.NewSubnet(b.ctx, fmt.Sprintf("%s-%s-%d", b.name, prm.kind, i), args,
			b.parentOpt, b.subnetDependsOn())
		if err != nil {
			return nil, fmt.Errorf("failed to create %s subnet %d in VPC %q: %w",
				prm.kind, i, b.args.Name, err)
		}
		subnets = append(subnets, s)
	}

	if err := b.createNetworkAcl(prm, subnets); err != nil {
		return nil, err
	}

	return subnets, nil
}

// subnetTags applies upstream's merge order:
//
//	merge({Name = ...}, var.tags, var.<type>_subnet_tags, var.<type>_subnet_tags_per_az[az])
func (b *builder) subnetTags(prm subnetParams, index int, az string) pulumi.StringMap {
	// Outpost subnets all sit in one zone, so they are named against a single-entry zone
	// list; zoneName's occurrence numbering then keeps them distinct.
	zones := b.azs
	if prm.fixedAz != "" {
		zones = []string{prm.fixedAz}
	}
	name := subnetName(prm.names, b.args.Name, prm.suffix, zones, index)
	return b.tags(name, prm.tags, prm.tagsPerAz[az])
}

func (b *builder) createPublicSubnets() error {
	if b.args.Public == nil || len(b.args.Public.Cidrs) == 0 {
		return nil
	}

	spec := b.args.Public
	subnets, err := b.createSubnets(subnetParams{
		kind:                        "public",
		cidrs:                       spec.Cidrs,
		names:                       spec.Names,
		suffix:                      suffixOr(spec.Suffix, "public"),
		tags:                        spec.Tags,
		tagsPerAz:                   spec.TagsPerAz,
		mapPublicIpOnLaunch:         spec.MapPublicIpOnLaunch,
		networkAcl:                  spec.NetworkAcl,
		ipv6Prefixes:                spec.Ipv6Prefixes,
		assignIpv6AddressOnCreation: spec.AssignIpv6AddressOnCreation,
		ipv6Native:                  spec.Ipv6Native,
		enableDns64:                 spec.EnableDns64,
	})
	if err != nil {
		return err
	}
	b.publicSubnets = subnets

	return b.createPublicRouteTables()
}

func (b *builder) createPrivateSubnets() error {
	if b.args.Private == nil || len(b.args.Private.Cidrs) == 0 {
		// Upstream still creates private route tables when max_subnet_length > 0 even
		// with no private subnets, but they would be unreachable and untestable, so we
		// skip them. NAT routes are created against whatever tables exist.
		return nil
	}

	spec := b.args.Private
	subnets, err := b.createSubnets(subnetParams{
		kind:                        "private",
		cidrs:                       spec.Cidrs,
		names:                       spec.Names,
		suffix:                      suffixOr(spec.Suffix, "private"),
		tags:                        spec.Tags,
		tagsPerAz:                   spec.TagsPerAz,
		networkAcl:                  spec.NetworkAcl,
		ipv6Prefixes:                spec.Ipv6Prefixes,
		assignIpv6AddressOnCreation: spec.AssignIpv6AddressOnCreation,
		ipv6Native:                  spec.Ipv6Native,
		enableDns64:                 spec.EnableDns64,
	})
	if err != nil {
		return err
	}
	b.privateSubnets = subnets

	return b.createPrivateRouteTables()
}

func suffixOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
