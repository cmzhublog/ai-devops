package aliyun

import (
	"reflect"
	"testing"
)

func TestECSNetworkMappingAndEmptyAddresses(t *testing.T) {
	raw := map[string]any{
		"VpcAttributes":   map[string]any{"PrivateIpAddress": map[string]any{"IpAddress": []any{"10.0.0.8"}}},
		"InnerIpAddress":  map[string]any{"IpAddress": []string{"10.0.0.7"}},
		"PublicIpAddress": map[string]any{"IpAddress": []any{"192.0.2.1"}},
		"EipAddress":      map[string]any{"IpAddress": "198.51.100.1"},
		"NetworkInterfaces": map[string]any{"NetworkInterface": []any{
			map[string]any{"PrimaryIpAddress": "10.0.0.8", "PrivateIpSets": map[string]any{"PrivateIpSet": []any{map[string]any{"PrivateIpAddress": "10.0.0.9"}}}, "Ipv6Sets": map[string]any{"Ipv6Set": []any{map[string]any{"Ipv6Address": "2001:0db8::1"}, map[string]any{"Ipv6Address": "2001:db8::1"}}}},
		}},
	}
	got, err := ecsAddresses(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"private_ips": []string{"10.0.0.7", "10.0.0.8", "10.0.0.9"}, "public_ips": []string{"192.0.2.1"}, "eip_addresses": []string{"198.51.100.1"}, "ipv6_addresses": []string{"2001:db8::1"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected address mapping: %#v", got)
	}
	empty, err := ecsAddresses(map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range empty {
		if values, ok := value.([]string); !ok || len(values) != 0 {
			t.Fatal("absent provider addresses must clear old observed values")
		}
	}
	for _, invalid := range []string{"not-an-ip", "192.0.2.1/24", "fe80::1%eth0", "2001:db8::1"} {
		if _, err := ecsAddresses(map[string]any{"PublicIpAddress": map[string]any{"IpAddress": []any{invalid}}}); err == nil {
			t.Fatal("invalid public IPv4 accepted")
		}
	}
}
