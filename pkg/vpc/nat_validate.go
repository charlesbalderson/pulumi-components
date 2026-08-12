package vpc

import "fmt"

// natValidationInput carries everything validateNatGateway needs beyond the spec itself.
// Every field is an eager value known at construction time.
type natValidationInput struct {
	VpcName           string
	Strategy          string
	AzCount           int
	PublicSubnetCount int
	NatCount          int
	CreateIgw         bool
}

// validateNatGateway rejects illegal strategy and argument combinations at plan time,
// before any resource is created.
//
// Error messages name the equivalent Terraform variable wherever one exists. That is
// deliberate: a user hitting one of these is usually mid-port from the upstream module,
// and the error is where they actually are when they need the mapping.
func validateNatGateway(spec *NatGatewaySpec, in natValidationInput) error {
	if err := validateNat(spec, in); err != nil {
		return fmt.Errorf("vpc %q: invalid natGateway configuration: %w", in.VpcName, err)
	}
	return nil
}

func validateNat(spec *NatGatewaySpec, in natValidationInput) error {
	if in.Strategy == NatGatewayStrategyNone {
		return nil
	}

	if requiresInternetGateway(in.Strategy) && !in.CreateIgw {
		// For Regional this is especially important: the AWS-managed route table
		// default-routes to the internet gateway, so without one everything provisions
		// successfully and nothing reaches the internet. That failure looks like success.
		return fmt.Errorf(
			"strategy %q requires an internet gateway, but internetGateway.create is false; "+
				"NAT gateways have no path to the internet without one",
			in.Strategy)
	}

	if requiresPublicSubnet(in.Strategy) && in.PublicSubnetCount == 0 {
		return fmt.Errorf(
			"strategy %q requires at least one public subnet to place NAT gateways in, but "+
				"public.cidrs is empty; use strategy %q for NAT egress without public subnets",
			in.Strategy, NatGatewayStrategyRegional)
	}

	if in.Strategy == NatGatewayStrategyOnePerAz && in.AzCount == 0 {
		return fmt.Errorf(
			"strategy %q requires at least one availability zone in azs; without one the "+
				"requested per-AZ NAT topology cannot be created",
			NatGatewayStrategyOnePerAz)
	}

	// The upstream module silently creates ZERO public subnets in this case (main.tf:146
	// gates aws_subnet.public on `!one_nat_gateway_per_az || len_public >= length(azs)`).
	// A deliberate divergence: erroring is far better than silently producing a VPC with
	// no public subnets at all.
	if in.Strategy == NatGatewayStrategyOnePerAz && in.PublicSubnetCount < in.AzCount {
		return fmt.Errorf(
			"strategy %q needs at least as many public subnets as availability zones, but got "+
				"%d public subnet(s) for %d AZ(s); the upstream Terraform module silently creates "+
				"no public subnets in this case, this component reports it instead",
			NatGatewayStrategyOnePerAz, in.PublicSubnetCount, in.AzCount)
	}

	if in.Strategy == NatGatewayStrategyRegional {
		return validateNatRegional(spec, in)
	}
	return validateNatZonal(spec, in)
}

func validateNatZonal(spec *NatGatewaySpec, in natValidationInput) error {
	if spec == nil {
		return nil
	}

	if spec.Regional != nil {
		return fmt.Errorf(
			"natGateway.regional is only valid with strategy %q, but strategy is %q",
			NatGatewayStrategyRegional, in.Strategy)
	}

	if spec.ReuseIps {
		if len(spec.ExternalIpIds) == 0 {
			return fmt.Errorf(
				"natGateway.reuseIps is true but externalIpIds is empty; supply one Elastic IP " +
					"allocation ID per NAT gateway (terraform: external_nat_ip_ids)")
		}
		if len(spec.ExternalIpIds) != in.NatCount {
			return fmt.Errorf(
				"natGateway.externalIpIds has %d entries but strategy %q creates %d NAT gateway(s); "+
					"the counts must match",
				len(spec.ExternalIpIds), in.Strategy, in.NatCount)
		}
		if n := len(spec.ExternalIps); n > 0 && n != len(spec.ExternalIpIds) {
			return fmt.Errorf(
				"natGateway.externalIps has %d entries but externalIpIds has %d; they describe the "+
					"same Elastic IPs and must be the same length",
				n, len(spec.ExternalIpIds))
		}
	}
	return nil
}

func validateNatRegional(spec *NatGatewaySpec, _ natValidationInput) error {
	if spec == nil {
		return nil
	}

	// A flat []string carries no zone information, and any mapping this component
	// invented would be a guess that pins Elastic IPs to zones the user did not choose.
	// Explicit zone-to-IP binding is the entire point of manual mode.
	if spec.ReuseIps || len(spec.ExternalIpIds) > 0 {
		return fmt.Errorf(
			"natGateway.reuseIps and externalIpIds are not supported with strategy %q because a "+
				"flat list carries no availability zone information; use "+
				"natGateway.regional.availabilityZoneAddresses instead, e.g. "+
				"[{availabilityZone: \"eu-west-1a\", allocationIds: [\"eipalloc-...\"]}]",
			NatGatewayStrategyRegional)
	}

	r := spec.Regional
	if r == nil {
		return nil
	}

	if r.ConnectivityType != "" && r.ConnectivityType != connectivityTypePublic {
		return fmt.Errorf(
			"natGateway.regional.connectivityType must be %q; AWS regional NAT gateways do not "+
				"support private NAT (got %q). Use a zonal strategy if you need private NAT",
			connectivityTypePublic, r.ConnectivityType)
	}

	if len(r.AvailabilityZoneAddresses) > 0 && len(r.ManagedAvailabilityZones) > 0 {
		return fmt.Errorf(
			"natGateway.regional.availabilityZoneAddresses and managedAvailabilityZones are " +
				"mutually exclusive: the first supplies Elastic IPs you already own, the second " +
				"asks this component to allocate them")
	}

	for i, addr := range r.AvailabilityZoneAddresses {
		hasName := addr.AvailabilityZone != ""
		hasID := addr.AvailabilityZoneId != ""
		if hasName == hasID {
			return fmt.Errorf(
				"natGateway.regional.availabilityZoneAddresses[%d]: exactly one of "+
					"availabilityZone or availabilityZoneId must be set", i)
		}
		if len(addr.AllocationIds) == 0 {
			return fmt.Errorf(
				"natGateway.regional.availabilityZoneAddresses[%d]: allocationIds must not be empty", i)
		}
		if n := len(addr.AllocationIds); n > maxEipsPerAzRegional {
			return fmt.Errorf(
				"natGateway.regional.availabilityZoneAddresses[%d]: %d allocation IDs exceeds the "+
					"AWS limit of %d Elastic IPs per availability zone",
				i, n, maxEipsPerAzRegional)
		}
	}

	if r.EipsPerAvailabilityZone > maxEipsPerAzRegional {
		return fmt.Errorf(
			"natGateway.regional.eipsPerAvailabilityZone is %d, which exceeds the AWS limit of %d",
			r.EipsPerAvailabilityZone, maxEipsPerAzRegional)
	}
	if r.EipsPerAvailabilityZone < 0 {
		return fmt.Errorf(
			"natGateway.regional.eipsPerAvailabilityZone must not be negative (got %d)",
			r.EipsPerAvailabilityZone)
	}
	if r.EipsPerAvailabilityZone > 0 && len(r.ManagedAvailabilityZones) == 0 {
		return fmt.Errorf(
			"natGateway.regional.eipsPerAvailabilityZone is set but managedAvailabilityZones is " +
				"empty; it only has an effect when this component allocates the Elastic IPs")
	}

	return nil
}
