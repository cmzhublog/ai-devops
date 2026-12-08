package aliyun

import (
	"errors"
	"net/netip"
	"sort"
)

// ecsAddresses follows documented response paths; it never searches arbitrary provider fields.
func ecsAddresses(raw map[string]any) (map[string]any, error) {
	result := map[string]any{}
	paths := map[string][][]string{
		"private_ips":    {{"VpcAttributes", "PrivateIpAddress", "IpAddress"}, {"InnerIpAddress", "IpAddress"}, {"NetworkInterfaces", "NetworkInterface", "PrimaryIpAddress"}, {"NetworkInterfaces", "NetworkInterface", "PrivateIpSets", "PrivateIpSet", "PrivateIpAddress"}},
		"public_ips":     {{"PublicIpAddress", "IpAddress"}},
		"eip_addresses":  {{"EipAddress", "IpAddress"}},
		"ipv6_addresses": {{"NetworkInterfaces", "NetworkInterface", "Ipv6Sets", "Ipv6Set", "Ipv6Address"}, {"Ipv6Addresses", "Ipv6Address"}},
	}
	for field, sources := range paths {
		unique := map[string]bool{}
		for _, path := range sources {
			for _, text := range addressValues(raw, path) {
				if text == "" {
					continue
				}
				address, err := netip.ParseAddr(text)
				if err != nil || address.Zone() != "" {
					return nil, errors.New("invalid provider IP address")
				}
				address = address.Unmap()
				if (field == "ipv6_addresses") != address.Is6() {
					return nil, errors.New("unexpected provider IP family")
				}
				unique[address.String()] = true
			}
		}
		if len(unique) > 100 {
			return nil, errors.New("excessive provider IP addresses")
		}
		values := []string{}
		for value := range unique {
			values = append(values, value)
		}
		sort.Strings(values)
		result[field] = values
	}
	return result, nil
}
func addressValues(value any, path []string) []string {
	switch current := value.(type) {
	case map[string]any:
		if len(path) > 0 {
			return addressValues(current[path[0]], path[1:])
		}
	case []any:
		values := []string{}
		for _, item := range current {
			values = append(values, addressValues(item, path)...)
		}
		return values
	case []string:
		if len(path) == 0 {
			return current
		}
	case string:
		if len(path) == 0 {
			return []string{current}
		}
	}
	return nil
}
