package vpc

import "testing"

func TestParseNatGatewayStrategy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		// The empty string must be None, not PerSubnet. See parseNatGatewayStrategy.
		{"", NatGatewayStrategyNone, false},
		{"None", NatGatewayStrategyNone, false},
		{"Single", NatGatewayStrategySingle, false},
		{"OnePerAz", NatGatewayStrategyOnePerAz, false},
		{"PerSubnet", NatGatewayStrategyPerSubnet, false},
		{"Regional", NatGatewayStrategyRegional, false},

		// Case-insensitive, whitespace-tolerant.
		{"regional", NatGatewayStrategyRegional, false},
		{"REGIONAL", NatGatewayStrategyRegional, false},
		{"oneperaz", NatGatewayStrategyOnePerAz, false},
		{"  Single  ", NatGatewayStrategySingle, false},

		{"one-per-az", "", true},
		{"per_subnet", "", true},
		{"nonsense", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			t.Parallel()
			got, err := parseNatGatewayStrategy(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseNatGatewayStrategy(%q) = %q, want error", tc.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseNatGatewayStrategy(%q) returned unexpected error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("parseNatGatewayStrategy(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestParseNatGatewayStrategy_ErrorNamesTerraformEquivalents pins the error text. It is
// the primary migration aid for users porting from the Terraform module, so it is part
// of the contract rather than an incidental string.
func TestParseNatGatewayStrategy_ErrorNamesTerraformEquivalents(t *testing.T) {
	t.Parallel()

	_, err := parseNatGatewayStrategy("bogus")
	if err == nil {
		t.Fatal("expected an error")
	}

	for _, want := range []string{
		"enable_nat_gateway", "single_nat_gateway", "one_nat_gateway_per_az",
		NatGatewayStrategyRegional,
	} {
		if !contains(err.Error(), want) {
			t.Errorf("error message missing %q\ngot: %s", want, err)
		}
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && func() bool {
		for i := 0; i+len(needle) <= len(haystack); i++ {
			if haystack[i:i+len(needle)] == needle {
				return true
			}
		}
		return false
	}()
}

// TestNatCounts is the specification table from the design, executed. azCount and
// maxSubnetLength are varied independently because upstream's max_subnet_length is NOT
// len(azs) — it is max over five of the seven subnet types, excluding intra and outpost.
func TestNatCounts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		strategy        string
		azCount         int
		maxSubnetLength int
		wantNat         int
		wantRouteTables int
	}{
		{"none creates no gateways", NatGatewayStrategyNone, 3, 3, 0, 3},
		{"none still creates private route tables", NatGatewayStrategyNone, 3, 5, 0, 5},

		{"single", NatGatewayStrategySingle, 3, 3, 1, 1},
		{"single ignores subnet count", NatGatewayStrategySingle, 3, 9, 1, 1},

		{"one per az", NatGatewayStrategyOnePerAz, 3, 3, 3, 3},
		{"one per az with more subnets than azs", NatGatewayStrategyOnePerAz, 3, 5, 3, 3},

		{"per subnet", NatGatewayStrategyPerSubnet, 3, 3, 3, 3},
		{"per subnet follows max subnet length not azs", NatGatewayStrategyPerSubnet, 3, 5, 5, 5},

		// Regional is the case where NAT count and route table count diverge.
		{"regional is one gateway", NatGatewayStrategyRegional, 3, 3, 1, 3},
		{"regional keeps per-subnet route tables", NatGatewayStrategyRegional, 3, 5, 1, 5},
		{"regional with many azs is still one gateway", NatGatewayStrategyRegional, 6, 6, 1, 6},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := natGatewayCount(tc.strategy, tc.azCount, tc.maxSubnetLength); got != tc.wantNat {
				t.Errorf("natGatewayCount(%s, azs=%d, max=%d) = %d, want %d",
					tc.strategy, tc.azCount, tc.maxSubnetLength, got, tc.wantNat)
			}
			if got := privateRouteTableCount(tc.strategy, tc.azCount, tc.maxSubnetLength); got != tc.wantRouteTables {
				t.Errorf("privateRouteTableCount(%s, azs=%d, max=%d) = %d, want %d",
					tc.strategy, tc.azCount, tc.maxSubnetLength, got, tc.wantRouteTables)
			}
		})
	}
}

// TestNatCounts_OnlyRegionalDecouplesGatewaysFromRouteTables asserts the invariant that
// justifies keeping the two counts as separate functions: for every zonal strategy they
// must agree, so Regional is the only place the topologies diverge.
func TestNatCounts_OnlyRegionalDecouplesGatewaysFromRouteTables(t *testing.T) {
	t.Parallel()

	zonal := []string{
		NatGatewayStrategySingle,
		NatGatewayStrategyOnePerAz,
		NatGatewayStrategyPerSubnet,
	}

	for _, strategy := range zonal {
		for azCount := 1; azCount <= 4; azCount++ {
			for maxLen := 1; maxLen <= 6; maxLen++ {
				nat := natGatewayCount(strategy, azCount, maxLen)
				rts := privateRouteTableCount(strategy, azCount, maxLen)
				if nat != rts {
					t.Errorf("%s azs=%d max=%d: natGatewayCount=%d but privateRouteTableCount=%d;"+
						" only Regional may decouple them",
						strategy, azCount, maxLen, nat, rts)
				}
			}
		}
	}
}

func TestNatResourceName(t *testing.T) {
	t.Parallel()

	azs := []string{"eu-west-1a", "eu-west-1b", "eu-west-1c"}

	tests := []struct {
		name     string
		strategy string
		index    int
		want     string
	}{
		{"single always uses the first az", NatGatewayStrategySingle, 0, "vpc-eu-west-1a"},
		{"one per az", NatGatewayStrategyOnePerAz, 1, "vpc-eu-west-1b"},
		{"per subnet", NatGatewayStrategyPerSubnet, 2, "vpc-eu-west-1c"},

		// With more gateways than zones the zone repeats, so an occurrence number keeps
		// the Name tags unique. The upstream Terraform module lets these collide.
		{"per subnet wraps past the az list", NatGatewayStrategyPerSubnet, 3, "vpc-eu-west-1a-2"},
		{"per subnet second wrap", NatGatewayStrategyPerSubnet, 4, "vpc-eu-west-1b-2"},
		{"per subnet third lap", NatGatewayStrategyPerSubnet, 6, "vpc-eu-west-1a-3"},

		// A regional gateway spans zones, so no AZ suffix.
		{"regional has no az suffix", NatGatewayStrategyRegional, 0, "vpc"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := natResourceName("vpc", tc.strategy, azs, tc.index); got != tc.want {
				t.Errorf("natResourceName(%s, %d) = %q, want %q", tc.strategy, tc.index, got, tc.want)
			}
		})
	}
}

// TestNatResourceName_AreUnique pins the property that matters: however many gateways
// there are relative to zones, no two share a Name tag.
func TestNatResourceName_AreUnique(t *testing.T) {
	t.Parallel()

	azs := []string{"eu-west-1a", "eu-west-1b", "eu-west-1c"}

	seen := map[string]int{}
	for i := 0; i < 10; i++ {
		name := natResourceName("vpc", NatGatewayStrategyPerSubnet, azs, i)
		if prev, dup := seen[name]; dup {
			t.Errorf("gateways %d and %d share the Name tag %q", prev, i, name)
		}
		seen[name] = i
	}
}

func TestStrategyRequirements(t *testing.T) {
	t.Parallel()

	tests := []struct {
		strategy      string
		wantPublic    bool
		wantInternetG bool
	}{
		{NatGatewayStrategyNone, false, false},
		{NatGatewayStrategySingle, true, true},
		{NatGatewayStrategyOnePerAz, true, true},
		{NatGatewayStrategyPerSubnet, true, true},

		// The headline benefit of regional NAT: egress with no public subnet. But it
		// still needs an internet gateway for its AWS-managed route table.
		{NatGatewayStrategyRegional, false, true},
	}

	for _, tc := range tests {
		t.Run(tc.strategy, func(t *testing.T) {
			t.Parallel()
			if got := requiresPublicSubnet(tc.strategy); got != tc.wantPublic {
				t.Errorf("requiresPublicSubnet(%s) = %v, want %v", tc.strategy, got, tc.wantPublic)
			}
			if got := requiresInternetGateway(tc.strategy); got != tc.wantInternetG {
				t.Errorf("requiresInternetGateway(%s) = %v, want %v", tc.strategy, got, tc.wantInternetG)
			}
		})
	}
}
