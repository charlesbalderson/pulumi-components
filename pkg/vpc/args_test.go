package vpc

import (
	"reflect"
	"testing"
)

// TestArgsTypesDoNotUseEmbedding is a guardrail, not a behavioural test.
//
// infer generates the package schema with reflect.VisibleFields, which includes promoted
// fields, but unmarshals construct inputs by walking `pulumi:"..."` tags WITHOUT
// traversing embedded structs. An embedded field therefore appears in the schema, is
// accepted from consumers, and then arrives in Go as its zero value — with no error and
// no warning.
//
// That failure is invisible at runtime, so it has to be caught here. If this test fails,
// replace the embedding with explicit fields; see docs/decisions.md.
func TestArgsTypesDoNotUseEmbedding(t *testing.T) {
	t.Parallel()

	roots := []reflect.Type{
		reflect.TypeOf(VpcArgs{}),
		reflect.TypeOf(Vpc{}),
	}

	// Only our own types participate in the schema by value. Pulumi SDK types
	// (pulumi.StringOutput and friends) embed SDK internals by design and are
	// marshalled by the SDK itself, so they are out of scope.
	ourPackage := reflect.TypeOf(VpcArgs{}).PkgPath()

	seen := map[reflect.Type]bool{}
	for _, root := range roots {
		assertNoEmbedding(t, root, root.Name(), ourPackage, seen)
	}
}

func assertNoEmbedding(t *testing.T, typ reflect.Type, path, ourPackage string, seen map[reflect.Type]bool) {
	t.Helper()

	for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice || typ.Kind() == reflect.Map {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct || seen[typ] || typ.PkgPath() != ourPackage {
		return
	}
	seen[typ] = true

	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)

		// pulumi.ResourceState must be embedded on the component struct itself — that is
		// how the Pulumi SDK identifies a component. It carries no schema properties, so
		// it is exempt.
		if field.Anonymous && field.Type.String() == "pulumi.ResourceState" {
			continue
		}

		if field.Anonymous {
			t.Errorf("%s.%s is an embedded struct.\n"+
				"infer emits embedded fields into the schema but does not unmarshal them back, "+
				"so their values are silently lost. Declare the fields explicitly instead.",
				path, field.Name)
			continue
		}

		assertNoEmbedding(t, field.Type, path+"."+field.Name, ourPackage, seen)
	}
}

// TestSpecDefaults pins the default-application helpers. Each corresponds to a Terraform
// variable whose default is true, where a plain Go bool would silently invert it.
func TestSpecDefaults(t *testing.T) {
	t.Parallel()

	t.Run("internet gateway defaults to created", func(t *testing.T) {
		t.Parallel()

		yes, no := true, false
		tests := []struct {
			name string
			spec *InternetGatewaySpec
			want bool
		}{
			{"nil spec", nil, true},
			{"spec with nil create", &InternetGatewaySpec{}, true},
			{"explicit true", &InternetGatewaySpec{Create: &yes}, true},
			{"explicit false", &InternetGatewaySpec{Create: &no}, false},
		}
		for _, tc := range tests {
			if got := tc.spec.createInternetGateway(); got != tc.want {
				t.Errorf("%s: createInternetGateway() = %v, want %v", tc.name, got, tc.want)
			}
		}
	})

	t.Run("private nat route defaults to created", func(t *testing.T) {
		t.Parallel()

		no := false
		tests := []struct {
			name string
			spec *NatGatewaySpec
			want bool
		}{
			{"nil spec", nil, true},
			{"spec with nil flag", &NatGatewaySpec{}, true},
			{"explicit false", &NatGatewaySpec{CreatePrivateRoute: &no}, false},
		}
		for _, tc := range tests {
			if got := tc.spec.createPrivateRoute(); got != tc.want {
				t.Errorf("%s: createPrivateRoute() = %v, want %v", tc.name, got, tc.want)
			}
		}
	})

	t.Run("nat destination cidr defaults to all traffic", func(t *testing.T) {
		t.Parallel()

		if got := (*NatGatewaySpec)(nil).destinationCidrBlock(); got != "0.0.0.0/0" {
			t.Errorf("nil spec destinationCidrBlock() = %q, want 0.0.0.0/0", got)
		}
		spec := &NatGatewaySpec{DestinationCidrBlock: "10.0.0.0/8"}
		if got := spec.destinationCidrBlock(); got != "10.0.0.0/8" {
			t.Errorf("destinationCidrBlock() = %q, want 10.0.0.0/8", got)
		}
	})

	t.Run("nil nat spec is the None strategy", func(t *testing.T) {
		t.Parallel()

		got, err := (*NatGatewaySpec)(nil).strategy()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != NatGatewayStrategyNone {
			t.Errorf("nil spec strategy() = %q, want %q", got, NatGatewayStrategyNone)
		}
	})
}
