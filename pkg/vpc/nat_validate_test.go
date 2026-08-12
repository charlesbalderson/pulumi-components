package vpc

import (
	"strings"
	"testing"
)

// baseInput is a valid three-AZ, three-public-subnet configuration that individual
// tests perturb.
func baseInput(strategy string) natValidationInput {
	return natValidationInput{
		VpcName:           "test",
		Strategy:          strategy,
		AzCount:           3,
		PublicSubnetCount: 3,
		NatCount:          natGatewayCount(strategy, 3, 3),
		CreateIgw:         true,
	}
}

func TestValidateNatGateway_Valid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		spec  *NatGatewaySpec
		input natValidationInput
	}{
		{"nil spec", nil, baseInput(NatGatewayStrategyNone)},
		{"none with no igw", &NatGatewaySpec{}, func() natValidationInput {
			in := baseInput(NatGatewayStrategyNone)
			in.CreateIgw = false
			return in
		}()},
		{"single", &NatGatewaySpec{Strategy: "Single"}, baseInput(NatGatewayStrategySingle)},
		{"one per az with matching subnets", &NatGatewaySpec{Strategy: "OnePerAz"},
			baseInput(NatGatewayStrategyOnePerAz)},
		{"per subnet", &NatGatewaySpec{Strategy: "PerSubnet"}, baseInput(NatGatewayStrategyPerSubnet)},

		{"reuse ips with matching count", &NatGatewaySpec{
			Strategy:      "Single",
			ReuseIps:      true,
			ExternalIpIds: []string{"eipalloc-1"},
		}, baseInput(NatGatewayStrategySingle)},

		// Regional needs no public subnets at all — the headline benefit.
		{"regional with zero public subnets", &NatGatewaySpec{Strategy: "Regional"},
			func() natValidationInput {
				in := baseInput(NatGatewayStrategyRegional)
				in.PublicSubnetCount = 0
				return in
			}()},

		{"regional automatic mode", &NatGatewaySpec{
			Strategy: "Regional",
			Regional: &RegionalNatGatewaySpec{},
		}, baseInput(NatGatewayStrategyRegional)},

		{"regional manual mode with az addresses", &NatGatewaySpec{
			Strategy: "Regional",
			Regional: &RegionalNatGatewaySpec{
				AvailabilityZoneAddresses: []RegionalNatGatewayAzAddress{
					{AvailabilityZone: "eu-west-1a", AllocationIds: []string{"eipalloc-1"}},
				},
			},
		}, baseInput(NatGatewayStrategyRegional)},

		{"regional manual mode by zone id", &NatGatewaySpec{
			Strategy: "Regional",
			Regional: &RegionalNatGatewaySpec{
				AvailabilityZoneAddresses: []RegionalNatGatewayAzAddress{
					{AvailabilityZoneId: "euw1-az1", AllocationIds: []string{"eipalloc-1"}},
				},
			},
		}, baseInput(NatGatewayStrategyRegional)},

		{"regional managed zones", &NatGatewaySpec{
			Strategy: "Regional",
			Regional: &RegionalNatGatewaySpec{
				ManagedAvailabilityZones: []string{"eu-west-1a", "eu-west-1b"},
				EipsPerAvailabilityZone:  2,
			},
		}, baseInput(NatGatewayStrategyRegional)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := validateNatGateway(tc.spec, tc.input); err != nil {
				t.Errorf("expected valid, got error: %v", err)
			}
		})
	}
}

func TestValidateNatGateway_Invalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		spec      *NatGatewaySpec
		input     natValidationInput
		wantParts []string
	}{
		{
			name:  "nat without internet gateway",
			spec:  &NatGatewaySpec{Strategy: "Single"},
			input: func() natValidationInput { in := baseInput(NatGatewayStrategySingle); in.CreateIgw = false; return in }(),
			// Regional's silent-failure mode makes this the most important check here.
			wantParts: []string{"requires an internet gateway", "internetGateway.create"},
		},
		{
			name: "regional without internet gateway",
			spec: &NatGatewaySpec{Strategy: "Regional"},
			input: func() natValidationInput {
				in := baseInput(NatGatewayStrategyRegional)
				in.CreateIgw = false
				return in
			}(),
			wantParts: []string{"requires an internet gateway"},
		},
		{
			name: "zonal strategy with no public subnets",
			spec: &NatGatewaySpec{Strategy: "Single"},
			input: func() natValidationInput {
				in := baseInput(NatGatewayStrategySingle)
				in.PublicSubnetCount = 0
				return in
			}(),
			wantParts: []string{"requires at least one public subnet", "Regional"},
		},
		{
			// Upstream silently creates zero public subnets here. We error instead.
			name: "one per az with too few public subnets",
			spec: &NatGatewaySpec{Strategy: "OnePerAz"},
			input: func() natValidationInput {
				in := baseInput(NatGatewayStrategyOnePerAz)
				in.PublicSubnetCount = 2
				return in
			}(),
			wantParts: []string{
				"at least as many public subnets as availability zones",
				"2 public subnet(s) for 3 AZ(s)",
				"silently creates no public subnets",
			},
		},
		{
			name: "one per az with no availability zones",
			spec: &NatGatewaySpec{Strategy: "OnePerAz"},
			input: func() natValidationInput {
				in := baseInput(NatGatewayStrategyOnePerAz)
				in.AzCount = 0
				in.NatCount = 0
				return in
			}(),
			wantParts: []string{"requires at least one availability zone", "azs"},
		},
		{
			name:      "regional block on a zonal strategy",
			spec:      &NatGatewaySpec{Strategy: "Single", Regional: &RegionalNatGatewaySpec{}},
			input:     baseInput(NatGatewayStrategySingle),
			wantParts: []string{"natGateway.regional is only valid with strategy"},
		},
		{
			name:      "reuse ips without ids",
			spec:      &NatGatewaySpec{Strategy: "Single", ReuseIps: true},
			input:     baseInput(NatGatewayStrategySingle),
			wantParts: []string{"externalIpIds is empty", "external_nat_ip_ids"},
		},
		{
			name: "reuse ips with wrong count",
			spec: &NatGatewaySpec{
				Strategy: "OnePerAz", ReuseIps: true,
				ExternalIpIds: []string{"eipalloc-1", "eipalloc-2"},
			},
			input:     baseInput(NatGatewayStrategyOnePerAz),
			wantParts: []string{"has 2 entries", "creates 3 NAT gateway(s)"},
		},
		{
			name: "external ips length mismatch",
			spec: &NatGatewaySpec{
				Strategy: "Single", ReuseIps: true,
				ExternalIpIds: []string{"eipalloc-1"},
				ExternalIps:   []string{"1.2.3.4", "5.6.7.8"},
			},
			input:     baseInput(NatGatewayStrategySingle),
			wantParts: []string{"must be the same length"},
		},
		{
			// The flat list carries no zone information, so we refuse to guess.
			name:      "regional with flat external ip ids",
			spec:      &NatGatewaySpec{Strategy: "Regional", ReuseIps: true, ExternalIpIds: []string{"eipalloc-1"}},
			input:     baseInput(NatGatewayStrategyRegional),
			wantParts: []string{"not supported with strategy", "availabilityZoneAddresses"},
		},
		{
			name: "regional with private connectivity",
			spec: &NatGatewaySpec{Strategy: "Regional", Regional: &RegionalNatGatewaySpec{
				ConnectivityType: "private",
			}},
			input:     baseInput(NatGatewayStrategyRegional),
			wantParts: []string{"do not support private NAT"},
		},
		{
			name: "regional with both manual modes",
			spec: &NatGatewaySpec{Strategy: "Regional", Regional: &RegionalNatGatewaySpec{
				AvailabilityZoneAddresses: []RegionalNatGatewayAzAddress{
					{AvailabilityZone: "eu-west-1a", AllocationIds: []string{"eipalloc-1"}},
				},
				ManagedAvailabilityZones: []string{"eu-west-1b"},
			}},
			input:     baseInput(NatGatewayStrategyRegional),
			wantParts: []string{"mutually exclusive"},
		},
		{
			name: "regional az address with neither zone nor zone id",
			spec: &NatGatewaySpec{Strategy: "Regional", Regional: &RegionalNatGatewaySpec{
				AvailabilityZoneAddresses: []RegionalNatGatewayAzAddress{
					{AllocationIds: []string{"eipalloc-1"}},
				},
			}},
			input:     baseInput(NatGatewayStrategyRegional),
			wantParts: []string{"exactly one of"},
		},
		{
			name: "regional az address with both zone and zone id",
			spec: &NatGatewaySpec{Strategy: "Regional", Regional: &RegionalNatGatewaySpec{
				AvailabilityZoneAddresses: []RegionalNatGatewayAzAddress{
					{AvailabilityZone: "eu-west-1a", AvailabilityZoneId: "euw1-az1",
						AllocationIds: []string{"eipalloc-1"}},
				},
			}},
			input:     baseInput(NatGatewayStrategyRegional),
			wantParts: []string{"exactly one of"},
		},
		{
			name: "regional az address with no allocation ids",
			spec: &NatGatewaySpec{Strategy: "Regional", Regional: &RegionalNatGatewaySpec{
				AvailabilityZoneAddresses: []RegionalNatGatewayAzAddress{
					{AvailabilityZone: "eu-west-1a"},
				},
			}},
			input:     baseInput(NatGatewayStrategyRegional),
			wantParts: []string{"allocationIds must not be empty"},
		},
		{
			name: "regional eips per az over the aws limit",
			spec: &NatGatewaySpec{Strategy: "Regional", Regional: &RegionalNatGatewaySpec{
				ManagedAvailabilityZones: []string{"eu-west-1a"},
				EipsPerAvailabilityZone:  33,
			}},
			input:     baseInput(NatGatewayStrategyRegional),
			wantParts: []string{"exceeds the AWS limit of 32"},
		},
		{
			name: "regional eips per az without managed zones",
			spec: &NatGatewaySpec{Strategy: "Regional", Regional: &RegionalNatGatewaySpec{
				EipsPerAvailabilityZone: 4,
			}},
			input:     baseInput(NatGatewayStrategyRegional),
			wantParts: []string{"only has an effect when this component allocates"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := validateNatGateway(tc.spec, tc.input)
			if err == nil {
				t.Fatal("expected a validation error, got nil")
			}
			for _, part := range tc.wantParts {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error message missing %q\ngot: %s", part, err)
				}
			}
			// Every error should name the VPC so it is findable in a large program.
			if !strings.Contains(err.Error(), `vpc "test"`) {
				t.Errorf("error message should identify the VPC\ngot: %s", err)
			}
		})
	}
}
