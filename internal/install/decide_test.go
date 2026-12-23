package install

import "testing"

func TestDecide(t *testing.T) {
	cases := []struct {
		name           string
		exists         bool
		reg, exe, mine string
		force          bool
		want           Decision
		installed      string
	}{
		{"nothing installed", false, "", "", "0.2.0", false, Install, ""},
		{"older installed", true, "0.1.0", "0.1.0", "0.2.0", false, Install, "0.1.0"},
		{"same installed", true, "0.2.0", "0.2.0", "0.2.0", false, StartInstalled, "0.2.0"},
		{"newer installed", true, "0.3.0", "0.3.0", "0.2.0", false, RefuseNewer, "0.3.0"},
		{"newer installed, -force", true, "0.3.0", "0.3.0", "0.2.0", true, Install, "0.3.0"},
		{"registry entry missing, exe newer", true, "", "0.3.0", "0.2.0", false, RefuseNewer, "0.3.0"},
		{"registry stale, exe newer", true, "0.1.0", "0.3.0", "0.2.0", false, RefuseNewer, "0.3.0"},
		{"exe has no version resource, registry newer", true, "0.3.0", "", "0.2.0", false, RefuseNewer, "0.3.0"},
		{"no version known at all", true, "", "", "0.2.0", false, Install, ""},
	}
	for _, c := range cases {
		got, inst := Decide(c.exists, c.reg, c.exe, c.mine, c.force)
		if got != c.want || inst != c.installed {
			t.Errorf("%s: got %v (installed %q), want %v (%q)", c.name, got, inst, c.want, c.installed)
		}
	}
}
