package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const platformSetupV1Alpha7 = `apiVersion: kubara.io/v1alpha7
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
        configs:
          url: https://github.com/example/platform.git
          targetRevision: main
        components:
          url: https://github.com/example/platform.git
          targetRevision: main
  hub:
    name: hub-dev
    stage: dev
    dnsName: hub-dev.traefik.me
    catalogs:
      - oci://ghcr.io/kubara-io/catalogs/general:2026.50.2
    services:
      cert-manager: {status: enabled}
      homer-dashboard: {status: enabled}
  spokes:
    - name: edge-prod
      stage: prod
      dnsName: edge-prod.traefik.me
      catalogs:
        - oci://ghcr.io/kubara-io/catalogs/general:2026.50.2
      services:
        cert-manager: {status: enabled}
        traefik: {status: disabled}
`

func writeFile(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLoadPlatformSetupV1Alpha7(t *testing.T) {
	p, err := Load(writeFile(t, platformSetupV1Alpha7))
	if err != nil {
		t.Fatal(err)
	}
	if !p.Config.IsPlatformSetup() {
		t.Fatalf("expected IsPlatformSetup() = true, got apiVersion=%q kind=%q", p.Config.APIVersion, p.Config.Kind)
	}
	if p.Config.Version != "v1alpha7" {
		t.Fatalf("version = %q, want v1alpha7", p.Config.Version)
	}
	if p.Config.BootstrapCatalog != "oci://ghcr.io/kubara-io/catalogs/bootstrap:2026.50.2" {
		t.Fatalf("bootstrapCatalog = %q", p.Config.BootstrapCatalog)
	}
	if p.Config.GitOps == nil || p.Config.GitOps.Engine != "argocd" || p.Config.GitOps.ClusterSecrets.Provider != "auto-rotator" {
		t.Fatalf("gitops = %+v", p.Config.GitOps)
	}
	if len(p.Config.Clusters) != 2 {
		t.Fatalf("clusters = %d, want 2", len(p.Config.Clusters))
	}
	hub, spoke := p.Config.Clusters[0], p.Config.Clusters[1]
	if hub.Name != "hub-dev" || hub.Type != "hub" || hub.Stage != "dev" || hub.ArgoCD.SelfManaged != "enabled" {
		t.Fatalf("hub = %+v", hub)
	}
	if spoke.Name != "edge-prod" || spoke.Type != "spoke" || spoke.Stage != "prod" || spoke.ArgoCD.SelfManaged != "disabled" {
		t.Fatalf("spoke = %+v", spoke)
	}
	if got := strings.Join(hub.Enabled(), ","); got != "cert-manager,homer-dashboard" {
		t.Fatalf("hub enabled = %s", got)
	}
	if got := strings.Join(spoke.Enabled(), ","); got != "cert-manager" {
		t.Fatalf("spoke enabled = %s", got)
	}
	if v, problems := p.Config.CatalogVersion(); v != "2026.50.2" || len(problems) != 0 {
		t.Fatalf("catalog version = %q, problems = %v", v, problems)
	}
}

func TestLoadPlatformSetupHubOnlyWithDisabledSelfManaged(t *testing.T) {
	cfg := `apiVersion: kubara.io/v1alpha7
kind: PlatformSetup
metadata:
  name: platform
spec:
  bootstrapCatalog: oci://ghcr.io/kubara-io/catalogs/bootstrap:2026.50.2
  gitops:
    engine: argocd
    selfManaged: disabled
  hub:
    name: solo
    stage: dev
    catalogs: [oci://ghcr.io/kubara-io/catalogs/general:2026.50.2]
    services: {traefik: {status: enabled}}
`
	p, err := Load(writeFile(t, cfg))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Config.Clusters) != 1 || p.Config.Clusters[0].Type != "hub" || p.Config.Clusters[0].ArgoCD.SelfManaged != "disabled" {
		t.Fatalf("clusters = %+v", p.Config.Clusters)
	}
}

func TestLoadRejectsEmptyPlatformSetup(t *testing.T) {
	cfg := `apiVersion: kubara.io/v1alpha7
kind: PlatformSetup
metadata:
  name: empty
spec: {}
`
	if _, err := Load(writeFile(t, cfg)); err == nil || !strings.Contains(err.Error(), "names no clusters") {
		t.Fatalf("err = %v, want names no clusters", err)
	}
}
