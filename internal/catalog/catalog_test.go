package catalog

import "testing"

func TestParseRef(t *testing.T) {
	for _, tc := range []struct{ ref, name, ver string }{
		{"oci://ghcr.io/kubara-io/catalogs/general:3.0.0", "general", "3.0.0"},
		{"oci://ghcr.io/kubara-io/catalogs/general:2026.50.2", "general", "2026.50.2"},
		{"oci://ghcr.io/kubara-io/catalogs/bootstrap:2026.50.2", "bootstrap", "2026.50.2"},
	} {
		name, version, ok := ParseRef(tc.ref)
		if !ok || name != tc.name || version != tc.ver {
			t.Fatalf("ParseRef(%q) = %q %q %v", tc.ref, name, version, ok)
		}
	}
	if _, _, ok := ParseRef("oci://example.com/other:1"); ok {
		t.Fatal("a non-Kubara reference parsed")
	}
}

func TestPairUsesTheNewestBootstrapAtOrBelow(t *testing.T) {
	boot, general, err := Pair("5.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if general.Version != "5.1.0" || boot.Version != "5.0.1" {
		t.Fatalf("pair = bootstrap %s, general %s", boot.Version, general.Version)
	}
	if _, _, err := Pair("9.9.9"); err == nil {
		t.Fatal("an unknown catalog version paired")
	}
}

func TestMatchOnlyClaimsTheExactVersionFromTheSameRepository(t *testing.T) {
	w := Workshop{Charts: []WorkshopChart{
		{Chart: "traefik", Version: "41.0.2", Repository: "oci://ghcr.io/traefik/helm"},
		{Chart: "web", Version: "1.0.0", Repository: "https://charts.example.com"},
	}}
	cases := []struct {
		chart Chart
		want  string
	}{
		{Chart{Name: "traefik", Version: "41.0.2", Repository: "oci://ghcr.io/traefik/helm"}, "checked"},
		{Chart{Name: "traefik", Version: "41.4.0", Repository: "oci://ghcr.io/traefik/helm/"}, "other-version"},
		{Chart{Name: "web", Version: "1.0.0", Repository: "https://mirror.example.com"}, "other-repository"},
		{Chart{Name: "absent", Version: "1.0.0", Repository: "https://x"}, "unchecked"},
	}
	for _, c := range cases {
		if got := w.Match(c.chart).Status; got != c.want {
			t.Errorf("%s@%s from %s: %s, want %s", c.chart.Name, c.chart.Version, c.chart.Repository, got, c.want)
		}
	}
}

func TestEmbeddedSnapshotsLoad(t *testing.T) {
	for _, v := range []string{"1.1.0", "3.0.0", "5.1.0", "2026.50.2"} {
		boot, general, err := Pair(v)
		if err != nil {
			t.Errorf("%s: %v", v, err)
			continue
		}
		if v == "2026.50.2" {
			if boot.Version != "2026.50.2" || general.Version != "2026.50.2" {
				t.Errorf("2026.50.2 pair = bootstrap %s, general %s", boot.Version, general.Version)
			}
			if _, ok := boot.Service("cluster-credential-rotator"); !ok {
				t.Errorf("bootstrap 2026.50.2 lacks cluster-credential-rotator")
			}
		}
	}
	w, err := LoadWorkshop()
	if err != nil || len(w.Charts) == 0 || w.Source.Commit == "" {
		t.Fatalf("workshop evidence: %d charts, commit %q, err %v", len(w.Charts), w.Source.Commit, err)
	}
}
