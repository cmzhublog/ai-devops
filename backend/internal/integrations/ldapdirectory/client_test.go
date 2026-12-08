package ldapdirectory

import "testing"

func TestDirectoryRequiresVerifiedTLSAndSafeAttributes(t *testing.T) {
	base := Config{URL: "ldaps://directory.example:636", BaseDN: "dc=example", BindDN: "cn=reader,dc=example", PasswordFile: "/run/secrets/ldap_password"}
	for _, endpoint := range []string{"ldap://directory.example:389", "ldaps://user:password@directory.example", "ldaps://directory.example/path", "ldaps://directory.example?filter=all"} {
		config := base
		config.URL = endpoint
		if _, err := New(config); err == nil {
			t.Fatal("unsafe endpoint accepted")
		}
	}
	bad := base
	bad.UsernameAttribute = "uid)(objectClass=*"
	if _, err := New(bad); err == nil {
		t.Fatal("LDAP filter attribute injection accepted")
	}
	bad = base
	bad.CAFile = "/nonexistent/ca.pem"
	if _, err := New(bad); err == nil {
		t.Fatal("missing CA silently ignored")
	}
	if _, err := New(base); err != nil {
		t.Fatal(err)
	}
}
