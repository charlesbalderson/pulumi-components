package vpc

import (
	"reflect"
	"testing"
)

func TestAtIndex(t *testing.T) {
	t.Parallel()

	three := []string{"a", "b", "c"}

	tests := []struct {
		name  string
		list  []string
		index int
		want  string
	}{
		{"in range", three, 0, "a"},
		{"in range last", three, 2, "c"},

		// Wrapping is how subnets spread over zones and how subnets share route tables
		// when there are fewer tables than subnets.
		{"wraps once", three, 3, "a"},
		{"wraps mid", three, 4, "b"},
		{"wraps twice", three, 7, "b"},

		{"single element list always wraps to 0", []string{"only"}, 9, "only"},
		{"empty list yields zero value", nil, 0, ""},
		{"empty list yields zero value at high index", []string{}, 5, ""},

		// Go's % keeps the sign of the dividend, so a negative index needs correcting or
		// the lookup panics.
		{"negative index", three, -1, "c"},
		{"negative index wrapping", three, -4, "c"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := atIndex(tc.list, tc.index); got != tc.want {
				t.Errorf("atIndex(%v, %d) = %q, want %q", tc.list, tc.index, got, tc.want)
			}
		})
	}
}

// TestAtIndex_SubnetsShareRouteTables spells out the scenario a plain slice index would
// panic on: five private subnets over three per-zone route tables.
func TestAtIndex_SubnetsShareRouteTables(t *testing.T) {
	t.Parallel()

	routeTables := []string{"rt-a", "rt-b", "rt-c"}
	want := []string{"rt-a", "rt-b", "rt-c", "rt-a", "rt-b"}

	got := make([]string, 5)
	for i := range got {
		got[i] = atIndex(routeTables, i)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("five subnets over three route tables = %v, want %v", got, want)
	}
}

func TestFirstNonEmpty(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		lists [][]string
		want  []string
	}{
		{"first non-empty wins", [][]string{{"a"}, {"b"}}, []string{"a"}},
		{"skips empty first", [][]string{{}, {"b"}}, []string{"b"}},
		{"skips nil first", [][]string{nil, {"b"}}, []string{"b"}},
		{"all empty yields nil", [][]string{nil, {}}, nil},
		{"no args yields nil", nil, nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := firstNonEmpty(tc.lists...); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("firstNonEmpty(%v) = %v, want %v", tc.lists, got, tc.want)
			}
		})
	}
}

// TestMergeTags_NameIsOverridable pins the precedence that makes a caller-supplied Name
// tag win over the generated one. It is the only way to override a resource's name.
func TestMergeTags_NameIsOverridable(t *testing.T) {
	t.Parallel()

	generated := map[string]string{"Name": "vpc-public-eu-west-1a"}
	vpcTags := map[string]string{"Environment": "dev"}
	subnetTags := map[string]string{"Name": "custom-name", "Tier": "web"}

	got := mergeTags(generated, vpcTags, subnetTags)

	want := map[string]string{
		"Name":        "custom-name",
		"Environment": "dev",
		"Tier":        "web",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("mergeTags = %v, want %v", got, want)
	}
}

func TestMergeTags_DoesNotMutateInputs(t *testing.T) {
	t.Parallel()

	first := map[string]string{"a": "1"}
	mergeTags(first, map[string]string{"b": "2"})

	if len(first) != 1 {
		t.Errorf("mergeTags mutated its first argument: %v", first)
	}
}

func TestIsAvailabilityZoneName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		az   string
		want bool
	}{
		{"eu-west-1a", true},
		{"us-east-1f", true},
		{"ap-southeast-2c", true},
		{"euw1-az1", false},
		{"use1-az4", false},
		{"", false},
	}

	for _, tc := range tests {
		t.Run(tc.az, func(t *testing.T) {
			t.Parallel()
			if got := isAvailabilityZoneName(tc.az); got != tc.want {
				t.Errorf("isAvailabilityZoneName(%q) = %v, want %v", tc.az, got, tc.want)
			}
		})
	}
}

func TestSubnetName(t *testing.T) {
	t.Parallel()

	azs := []string{"eu-west-1a", "eu-west-1b", "eu-west-1c"}

	tests := []struct {
		name  string
		names []string
		index int
		want  string
	}{
		{"generated when no overrides", nil, 0, "vpc-public-eu-west-1a"},
		{"generated at index 2", nil, 2, "vpc-public-eu-west-1c"},
		{"override used when present", []string{"custom-a"}, 0, "custom-a"},

		// A short override list falls through to generated names for the remainder.
		{"short override list falls through", []string{"custom-a"}, 1, "vpc-public-eu-west-1b"},
		{"empty string override falls through", []string{""}, 0, "vpc-public-eu-west-1a"},

		// More subnets than zones: an occurrence number keeps the names unique.
		{"az wraps past end", nil, 3, "vpc-public-eu-west-1a-2"},
		{"az wraps twice", nil, 6, "vpc-public-eu-west-1a-3"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := subnetName(tc.names, "vpc", "public", azs, tc.index)
			if got != tc.want {
				t.Errorf("subnetName(%v, index=%d) = %q, want %q", tc.names, tc.index, got, tc.want)
			}
		})
	}
}

// TestZoneName_ProducesUniqueNames is the property the occurrence numbering exists for.
func TestZoneName_ProducesUniqueNames(t *testing.T) {
	t.Parallel()

	for _, azCount := range []int{1, 2, 3, 5} {
		azs := make([]string, azCount)
		for i := range azs {
			azs[i] = string(rune('a' + i))
		}

		seen := map[string]int{}
		for i := 0; i < azCount*3+1; i++ {
			name := zoneName("vpc", azs, i)
			if prev, dup := seen[name]; dup {
				t.Errorf("%d zones: indices %d and %d both produced %q", azCount, prev, i, name)
			}
			seen[name] = i
		}
	}
}

// TestZoneName_NoSuffixWithinFirstLap keeps the common case clean: with no more resources
// than zones the names carry no occurrence number at all.
func TestZoneName_NoSuffixWithinFirstLap(t *testing.T) {
	t.Parallel()

	azs := []string{"eu-west-1a", "eu-west-1b", "eu-west-1c"}
	for i, want := range []string{"vpc-eu-west-1a", "vpc-eu-west-1b", "vpc-eu-west-1c"} {
		if got := zoneName("vpc", azs, i); got != want {
			t.Errorf("zoneName(index=%d) = %q, want %q", i, got, want)
		}
	}
}

func TestZoneName_EmptyZoneList(t *testing.T) {
	t.Parallel()

	if got := zoneName("vpc", nil, 0); got != "vpc" {
		t.Errorf("zoneName with no zones = %q, want %q", got, "vpc")
	}
}
