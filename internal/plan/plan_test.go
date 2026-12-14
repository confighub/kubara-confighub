package plan

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/confighub/kubara-confighub/internal/catalog"
	"github.com/confighub/kubara-confighub/internal/platform"
)

var update = flag.Bool("update", false, "rewrite the golden files under examples/cub-kubara")

const golden = "../../examples/cub-kubara"

func check(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join(golden, name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s: %v (run go test ./internal/plan -update)", path, err)
	}
	if string(want) != got {
		t.Fatalf("%s differs from the output; rerun with -update after reviewing:\n%s", path, got)
	}
}

// The committed four-cluster reference platform: one hub, three spokes, the
// Kubara 1.1 catalogs.
func TestPlanReferencePlatform(t *testing.T) {
	p, err := platform.Load("../../examples/kubara/current-platform/source/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p.Dir = "examples/kubara/current-platform/source"
	pl, err := Build(p, Options{Prefix: "hx"})
	if err != nil {
		t.Fatal(err)
	}
	if len(pl.Problems) != 0 {
		t.Fatalf("unexpected problems: %v", pl.Problems)
	}
	if got := len(pl.Stages); got != 3 {
		t.Fatalf("stages = %d, want dev, staging, prod", got)
	}
	if pl.Hub != "hx-app-dev" {
		t.Fatalf("hub = %q", pl.Hub)
	}
	check(t, "plan-reference-platform.txt", Render(pl))
}

func TestServicesCatalog3(t *testing.T) {
	boot, general, err := catalog.Pair("3.0.0")
	if err != nil {
		t.Fatal(err)
	}
	w, err := catalog.LoadWorkshop()
	if err != nil {
		t.Fatal(err)
	}
	check(t, "services-3.0.0.txt", RenderServices(boot, general, w))
}

// Kubara released general 5.1.0 with bootstrap 5.0.1; the listing pairs them
// the way 3.0.0 pairs, and shows 5.1.0's new infrastructure category.
func TestServicesCatalog5(t *testing.T) {
	boot, general, err := catalog.Pair("5.1.0")
	if err != nil {
		t.Fatal(err)
	}
	w, err := catalog.LoadWorkshop()
	if err != nil {
		t.Fatal(err)
	}
	check(t, "services-5.1.0.txt", RenderServices(boot, general, w))
}

const catalog5 = `version: v1alpha4
bootstrapCatalog: oci://ghcr.io/kubara-io/catalogs/bootstrap:5.0.1
clusters:
  - name: hub
    stage: dev
    type: hub
    argocd: {selfManaged: enabled}
    catalogs: [oci://ghcr.io/kubara-io/catalogs/general:5.1.0]
    services: {crossplane: {status: enabled}, homer-dashboard: {status: enabled}}
  - name: edge
    stage: prod
    type: spoke
    argocd: {selfManaged: disabled}
    catalogs: [oci://ghcr.io/kubara-io/catalogs/general:5.1.0]
    services: {crossplane: {status: enabled}}
`

// A config on the 5.x catalogs plans the way a 3.0.0 one does.
func TestPlanCatalog5(t *testing.T) {
	pl, err := Build(writeConfig(t, catalog5), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(pl.Problems) != 0 || len(pl.Notes) != 0 {
		t.Fatalf("problems %v, notes %v", pl.Problems, pl.Notes)
	}
	if pl.Bootstrap.Version != "5.0.1" || pl.General.Version != "5.1.0" {
		t.Fatalf("catalogs = bootstrap %s, general %s", pl.Bootstrap.Version, pl.General.Version)
	}
	got := map[string]string{}
	for _, c := range pl.Components {
		var clusters []string
		for _, v := range c.Variants {
			clusters = append(clusters, v.Cluster)
		}
		got[c.Name] = c.Catalog + " " + strings.Join(clusters, ",")
	}
	want := map[string]string{
		"argo-cd":         "bootstrap 5.0.1 hub",
		"bootstrap-crds":  "bootstrap 5.0.1 hub,edge",
		"crossplane":      "general 5.1.0 hub,edge",
		"homer-dashboard": "general 5.1.0 hub",
	}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s = %q, want %q", name, got[name], w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("components = %v", got)
	}
	for _, c := range pl.Components {
		if c.Name == "crossplane" && (c.Category != "infrastructure" || len(c.Upstream) != 1 || c.Upstream[0].Chart.Version != "2.4.1") {
			t.Errorf("crossplane = %+v", c)
		}
	}
	// A bootstrap catalog the plugin does not carry is noted, not refused.
	pl, err = Build(writeConfig(t, strings.Replace(catalog5, "bootstrap:5.0.1", "bootstrap:5.0.0", 1)), Options{})
	if err != nil || len(pl.Problems) != 0 || !strings.Contains(strings.Join(pl.Notes, ""), "bootstrapCatalog is 5.0.0; the catalog snapshot that pairs with general 5.1.0 is bootstrap 5.0.1") {
		t.Fatalf("err %v, problems %v, notes %v", err, pl.Problems, pl.Notes)
	}
}

func writeConfig(t *testing.T, body string) platform.Platform {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := platform.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const twoHubs = `version: v1alpha4
bootstrapCatalog: oci://ghcr.io/kubara-io/catalogs/bootstrap:3.0.0
clusters:
  - name: a
    stage: dev
    type: hub
    catalogs: [oci://ghcr.io/kubara-io/catalogs/general:3.0.0]
    services: {traefik: {status: enabled}}
  - name: b
    stage: prod
    type: hub
    catalogs: [oci://ghcr.io/kubara-io/catalogs/general:3.0.0]
    services: {homer-dashboard: {status: enabled}, nope: {status: enabled}}
`

func TestPlanProblems(t *testing.T) {
	pl, err := Build(writeConfig(t, twoHubs), Options{})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(pl.Problems, "\n")
	for _, want := range []string{"one hub per config", "enables nope"} {
		if !strings.Contains(joined, want) {
			t.Errorf("problems do not mention %q:\n%s", want, joined)
		}
	}
}

func TestSpokeCannotRunHubOnlyService(t *testing.T) {
	cfg := strings.Replace(twoHubs, "type: hub\n    catalogs: [oci://ghcr.io/kubara-io/catalogs/general:3.0.0]\n    services: {homer", "type: spoke\n    catalogs: [oci://ghcr.io/kubara-io/catalogs/general:3.0.0]\n    services: {homer", 1)
	pl, err := Build(writeConfig(t, cfg), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(pl.Problems, "\n"), "homer-dashboard runs only on hub") {
		t.Fatalf("expected a cluster-type problem, got %v", pl.Problems)
	}
}

func TestExplicitStageOrder(t *testing.T) {
	got := orderStages([]string{"prod", "canary", "dev"}, []string{"dev", "canary", "prod"})
	if strings.Join(got, ",") != "dev,canary,prod" {
		t.Fatalf("order = %v", got)
	}
	got = orderStages([]string{"prod", "canary", "dev"}, []string{"canary", "dev", "prod"})
	if strings.Join(got, ",") != "canary,dev,prod" {
		t.Fatalf("order = %v", got)
	}
	got = orderStages([]string{"prod", "staging", "dev", "edge"}, nil)
	if strings.Join(got, ",") != "dev,staging,prod,edge" {
		t.Fatalf("default order = %v", got)
	}
}

const catalogPerCluster = `version: v1alpha4
bootstrapCatalog: oci://ghcr.io/kubara-io/catalogs/bootstrap:3.0.0
clusters:
  - name: hub
    stage: dev
    type: hub
    argocd: {selfManaged: enabled}
    catalogs: [oci://ghcr.io/kubara-io/catalogs/general:3.0.0]
    services: {traefik: {status: enabled}}
  - name: spoke
    stage: prod
    type: spoke
    argocd: {selfManaged: enabled}
    services: {traefik: {status: enabled}}
`

func TestEveryClusterNeedsItsOwnGeneralCatalog(t *testing.T) {
	pl, err := Build(writeConfig(t, catalogPerCluster), Options{})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(pl.Problems, "\n")
	if !strings.Contains(joined, "cluster spoke reads no Kubara general catalog") {
		t.Fatalf("expected a per-cluster catalog problem, got:\n%s", joined)
	}
}

func TestSpokeWithItsOwnArgoCDIsAProblem(t *testing.T) {
	pl, err := Build(writeConfig(t, catalogPerCluster), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(pl.Problems, "\n"), "spoke spoke has argocd.selfManaged enabled") {
		t.Fatalf("expected a selfManaged problem, got %v", pl.Problems)
	}
}

const threeStages = `version: v1alpha4
bootstrapCatalog: oci://ghcr.io/kubara-io/catalogs/bootstrap:3.0.0
clusters:
  - name: hub-dev
    stage: dev
    type: hub
    argocd: {selfManaged: enabled}
    catalogs: [oci://ghcr.io/kubara-io/catalogs/general:3.0.0]
    services: {traefik: {status: enabled}}
  - name: edge-staging
    stage: staging
    type: spoke
    argocd: {selfManaged: disabled}
    catalogs: [oci://ghcr.io/kubara-io/catalogs/general:3.0.0]
    services: {traefik: {status: enabled}}
  - name: edge-prod
    stage: prod
    type: spoke
    argocd: {selfManaged: disabled}
    catalogs: [oci://ghcr.io/kubara-io/catalogs/general:3.0.0]
    services: {traefik: {status: enabled}}
`

// A stage --stages left out used to go last, so dev,prod took a change to
// staging after prod. plan, apply, handover, check and handback all build
// their plan here, so each refuses such a --stages.
func TestStagesMustNameEveryStageOnce(t *testing.T) {
	p := writeConfig(t, threeStages)
	for _, tc := range []struct {
		stages []string
		want   []string
	}{
		{[]string{"dev", "prod"}, []string{"--stages dev,prod leaves out staging, the stage of edge-staging.", "such as --stages dev,staging,prod"}},
		{[]string{"dev", "stagin", "prod"}, []string{"names stagin, which no cluster in config.yaml has", "leaves out staging"}},
		{[]string{"dev", "staging", "dev", "prod"}, []string{"names dev twice"}},
	} {
		_, err := Build(p, Options{Stages: tc.stages})
		if err == nil {
			t.Errorf("--stages %v was accepted", tc.stages)
			continue
		}
		for _, w := range tc.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("--stages %v: error lacks %q:\n%s", tc.stages, w, err)
			}
		}
	}
	pl, err := Build(p, Options{Stages: []string{"staging", "dev", "prod"}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, st := range pl.Stages {
		got = append(got, st.Name)
	}
	if strings.Join(got, ",") != "staging,dev,prod" {
		t.Errorf("stages = %v, want the order --stages names", got)
	}
}

func TestServicesCatalog2026(t *testing.T) {
	boot, general, err := catalog.Pair("2026.50.2")
	if err != nil {
		t.Fatal(err)
	}
	w, err := catalog.LoadWorkshop()
	if err != nil {
		t.Fatal(err)
	}
	check(t, "services-2026.50.2.txt", RenderServices(boot, general, w))
}

const platformSetup2026 = `apiVersion: kubara.io/v1alpha7
kind: PlatformSetup
metadata:
  name: platform
spec:
  bootstrapCatalog: oci://ghcr.io/kubara-io/catalogs/bootstrap:2026.50.2
  gitops:
    engine: argocd
    selfManaged: enabled
    clusterSecrets:
      provider: auto-rotator
    repo:
      authMode: https
      git:
        configs: {url: https://github.com/example/platform.git, targetRevision: main}
        components: {url: https://github.com/example/platform.git, targetRevision: main}
  hub:
    name: hub
    stage: dev
    dnsName: hub.traefik.me
    catalogs: [oci://ghcr.io/kubara-io/catalogs/general:2026.50.2]
    services: {cert-manager: {status: enabled}, homer-dashboard: {status: enabled}}
  spokes:
    - name: edge
      stage: prod
      dnsName: edge.traefik.me
      catalogs: [oci://ghcr.io/kubara-io/catalogs/general:2026.50.2]
      services: {cert-manager: {status: enabled}}
`

// Kubara v0.19.0 PlatformSetup (kubara.io/v1alpha7) with 2026.50.2 catalogs
// plans cleanly, includes cluster-credential-rotator on the hub, and prints
// kubara generate without --env-file.
func TestPlanPlatformSetupV1Alpha7(t *testing.T) {
	pl, err := Build(writeConfig(t, platformSetup2026), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(pl.Problems) != 0 || len(pl.Notes) != 0 {
		t.Fatalf("problems %v, notes %v", pl.Problems, pl.Notes)
	}
	if pl.Bootstrap.Version != "2026.50.2" || pl.General.Version != "2026.50.2" {
		t.Fatalf("catalogs = bootstrap %s, general %s", pl.Bootstrap.Version, pl.General.Version)
	}
	got := map[string]string{}
	for _, c := range pl.Components {
		var clusters []string
		for _, v := range c.Variants {
			clusters = append(clusters, v.Cluster)
		}
		got[c.Name] = c.Catalog + " " + strings.Join(clusters, ",")
	}
	want := map[string]string{
		"argo-cd":                    "bootstrap 2026.50.2 hub",
		"bootstrap-crds":             "bootstrap 2026.50.2 hub,edge",
		"cluster-credential-rotator": "bootstrap 2026.50.2 hub",
		"cert-manager":               "general 2026.50.2 hub,edge",
		"homer-dashboard":            "general 2026.50.2 hub",
	}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s = %q, want %q", name, got[name], w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("components = %v", got)
	}
	rendered := Render(pl)
	if strings.Contains(rendered, "--env-file") || !strings.Contains(rendered, "--config-file config.yaml generate --helm") {
		t.Errorf("v1alpha7 plan Next should omit --env-file:\n%s", rendered)
	}
	// Non-Argo engine and disabled selfManaged are surfaced as problems.
	bad := strings.Replace(platformSetup2026, "engine: argocd\n    selfManaged: enabled", "engine: flux\n    selfManaged: disabled", 1)
	plBad, err := Build(writeConfig(t, bad), Options{})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(plBad.Problems, "\n")
	for _, w := range []string{`gitops.engine is "flux"`, "hub hub has gitops.selfManaged disabled"} {
		if !strings.Contains(joined, w) {
			t.Errorf("problems lack %q:\n%s", w, joined)
		}
	}
}
