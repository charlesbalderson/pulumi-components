package vpc

import (
	"fmt"
	"net/netip"
	"regexp"

	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

// atIndex returns list[i], wrapping around the end of the list rather than panicking.
//
// This is how subnets are spread over availability zones: six subnets across three zones
// gives a, b, c, a, b, c. It is also how subnets associate with route tables when there
// are fewer tables than subnets. Returns the zero value for an empty list.
func atIndex[T any](list []T, i int) T {
	var zero T
	if len(list) == 0 {
		return zero
	}
	i %= len(list)
	if i < 0 {
		i += len(list)
	}
	return list[i]
}

// firstNonEmpty returns the first list that has any entries, or nil if all are empty.
//
// Used where a subnet type falls back to the private route tables when it has none of
// its own.
func firstNonEmpty[T any](lists ...[]T) []T {
	for _, l := range lists {
		if len(l) > 0 {
			return l
		}
	}
	return nil
}

// mergeTags combines tag maps, with later maps overriding earlier ones key by key.
//
// Callers pass the generated Name tag first, so a caller-supplied "Name" wins. That is
// intentional: it is the only way to override a generated resource name.
func mergeTags(maps ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range maps {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

// azNamePattern matches an availability zone NAME such as "eu-west-1a", as opposed to an
// availability zone ID such as "euw1-az1".
var azNamePattern = regexp.MustCompile(`^[a-z]{2}-`)

// isAvailabilityZoneName reports whether az is a zone name rather than a zone ID, so the
// right one of the two mutually exclusive subnet fields can be set. It distinguishes the
// two forms; it does not validate that either names a real zone.
func isAvailabilityZoneName(az string) bool {
	return azNamePattern.MatchString(az)
}

// zoneName builds "<prefix>-<az>", adding an occurrence number when there are more
// resources than availability zones and the zone would otherwise repeat.
//
// Three subnets over three zones give <prefix>-eu-west-1a, -1b and -1c. A fourth wraps
// back to the first zone and becomes <prefix>-eu-west-1a-2, so the Name tags stay unique.
//
// The upstream Terraform module does not do this: its names collide silently, which makes
// tag-based cost allocation and console navigation ambiguous exactly when there is most
// to disambiguate.
func zoneName(prefix string, azs []string, index int) string {
	az := atIndex(azs, index)
	if az == "" {
		return prefix
	}

	name := prefix + "-" + az
	if index >= len(azs) {
		// index/len(azs) is the lap number; +1 makes it a 1-based occurrence count, so
		// the second time a zone appears it is suffixed "-2".
		name = fmt.Sprintf("%s-%d", name, index/len(azs)+1)
	}
	return name
}

// subnetName derives a subnet's Name tag.
//
// The names override list may be shorter than the subnet list; entries past its end fall
// back to the generated "<vpc>-<suffix>-<az>" form, as does an empty string.
func subnetName(names []string, vpcName, suffix string, azs []string, index int) string {
	if index >= 0 && index < len(names) && names[index] != "" {
		return names[index]
	}
	return zoneName(fmt.Sprintf("%s-%s", vpcName, suffix), azs, index)
}

// ipv6Subnet carves the index-th /64 out of a VPC's /56 IPv6 block.
//
// The VPC's block is only known after creation, so this has to run inside an Apply. That
// is safe here because the result is a resource ARGUMENT, not a decision about how many
// resources to create.
func ipv6Subnet(vpcCidr pulumi.StringOutput, index int) pulumi.StringOutput {
	return vpcCidr.ApplyT(func(cidr string) (string, error) {
		if cidr == "" {
			return "", nil
		}
		prefix, err := netip.ParsePrefix(cidr)
		if err != nil {
			return "", fmt.Errorf("failed to parse VPC IPv6 CIDR %q: %w", cidr, err)
		}
		if index < 0 || index > 255 {
			return "", fmt.Errorf("IPv6 prefix index %d is out of range; valid values are 0-255", index)
		}

		// A /56 leaves 8 bits of subnet space, which is byte 7 of the address.
		addr := prefix.Addr().As16()
		addr[7] = byte(index)

		return netip.PrefixFrom(netip.AddrFrom16(addr), 64).String(), nil
	}).(pulumi.StringOutput)
}
