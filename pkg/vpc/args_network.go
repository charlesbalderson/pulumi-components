package vpc

import "github.com/pulumi/pulumi-go-provider/infer"

// NetworkAclSpec configures a dedicated network ACL for one subnet type.
//
// Without this, the subnets use the VPC's default network ACL. A dedicated ACL starts by
// DENYING everything, so InboundRules and OutboundRules must between them describe all
// the traffic the subnets need; leaving both empty makes the subnets unreachable.
type NetworkAclSpec struct {
	// InboundRules are evaluated in ascending RuleNumber order.
	InboundRules []NetworkAclRule `pulumi:"inboundRules,optional"`

	// OutboundRules are evaluated in ascending RuleNumber order.
	OutboundRules []NetworkAclRule `pulumi:"outboundRules,optional"`

	Tags map[string]string `pulumi:"tags,optional"`
}

// Annotate describes the network ACL inputs and their defaults.
func (s *NetworkAclSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.InboundRules, "Inbound rules, evaluated in ascending ruleNumber order. A "+
		"dedicated network ACL denies everything by default, so these rules must describe all "+
		"inbound traffic the subnets need.")
	a.Describe(&s.OutboundRules, "Outbound rules, evaluated in ascending ruleNumber order.")
	a.Describe(&s.Tags, "Additional tags for the network ACL.")
}

// NetworkAclRule is a single network ACL entry.
type NetworkAclRule struct {
	// RuleNumber orders evaluation. Lower numbers are evaluated first.
	RuleNumber int `pulumi:"ruleNumber"`

	// Action is "allow" or "deny".
	Action string `pulumi:"action"`

	// Protocol is an IANA protocol number, or "-1" for all protocols.
	Protocol string `pulumi:"protocol,optional"`

	FromPort int `pulumi:"fromPort,optional"`
	ToPort   int `pulumi:"toPort,optional"`

	// CidrBlock is the IPv4 range the rule matches. Set this or Ipv6CidrBlock.
	CidrBlock string `pulumi:"cidrBlock,optional"`

	// Ipv6CidrBlock is the IPv6 range the rule matches.
	Ipv6CidrBlock string `pulumi:"ipv6CidrBlock,optional"`

	IcmpCode int `pulumi:"icmpCode,optional"`
	IcmpType int `pulumi:"icmpType,optional"`
}

// Annotate describes the network ACL rule inputs and their defaults.
func (r *NetworkAclRule) Annotate(a infer.Annotator) {
	a.Describe(&r.RuleNumber, "Orders evaluation; lower numbers are evaluated first.")
	a.Describe(&r.Action, `Either "allow" or "deny".`)
	a.Describe(&r.Protocol, `IANA protocol number, or "-1" for all protocols.`)
	a.SetDefault(&r.Protocol, "-1")
	a.Describe(&r.FromPort, "Start of the port range. Ignored when protocol is -1.")
	a.Describe(&r.ToPort, "End of the port range. Ignored when protocol is -1.")
	a.Describe(&r.CidrBlock, "IPv4 range the rule matches. Set this or ipv6CidrBlock.")
	a.Describe(&r.Ipv6CidrBlock, "IPv6 range the rule matches.")
}

// IpamSpec derives the VPC's CIDR from an IPAM pool rather than stating it directly.
type IpamSpec struct {
	// Ipv4PoolId is the IPAM pool to allocate the VPC's IPv4 CIDR from.
	Ipv4PoolId string `pulumi:"ipv4PoolId,optional"`

	// Ipv4NetmaskLength is the size of the allocation to request.
	Ipv4NetmaskLength int `pulumi:"ipv4NetmaskLength,optional"`
}

// Annotate describes the IPAM inputs and their defaults.
func (s *IpamSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Ipv4PoolId, "IPAM pool to allocate the VPC's IPv4 CIDR from. When set, the "+
		"top-level cidr is ignored.")
	a.Describe(&s.Ipv4NetmaskLength, "Size of the IPv4 allocation to request from the pool.")
}

// Ipv6Spec configures IPv6 for the VPC.
type Ipv6Spec struct {
	// Enabled requests an Amazon-provided /56 IPv6 CIDR block for the VPC.
	Enabled bool `pulumi:"enabled,optional"`

	// CidrBlock is an explicit IPv6 CIDR, which requires IpamPoolId.
	CidrBlock string `pulumi:"cidrBlock,optional"`

	IpamPoolId    string `pulumi:"ipamPoolId,optional"`
	NetmaskLength int    `pulumi:"netmaskLength,optional"`

	// NetworkBorderGroup restricts which network border group advertises the addresses,
	// used with Local Zones.
	NetworkBorderGroup string `pulumi:"networkBorderGroup,optional"`
}

// Annotate describes the IPv6 inputs and their defaults.
func (s *Ipv6Spec) Annotate(a infer.Annotator) {
	a.Describe(&s.Enabled, "Request an Amazon-provided /56 IPv6 CIDR block for the VPC.")
	a.Describe(&s.CidrBlock, "Explicit IPv6 CIDR block. Requires ipamPoolId.")
	a.Describe(&s.IpamPoolId, "IPAM pool to allocate the IPv6 CIDR from.")
	a.Describe(&s.NetmaskLength, "Size of the IPv6 allocation to request. Valid value: 56.")
	a.Describe(&s.NetworkBorderGroup, "Restricts which network border group advertises the "+
		"addresses. Used with Local Zones.")
}

func (s *Ipv6Spec) enabled() bool {
	return s != nil && (s.Enabled || s.CidrBlock != "" || s.IpamPoolId != "")
}

// DhcpOptionsSpec configures a DHCP option set for the VPC.
type DhcpOptionsSpec struct {
	DomainName         string            `pulumi:"domainName,optional"`
	DomainNameServers  []string          `pulumi:"domainNameServers,optional"`
	NtpServers         []string          `pulumi:"ntpServers,optional"`
	NetbiosNameServers []string          `pulumi:"netbiosNameServers,optional"`
	NetbiosNodeType    string            `pulumi:"netbiosNodeType,optional"`
	Tags               map[string]string `pulumi:"tags,optional"`

	// Ipv6AddressPreferredLeaseTime is the DHCPv6 lease renewal time in seconds.
	Ipv6AddressPreferredLeaseTime int `pulumi:"ipv6AddressPreferredLeaseTime,optional"`
}

// Annotate describes the DHCP options inputs and their defaults.
func (s *DhcpOptionsSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.DomainName, "Suffix domain name to use by default when resolving non-FQDNs.")
	a.Describe(&s.DomainNameServers, "DNS servers. Defaults to AmazonProvidedDNS.")
	a.Describe(&s.NtpServers, "NTP servers.")
	a.Describe(&s.NetbiosNameServers, "NetBIOS name servers.")
	a.Describe(&s.NetbiosNodeType, "NetBIOS node type. AWS recommends 2.")
	a.Describe(&s.Ipv6AddressPreferredLeaseTime, "DHCPv6 lease renewal time in seconds.")
	a.Describe(&s.Tags, "Additional tags for the DHCP option set.")
}

// VpnGatewaySpec configures a virtual private gateway.
type VpnGatewaySpec struct {
	// Create requests a new virtual private gateway.
	Create bool `pulumi:"create,optional"`

	// ExistingId attaches an existing virtual private gateway instead of creating one.
	ExistingId string `pulumi:"existingId,optional"`

	// AmazonSideAsn is the ASN for the Amazon side of the BGP session.
	AmazonSideAsn string `pulumi:"amazonSideAsn,optional"`

	// AvailabilityZone pins the gateway to a zone.
	AvailabilityZone string `pulumi:"availabilityZone,optional"`

	// PropagateToPublicRouteTables and friends enable route propagation from the gateway
	// into the corresponding route tables.
	PropagateToPublicRouteTables  bool `pulumi:"propagateToPublicRouteTables,optional"`
	PropagateToPrivateRouteTables bool `pulumi:"propagateToPrivateRouteTables,optional"`
	PropagateToIntraRouteTables   bool `pulumi:"propagateToIntraRouteTables,optional"`

	Tags map[string]string `pulumi:"tags,optional"`
}

// Annotate describes the VPN gateway inputs and their defaults.
func (s *VpnGatewaySpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Create, "Create a new virtual private gateway.")
	a.Describe(&s.ExistingId, "Attach an existing virtual private gateway instead of creating one.")
	a.Describe(&s.AmazonSideAsn, "ASN for the Amazon side of the BGP session.")
	a.SetDefault(&s.AmazonSideAsn, "64512")
	a.Describe(&s.AvailabilityZone, "Availability zone to pin the gateway to.")
	a.Describe(&s.PropagateToPublicRouteTables, "Propagate routes into the public route tables.")
	a.Describe(&s.PropagateToPrivateRouteTables, "Propagate routes into the private route tables.")
	a.Describe(&s.PropagateToIntraRouteTables, "Propagate routes into the intra route tables.")
	a.Describe(&s.Tags, "Additional tags for the virtual private gateway.")
}

// CustomerGatewaySpec describes the on-premises end of a VPN connection.
type CustomerGatewaySpec struct {
	// IpAddress is the internet-routable address of the customer gateway's outside
	// interface.
	IpAddress string `pulumi:"ipAddress"`

	// BgpAsn is the gateway's ASN.
	BgpAsn int `pulumi:"bgpAsn,optional"`

	// BgpAsnExtended is the 32-bit ASN, for values above the 16-bit range.
	BgpAsnExtended int `pulumi:"bgpAsnExtended,optional"`

	DeviceName string            `pulumi:"deviceName,optional"`
	Tags       map[string]string `pulumi:"tags,optional"`
}

// Annotate describes the customer gateway inputs and their defaults.
func (s *CustomerGatewaySpec) Annotate(a infer.Annotator) {
	a.Describe(&s.IpAddress, "Internet-routable address of the customer gateway's outside interface.")
	a.Describe(&s.BgpAsn, "The gateway's ASN.")
	a.SetDefault(&s.BgpAsn, 65000)
	a.Describe(&s.BgpAsnExtended, "32-bit ASN, for values above the 16-bit range.")
	a.Describe(&s.DeviceName, "Name for the customer gateway device.")
	a.Describe(&s.Tags, "Additional tags for the customer gateway.")
}

// DefaultResourcesSpec adopts the security group, network ACL and route table that AWS
// creates with every VPC.
//
// AWS creates these whether you want them or not, and they are permissive by default.
// Adopting them brings them under Pulumi's management so they can be locked down; the
// resources are not created or destroyed, only reconfigured.
type DefaultResourcesSpec struct {
	SecurityGroup *DefaultSecurityGroupSpec `pulumi:"securityGroup,optional"`
	NetworkAcl    *DefaultNetworkAclSpec    `pulumi:"networkAcl,optional"`
	RouteTable    *DefaultRouteTableSpec    `pulumi:"routeTable,optional"`
}

// Annotate describes the default VPC resource inputs and their defaults.
func (s *DefaultResourcesSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.SecurityGroup, "Adopt the VPC's default security group. Adopting it with no "+
		"rules revokes its permissive defaults, which is usually what you want.")
	a.Describe(&s.NetworkAcl, "Adopt the VPC's default network ACL.")
	a.Describe(&s.RouteTable, "Adopt the VPC's default (main) route table.")
}

// DefaultSecurityGroupSpec adopts the VPC's default security group.
//
// Leaving both rule lists empty revokes every rule, which is the recommended posture: the
// default security group otherwise allows unrestricted traffic between anything assigned
// to it.
type DefaultSecurityGroupSpec struct {
	// Manage adopts the default security group.
	Manage bool `pulumi:"manage,optional"`

	Name    string                     `pulumi:"name,optional"`
	Ingress []DefaultSecurityGroupRule `pulumi:"ingress,optional"`
	Egress  []DefaultSecurityGroupRule `pulumi:"egress,optional"`
	Tags    map[string]string          `pulumi:"tags,optional"`
}

// Annotate describes the default security group inputs and their defaults.
func (s *DefaultSecurityGroupSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Manage, "Adopt the VPC's default security group so it can be reconfigured.")
	a.Describe(&s.Name, "Name tag for the default security group.")
	a.Describe(&s.Ingress, "Ingress rules. Leaving this empty revokes all ingress, which is "+
		"the recommended posture.")
	a.Describe(&s.Egress, "Egress rules. Leaving this empty revokes all egress.")
	a.Describe(&s.Tags, "Additional tags for the default security group.")
}

// DefaultSecurityGroupRule is a single rule on the adopted default security group.
type DefaultSecurityGroupRule struct {
	Protocol    string   `pulumi:"protocol"`
	FromPort    int      `pulumi:"fromPort"`
	ToPort      int      `pulumi:"toPort"`
	CidrBlocks  []string `pulumi:"cidrBlocks,optional"`
	Ipv6Blocks  []string `pulumi:"ipv6CidrBlocks,optional"`
	Description string   `pulumi:"description,optional"`
	Self        bool     `pulumi:"self,optional"`
}

// DefaultNetworkAclSpec adopts the VPC's default network ACL.
type DefaultNetworkAclSpec struct {
	Manage        bool              `pulumi:"manage,optional"`
	Name          string            `pulumi:"name,optional"`
	InboundRules  []NetworkAclRule  `pulumi:"inboundRules,optional"`
	OutboundRules []NetworkAclRule  `pulumi:"outboundRules,optional"`
	Tags          map[string]string `pulumi:"tags,optional"`
}

// Annotate describes the default network ACL inputs and their defaults.
func (s *DefaultNetworkAclSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Manage, "Adopt the VPC's default network ACL so it can be reconfigured.")
	a.Describe(&s.Name, "Name tag for the default network ACL.")
	a.Describe(&s.InboundRules, "Inbound rules for the default network ACL.")
	a.Describe(&s.OutboundRules, "Outbound rules for the default network ACL.")
	a.Describe(&s.Tags, "Additional tags for the default network ACL.")
}

// DefaultRouteTableSpec adopts the VPC's default (main) route table.
type DefaultRouteTableSpec struct {
	Manage          bool               `pulumi:"manage,optional"`
	Name            string             `pulumi:"name,optional"`
	PropagatingVgws []string           `pulumi:"propagatingVgws,optional"`
	Routes          []DefaultRouteSpec `pulumi:"routes,optional"`
	Tags            map[string]string  `pulumi:"tags,optional"`
}

// Annotate describes the default route table inputs and their defaults.
func (s *DefaultRouteTableSpec) Annotate(a infer.Annotator) {
	a.Describe(&s.Manage, "Adopt the VPC's default (main) route table so it can be reconfigured.")
	a.Describe(&s.Name, "Name tag for the default route table.")
	a.Describe(&s.PropagatingVgws, "Virtual private gateways to propagate routes from.")
	a.Describe(&s.Routes, "Routes for the default route table.")
	a.Describe(&s.Tags, "Additional tags for the default route table.")
}

// DefaultRouteSpec is a single route on the adopted default route table.
type DefaultRouteSpec struct {
	CidrBlock              string `pulumi:"cidrBlock,optional"`
	Ipv6CidrBlock          string `pulumi:"ipv6CidrBlock,optional"`
	EgressOnlyGatewayId    string `pulumi:"egressOnlyGatewayId,optional"`
	GatewayId              string `pulumi:"gatewayId,optional"`
	NatGatewayId           string `pulumi:"natGatewayId,optional"`
	NetworkInterfaceId     string `pulumi:"networkInterfaceId,optional"`
	TransitGatewayId       string `pulumi:"transitGatewayId,optional"`
	VpcEndpointId          string `pulumi:"vpcEndpointId,optional"`
	VpcPeeringConnectionId string `pulumi:"vpcPeeringConnectionId,optional"`
}
