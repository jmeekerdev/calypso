package process

import "testing"

func TestOnlyDelegatedGroupsAreUsed(t *testing.T) {
	for membership, want := range map[string]string{
		"0::/system.slice/calypsod.service/daemon\n": "/system.slice/calypsod.service",
		"0::/system.slice/calypsod.service\n":        "",
		"0::/daemon\n":                               "",
		"1:name=systemd:/a/daemon\n":                 "",
		"":                                           "",
	} {
		if got, err := parentGroup(membership); got != want || (err == nil) != (want != "") {
			t.Errorf("%q: got %q, %v", membership, got, err)
		}
	}
}
