package vpc

import (
	"strings"
	"sync"
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

// recorder captures every resource registration so tests can assert on the shape of the
// graph the component produces.
type recorder struct {
	mu        sync.Mutex
	resources []pulumi.MockResourceArgs
}

func (r *recorder) NewResource(args pulumi.MockResourceArgs) (string, resource.PropertyMap, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.resources = append(r.resources, args)
	return args.Name + "-id", args.Inputs, nil
}

func (r *recorder) Call(args pulumi.MockCallArgs) (resource.PropertyMap, error) {
	return args.Args, nil
}

func (r *recorder) countOf(typeToken string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, res := range r.resources {
		if res.TypeToken == typeToken {
			n++
		}
	}
	return n
}

const (
	typeSubnet     = "aws:ec2/subnet:Subnet"
	typeRouteTable = "aws:ec2/routeTable:RouteTable"
	typeRoute      = "aws:ec2/route:Route"
	typeNatGateway = "aws:ec2/natGateway:NatGateway"
	typeEip        = "aws:ec2/eip:Eip"
	typeRtAssoc    = "aws:ec2/routeTableAssociation:RouteTableAssociation"
)

// buildGraph runs the component under mocks and returns the recorded resources.
func buildGraph(t *testing.T, args *VpcArgs) *recorder {
	t.Helper()

	rec := &recorder{}
	err := pulumi.RunErr(func(ctx *pulumi.Context) error {
		_, err := NewVpc(ctx, "test", args)
		return err
	}, pulumi.WithMocks("project", "stack", rec))
	if err != nil {
		t.Fatalf("component construction failed: %v", err)
	}
	return rec
}

// buildGraphErr runs the component expecting a validation failure.
func buildGraphErr(t *testing.T, args *VpcArgs) error {
	t.Helper()

	err := pulumi.RunErr(func(ctx *pulumi.Context) error {
		_, err := NewVpc(ctx, "test", args)
		return err
	}, pulumi.WithMocks("project", "stack", &recorder{}))
	if err == nil {
		t.Fatal("expected construction to fail, but it succeeded")
	}
	return err
}

func threeAzArgs(strategy string) *VpcArgs {
	return &VpcArgs{
		Name: "test",
		Cidr: "10.0.0.0/16",
		Azs:  []string{"eu-west-1a", "eu-west-1b", "eu-west-1c"},
		Public: &PublicSubnetSpec{
			Cidrs: []string{"10.0.101.0/24", "10.0.102.0/24", "10.0.103.0/24"},
		},
		Private: &PrivateSubnetSpec{
			Cidrs: []string{"10.0.1.0/24", "10.0.2.0/24", "10.0.3.0/24"},
		},
		NatGateway: &NatGatewaySpec{Strategy: strategy},
	}
}

// TestGraphShape_NatStrategies is the specification table executed against the real
// resource graph, not just the pure count helpers.
func TestGraphShape_NatStrategies(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		strategy        string
		wantNatGateways int
		wantEips        int
		wantPrivateRts  int
		wantNatRoutes   int
	}{
		{"none", NatGatewayStrategyNone, 0, 0, 3, 0},
		{"single", NatGatewayStrategySingle, 1, 1, 1, 1},
		{"one per az", NatGatewayStrategyOnePerAz, 3, 3, 3, 3},
		{"per subnet", NatGatewayStrategyPerSubnet, 3, 3, 3, 3},

		// One gateway, but per-AZ route tables are retained and every route targets the
		// single gateway.
		{"regional", NatGatewayStrategyRegional, 1, 0, 3, 3},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rec := buildGraph(t, threeAzArgs(tc.strategy))

			if got := rec.countOf(typeNatGateway); got != tc.wantNatGateways {
				t.Errorf("NAT gateways = %d, want %d", got, tc.wantNatGateways)
			}
			if got := rec.countOf(typeEip); got != tc.wantEips {
				t.Errorf("Elastic IPs = %d, want %d", got, tc.wantEips)
			}

			// 3 public + 3 private subnets in every case.
			if got := rec.countOf(typeSubnet); got != 6 {
				t.Errorf("subnets = %d, want 6", got)
			}

			// One public route table (shared) plus the private ones.
			wantRts := 1 + tc.wantPrivateRts
			if got := rec.countOf(typeRouteTable); got != wantRts {
				t.Errorf("route tables = %d, want %d", got, wantRts)
			}

			// One public internet route plus the private NAT routes.
			wantRoutes := 1 + tc.wantNatRoutes
			if got := rec.countOf(typeRoute); got != wantRoutes {
				t.Errorf("routes = %d, want %d", got, wantRoutes)
			}

			// Every subnet is associated with exactly one route table.
			if got := rec.countOf(typeRtAssoc); got != 6 {
				t.Errorf("route table associations = %d, want 6", got)
			}
		})
	}
}

// TestGraphShape_RegionalNeedsNoPublicSubnet exercises the headline benefit of regional
// NAT: private egress from a VPC with no public subnets at all.
func TestGraphShape_RegionalNeedsNoPublicSubnet(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name: "test",
		Azs:  []string{"eu-west-1a", "eu-west-1b"},
		Private: &PrivateSubnetSpec{
			Cidrs: []string{"10.0.1.0/24", "10.0.2.0/24"},
		},
		NatGateway: &NatGatewaySpec{Strategy: NatGatewayStrategyRegional},
	})

	if got := rec.countOf(typeSubnet); got != 2 {
		t.Errorf("subnets = %d, want 2 (private only)", got)
	}
	if got := rec.countOf(typeNatGateway); got != 1 {
		t.Errorf("NAT gateways = %d, want 1", got)
	}
	if got := rec.countOf(typeEip); got != 0 {
		t.Errorf("Elastic IPs = %d, want 0 (AWS allocates them in automatic mode)", got)
	}
	// Two private route tables, each with a route to the single regional gateway.
	if got := rec.countOf(typeRoute); got != 2 {
		t.Errorf("routes = %d, want 2", got)
	}
}

// TestGraphShape_RegionalNatGatewayArgs asserts the regional gateway is attached to the
// VPC rather than a subnet. Setting SubnetId alongside availabilityMode=regional is
// rejected by the AWS API.
func TestGraphShape_RegionalNatGatewayArgs(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, threeAzArgs(NatGatewayStrategyRegional))

	var nat *pulumi.MockResourceArgs
	for i := range rec.resources {
		if rec.resources[i].TypeToken == typeNatGateway {
			nat = &rec.resources[i]
			break
		}
	}
	if nat == nil {
		t.Fatal("no NAT gateway was registered")
	}

	if got := nat.Inputs["availabilityMode"].StringValue(); got != availabilityModeRegional {
		t.Errorf("availabilityMode = %q, want %q", got, availabilityModeRegional)
	}
	if got := nat.Inputs["connectivityType"].StringValue(); got != connectivityTypePublic {
		t.Errorf("connectivityType = %q, want %q", got, connectivityTypePublic)
	}
	if !nat.Inputs["vpcId"].HasValue() {
		t.Error("vpcId must be set for a regional NAT gateway")
	}
	if nat.Inputs["subnetId"].HasValue() {
		t.Error("subnetId must NOT be set for a regional NAT gateway; AWS rejects the combination")
	}
	// Automatic mode: no AZ addresses, so AWS manages expansion and Elastic IPs.
	if nat.Inputs["availabilityZoneAddresses"].HasValue() {
		t.Error("availabilityZoneAddresses must be unset in automatic mode, otherwise AWS " +
			"permanently disables auto-expansion")
	}
}

// TestGraphShape_ZonalNatGatewayArgs is the converse: a zonal gateway must carry a
// subnet and must not carry regional-only fields.
func TestGraphShape_ZonalNatGatewayArgs(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, threeAzArgs(NatGatewayStrategySingle))

	for _, res := range rec.resources {
		if res.TypeToken != typeNatGateway {
			continue
		}
		if !res.Inputs["subnetId"].HasValue() {
			t.Error("subnetId must be set for a zonal NAT gateway")
		}
		if !res.Inputs["allocationId"].HasValue() {
			t.Error("allocationId must be set for a zonal NAT gateway")
		}
		if res.Inputs["availabilityMode"].HasValue() {
			t.Error("availabilityMode must not be set for a zonal NAT gateway")
		}
	}
}

// TestGraphShape_OnePerAzWraparound is the upstream scenario that a naive slice index
// would panic on: more private subnets than availability zones. Route tables are created
// per AZ and the extra subnets wrap onto them.
func TestGraphShape_OnePerAzWraparound(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name: "test",
		Azs:  []string{"eu-west-1a", "eu-west-1b", "eu-west-1c"},
		Public: &PublicSubnetSpec{
			Cidrs: []string{"10.0.101.0/24", "10.0.102.0/24", "10.0.103.0/24"},
		},
		Private: &PrivateSubnetSpec{
			// Five private subnets over three AZs.
			Cidrs: []string{
				"10.0.1.0/24", "10.0.2.0/24", "10.0.3.0/24", "10.0.4.0/24", "10.0.5.0/24",
			},
		},
		NatGateway: &NatGatewaySpec{Strategy: NatGatewayStrategyOnePerAz},
	})

	if got := rec.countOf(typeNatGateway); got != 3 {
		t.Errorf("NAT gateways = %d, want 3 (one per AZ)", got)
	}
	// 1 public + 3 private. The two extra private subnets wrap onto existing tables
	// rather than creating new ones.
	if got := rec.countOf(typeRouteTable); got != 4 {
		t.Errorf("route tables = %d, want 4", got)
	}
	// All 8 subnets still get exactly one association each.
	if got := rec.countOf(typeRtAssoc); got != 8 {
		t.Errorf("route table associations = %d, want 8", got)
	}
}

// TestGraphShape_PerSubnetExceedsAzCount covers the other wraparound direction: NAT
// gateway count follows maxSubnetLength, not the AZ count, so there are more gateways
// than zones and the AZ suffix in their Name tags repeats.
func TestGraphShape_PerSubnetExceedsAzCount(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name: "test",
		Azs:  []string{"eu-west-1a", "eu-west-1b"},
		Public: &PublicSubnetSpec{
			Cidrs: []string{"10.0.101.0/24", "10.0.102.0/24", "10.0.103.0/24"},
		},
		Private: &PrivateSubnetSpec{
			Cidrs: []string{"10.0.1.0/24", "10.0.2.0/24", "10.0.3.0/24"},
		},
		NatGateway: &NatGatewaySpec{Strategy: NatGatewayStrategyPerSubnet},
	})

	// Three subnets over two AZs: maxSubnetLength is 3, so three gateways.
	if got := rec.countOf(typeNatGateway); got != 3 {
		t.Errorf("NAT gateways = %d, want 3 (maxSubnetLength, not AZ count)", got)
	}
	if got := rec.countOf(typeEip); got != 3 {
		t.Errorf("Elastic IPs = %d, want 3", got)
	}
}

func TestGraphShape_MultiplePublicRouteTables(t *testing.T) {
	t.Parallel()

	args := threeAzArgs(NatGatewayStrategyNone)
	args.Public.CreateMultipleRouteTables = true

	rec := buildGraph(t, args)

	// 3 public (one per subnet) + 3 private.
	if got := rec.countOf(typeRouteTable); got != 6 {
		t.Errorf("route tables = %d, want 6", got)
	}
	// One internet route per public route table.
	if got := rec.countOf(typeRoute); got != 3 {
		t.Errorf("routes = %d, want 3", got)
	}
}

func TestGraphShape_ReuseNatIps(t *testing.T) {
	t.Parallel()

	args := threeAzArgs(NatGatewayStrategySingle)
	args.NatGateway.ReuseIps = true
	args.NatGateway.ExternalIpIds = []string{"eipalloc-abc123"}

	rec := buildGraph(t, args)

	if got := rec.countOf(typeEip); got != 0 {
		t.Errorf("Elastic IPs = %d, want 0 when reusing caller-supplied addresses", got)
	}
	if got := rec.countOf(typeNatGateway); got != 1 {
		t.Errorf("NAT gateways = %d, want 1", got)
	}
}

func TestGraphShape_NoNatWithoutStrategy(t *testing.T) {
	t.Parallel()

	// A user setting only tags must not accidentally provision NAT gateways. This is the
	// reason the zero-value strategy is None rather than PerSubnet.
	args := threeAzArgs("")
	args.NatGateway.Tags = map[string]string{"team": "platform"}

	rec := buildGraph(t, args)

	if got := rec.countOf(typeNatGateway); got != 0 {
		t.Errorf("NAT gateways = %d, want 0; an unset strategy must not provision NAT", got)
	}
}

func TestGraphShape_SubnetAvailabilityZoneVsId(t *testing.T) {
	t.Parallel()

	rec := buildGraph(t, &VpcArgs{
		Name:    "test",
		Azs:     []string{"eu-west-1a", "euw1-az2"},
		Private: &PrivateSubnetSpec{Cidrs: []string{"10.0.1.0/24", "10.0.2.0/24"}},
	})

	var byName, byID int
	for _, res := range rec.resources {
		if res.TypeToken != typeSubnet {
			continue
		}
		if res.Inputs["availabilityZone"].HasValue() {
			byName++
		}
		if res.Inputs["availabilityZoneId"].HasValue() {
			byID++
		}
	}

	if byName != 1 || byID != 1 {
		t.Errorf("expected one subnet placed by zone name and one by zone ID, got %d by name and %d by ID",
			byName, byID)
	}
}

func TestGraphShape_TagsAreMerged(t *testing.T) {
	t.Parallel()

	args := threeAzArgs(NatGatewayStrategyNone)
	args.Tags = map[string]string{"Environment": "dev"}
	args.Private.Tags = map[string]string{"Tier": "app"}

	rec := buildGraph(t, args)

	for _, res := range rec.resources {
		if res.TypeToken != typeSubnet {
			continue
		}
		tags := res.Inputs["tags"].ObjectValue()
		if !tags["Environment"].HasValue() {
			t.Error("VPC-wide tags should be applied to subnets")
		}
		if !tags["Name"].HasValue() {
			t.Error("subnets should receive a generated Name tag")
		}
	}
}

// TestGraphShape_UserNameTagOverridesGenerated pins upstream's surprising merge order.
func TestGraphShape_UserNameTagOverridesGenerated(t *testing.T) {
	t.Parallel()

	args := threeAzArgs(NatGatewayStrategyNone)
	args.Private.Tags = map[string]string{"Name": "explicit-name"}

	rec := buildGraph(t, args)

	for _, res := range rec.resources {
		if res.TypeToken != typeSubnet {
			continue
		}
		tags := res.Inputs["tags"].ObjectValue()
		name := tags["Name"].StringValue()
		if strings.HasPrefix(name, "test-private") {
			t.Errorf("caller-supplied Name tag should override the generated one, got %q", name)
		}
	}
}

func TestConstruction_ValidationErrorsSurface(t *testing.T) {
	t.Parallel()

	t.Run("unknown strategy", func(t *testing.T) {
		t.Parallel()
		args := threeAzArgs("Nonsense")
		if err := buildGraphErr(t, args); !strings.Contains(err.Error(), "unknown natGateway.strategy") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("one per az with too few public subnets", func(t *testing.T) {
		t.Parallel()
		args := threeAzArgs(NatGatewayStrategyOnePerAz)
		args.Public.Cidrs = []string{"10.0.101.0/24", "10.0.102.0/24"}
		err := buildGraphErr(t, args)
		if !strings.Contains(err.Error(), "at least as many public subnets") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("one per az with no availability zones", func(t *testing.T) {
		t.Parallel()
		args := threeAzArgs(NatGatewayStrategyOnePerAz)
		args.Azs = nil
		err := buildGraphErr(t, args)
		if !strings.Contains(err.Error(), "requires at least one availability zone") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("regional without internet gateway", func(t *testing.T) {
		t.Parallel()
		no := false
		args := threeAzArgs(NatGatewayStrategyRegional)
		args.InternetGateway = &InternetGatewaySpec{Create: &no}
		if err := buildGraphErr(t, args); !strings.Contains(err.Error(), "requires an internet gateway") {
			t.Errorf("unexpected error: %v", err)
		}
	})
}
