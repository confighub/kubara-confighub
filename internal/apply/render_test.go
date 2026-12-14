package apply

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The fixture is a platform shaped like Kubara's output: a hub whose argo-cd
// values name the services its ApplicationSets deliver, a service whose
// release name differs from its chart directory, and a bootstrap-crds chart
// that holds a CRD and an object kubara bootstrap does not apply.
func TestKubaraRendererRendersTheWayKubaraDelivers(t *testing.T) {
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("helm is not installed")
	}
	out := t.TempDir()
	renders, err := KubaraRenderer("testdata/kubara-render", "hub", out)
	if err != nil {
		t.Fatal(err)
	}
	read := func(chart string) string {
		t.Helper()
		b, err := os.ReadFile(renders[chart])
		if err != nil {
			t.Fatalf("%s: %v", chart, err)
		}
		return string(b)
	}
	web := read("web")
	for _, want := range []string{
		"name: webapp-settings", // the ApplicationSet's release name, not the chart directory
		"namespace: webapp",     // the namespace defaults to the service name
		`replicas: "2"`,         // values.generated.yaml over the chart's values
		"level: last",           // values-*.yaml applies last
		"kind: Widget",          // the CRD bootstrap-crds provides is declared to the chart
	} {
		if !strings.Contains(web, want) {
			t.Errorf("web render lacks %q:\n%s", want, web)
		}
	}
	crds := read("bootstrap-crds")
	if !strings.Contains(crds, "widgets.example.com") || strings.Contains(crds, "not-applied-by-kubara-bootstrap") {
		t.Errorf("bootstrap-crds should hold its CRDs and nothing else:\n%s", crds)
	}
	if !strings.Contains(read("argo-cd"), "name: argocd-cm") {
		t.Errorf("the hub's argo-cd renders with release name argocd")
	}
}

func TestKubaraAppsReadsTheHubApplicationSets(t *testing.T) {
	apps, err := KubaraApps("testdata/kubara-render")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, a := range apps {
		got[a.Path] = a.Name + "@" + a.ReleaseNamespace()
	}
	if got["web"] != "webapp@webapp" || got["argo-cd"] != "argocd@argocd" {
		t.Fatalf("apps = %v", got)
	}
}

func TestKubaraAppsReadsOnlyTheConfiguredHub(t *testing.T) {
	apps, err := KubaraApps("testdata/kubara-render")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range apps {
		if a.Name == "stale-web" {
			t.Fatal("read the ApplicationSets of a directory that is not the configured hub")
		}
	}
}

func TestParseAPIResources(t *testing.T) {
	out := `pods                              po           v1                                true         Pod
bindings                                       v1                                true         Binding
servicemonitors                   smon         monitoring.coreos.com/v1          true         ServiceMonitor
deployments                       deploy       apps/v1                           true         Deployment
`
	got := strings.Join(parseAPIResources(out), ",")
	for _, want := range []string{"v1/Pod", "monitoring.coreos.com/v1", "monitoring.coreos.com/v1/ServiceMonitor", "apps/v1/Deployment", "v1/Binding"} {
		if !strings.Contains(got, want) {
			t.Errorf("parsed APIs lack %s: %s", want, got)
		}
	}
}

// Kubara v0.19.0 PlatformSetup (kubara.io/v1alpha7) and its hub bootstrap
// service cluster-credential-rotator render through the same pipeline.
func TestKubaraRendererHandlesPlatformSetupAndCredentialRotator(t *testing.T) {
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("helm is not installed")
	}
	work := filepath.Join(t.TempDir(), "platform")
	if _, err := copyTree("testdata/kubara-render", work); err != nil {
		t.Fatal(err)
	}
	cfg := `apiVersion: kubara.io/v1alpha7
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
  hub:
    name: hub
    stage: dev
    dnsName: hub.traefik.me
    catalogs: [oci://ghcr.io/kubara-io/catalogs/general:2026.50.2]
    services: {web: {status: enabled}}
  spokes:
    - name: spoke
      stage: prod
      dnsName: spoke.traefik.me
      catalogs: [oci://ghcr.io/kubara-io/catalogs/general:2026.50.2]
      services: {web: {status: enabled}}
`
	if err := os.WriteFile(filepath.Join(work, "config.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	// Add cluster-credential-rotator to the hub's argo-cd ApplicationSets and wrapper charts.
	rotatorChart := filepath.Join(work, "platform-components", "helm", "cluster-credential-rotator")
	if err := os.MkdirAll(filepath.Join(rotatorChart, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rotatorChart, "Chart.yaml"), []byte("apiVersion: v2\nname: cluster-credential-rotator\nversion: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rotatorChart, "templates", "cronjob.yaml"), []byte("apiVersion: batch/v1\nkind: CronJob\nmetadata:\n  name: cluster-credential-rotator\n  namespace: {{ .Release.Namespace }}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	argoValsPath := filepath.Join(work, "platform-configs", "hub", "helm", "argo-cd", "values.generated.yaml")
	argoVals, err := os.ReadFile(argoValsPath)
	if err != nil {
		t.Fatal(err)
	}
	rotatorApp := "\n        cluster-credential-rotator:\n          name: cluster-credential-rotator\n          path: cluster-credential-rotator\n          namespace: kubara-system\n"
	if err := os.WriteFile(argoValsPath, append(argoVals, []byte(rotatorApp)...), 0o644); err != nil {
		t.Fatal(err)
	}

	hubOut := t.TempDir()
	hubRenders, err := KubaraRenderer(work, "hub", hubOut)
	if err != nil {
		t.Fatal(err)
	}
	rotPath, ok := hubRenders["cluster-credential-rotator"]
	if !ok {
		t.Fatalf("hub renders = %v, want cluster-credential-rotator", hubRenders)
	}
	rotBody, err := os.ReadFile(rotPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rotBody), "kind: CronJob") || !strings.Contains(string(rotBody), "namespace: kubara-system") {
		t.Errorf("cluster-credential-rotator render:\n%s", rotBody)
	}

	spokeOut := t.TempDir()
	spokeRenders, err := KubaraRenderer(work, "spoke", spokeOut)
	if err != nil {
		t.Fatal(err)
	}
	if _, hasRotator := spokeRenders["cluster-credential-rotator"]; hasRotator {
		t.Fatalf("spoke should not render hub-only cluster-credential-rotator: %v", spokeRenders)
	}
	if _, hasWeb := spokeRenders["web"]; !hasWeb {
		t.Fatalf("spoke renders lack web: %v", spokeRenders)
	}
}
