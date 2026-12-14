package initcfg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/confighub/kubara-confighub/internal/platform"
)

func opts(out string) Options {
	return Options{
		Out: out, CatalogVersion: "3.0.0",
		Services:   []string{"cert-manager", "traefik", "homer-dashboard"},
		Clusters:   []ClusterSpec{{Name: "hub-dev", Stage: "dev", Type: "hub"}, {Name: "edge-prod", Stage: "prod", Type: "spoke"}},
		Repository: "https://github.com/example/platform.git", DNSDomain: "traefik.me", Email: "platform@example.com", PluginVersion: "test",
	}
}

func TestWriteProducesAConfigPlanCanRead(t *testing.T) {
	dir := t.TempDir()
	res, err := Write(opts(dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 3 {
		t.Fatalf("files = %v", res.Files)
	}
	if len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0], "homer-dashboard on edge-prod") {
		t.Fatalf("skipped = %v", res.Skipped)
	}
	p, err := platform.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.Config.Version != "v1alpha4" || !strings.HasSuffix(p.Config.BootstrapCatalog, "bootstrap:3.0.0") {
		t.Fatalf("config header = %q %q", p.Config.Version, p.Config.BootstrapCatalog)
	}
	if got := strings.Join(p.Config.Clusters[1].Enabled(), ","); got != "cert-manager,traefik" {
		t.Fatalf("spoke services = %s", got)
	}
	if p.Config.Clusters[0].ArgoCD.SelfManaged != "enabled" || p.Config.Clusters[1].ArgoCD.SelfManaged != "disabled" {
		t.Fatalf("selfManaged hub=%q spoke=%q; the hub's Argo CD delivers to spokes", p.Config.Clusters[0].ArgoCD.SelfManaged, p.Config.Clusters[1].ArgoCD.SelfManaged)
	}
	env, _ := os.ReadFile(filepath.Join(dir, ".env.example"))
	if !strings.Contains(string(env), "ARGOCD_WIZARD_ACCOUNT_PASSWORD=replace-before-use") {
		t.Fatalf(".env.example should hold placeholders only:\n%s", env)
	}
}

func TestWriteRefusesToOverwrite(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(opts(dir)); err == nil || !strings.Contains(err.Error(), "does not overwrite") {
		t.Fatalf("err = %v", err)
	}
}

func TestWriteNeedsExactlyOneHub(t *testing.T) {
	o := opts(t.TempDir())
	o.Clusters[1].Type = "hub"
	if _, err := Write(o); err == nil || !strings.Contains(err.Error(), "exactly one hub") {
		t.Fatalf("err = %v", err)
	}
}

func TestWriteRejectsAnUnknownService(t *testing.T) {
	o := opts(t.TempDir())
	o.Services = []string{"not-a-service"}
	if _, err := Write(o); err == nil || !strings.Contains(err.Error(), "has no service") {
		t.Fatalf("err = %v", err)
	}
}

// The 5.x catalogs: general 5.1.0 pairs with bootstrap 5.0.1, the release
// Kubara made with it, and the config plans without a problem.
func TestWriteCatalog5(t *testing.T) {
	o := opts(t.TempDir())
	o.CatalogVersion = "5.1.0"
	o.Services = []string{"cert-manager", "crossplane"}
	if _, err := Write(o); err != nil {
		t.Fatal(err)
	}
	p, err := platform.Load(o.Out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(p.Config.BootstrapCatalog, "bootstrap:5.0.1") || p.Config.Clusters[0].Catalogs[0] != "oci://ghcr.io/kubara-io/catalogs/general:5.1.0" {
		t.Fatalf("catalogs = %s, %v", p.Config.BootstrapCatalog, p.Config.Clusters[0].Catalogs)
	}
	if v, problems := p.Config.CatalogVersion(); v != "5.1.0" || len(problems) != 0 {
		t.Fatalf("catalog version %s, problems %v", v, problems)
	}
	if got := strings.Join(p.Config.Clusters[1].Enabled(), ","); got != "cert-manager,crossplane" {
		t.Fatalf("spoke services = %s", got)
	}
}

// Kubara v0.19.0+ (CalVer 2026.x catalogs): writes a validated PlatformSetup
// resource (kubara.io/v1alpha7) with top-level spec.gitops, spec.hub and
// spec.spokes, and GITOPS_* bootstrap credentials in .env.example.
func TestWritePlatformSetup2026(t *testing.T) {
	o := opts(t.TempDir())
	o.CatalogVersion = "2026.50.2"
	res, err := Write(o)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0], "homer-dashboard on edge-prod") {
		t.Fatalf("skipped = %v", res.Skipped)
	}
	rawCfg, err := os.ReadFile(filepath.Join(o.Out, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(rawCfg)
	for _, want := range []string{
		"apiVersion: kubara.io/v1alpha7",
		"kind: PlatformSetup",
		"bootstrapCatalog: oci://ghcr.io/kubara-io/catalogs/bootstrap:2026.50.2",
		"engine: argocd",
		"selfManaged: enabled",
		"authMode: https",
		"provider: auto-rotator",
		"hub:",
		"spokes:",
		"className: traefik",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("PlatformSetup config.yaml lacks %q:\n%s", want, s)
		}
	}
	// RejectUnknown in Kubara v0.19.0 refuses legacy top-level or per-cluster keys.
	for _, bad := range []string{"\nclusters:", "\n    type:", "\n  type: hub", "ingressClassName:", "argocd:"} {
		if strings.Contains(s, bad) {
			t.Errorf("PlatformSetup config.yaml still contains legacy field %q:\n%s", bad, s)
		}
	}
	p, err := platform.Load(o.Out)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Config.IsPlatformSetup() || p.Config.Version != "v1alpha7" {
		t.Fatalf("loaded header = apiVersion %q kind %q version %q", p.Config.APIVersion, p.Config.Kind, p.Config.Version)
	}
	if len(p.Config.Clusters) != 2 || p.Config.Clusters[0].Type != "hub" || p.Config.Clusters[1].Type != "spoke" {
		t.Fatalf("clusters = %+v", p.Config.Clusters)
	}
	if got := strings.Join(p.Config.Clusters[1].Enabled(), ","); got != "cert-manager,traefik" {
		t.Fatalf("spoke services = %s", got)
	}
	env, _ := os.ReadFile(filepath.Join(o.Out, ".env.example"))
	for _, want := range []string{"ARGOCD_PASSWORD=", "GITOPS_USERNAME=", "GITOPS_PASSWORD="} {
		if !strings.Contains(string(env), want) {
			t.Errorf(".env.example lacks %q:\n%s", want, env)
		}
	}
	for _, bad := range []string{"PROJECT_NAME=", "ARGOCD_WIZARD_ACCOUNT_PASSWORD=", "ARGOCD_GIT_PAT_OR_PASSWORD="} {
		if strings.Contains(string(env), bad) {
			t.Errorf(".env.example still has legacy %q:\n%s", bad, env)
		}
	}

	// SSH repository URLs set authMode: ssh.
	oSSH := opts(t.TempDir())
	oSSH.CatalogVersion = "2026.50.2"
	oSSH.Repository = "git@github.com:example/platform.git"
	if _, err := Write(oSSH); err != nil {
		t.Fatal(err)
	}
	sshCfg, _ := os.ReadFile(filepath.Join(oSSH.Out, "config.yaml"))
	if !strings.Contains(string(sshCfg), "authMode: ssh") {
		t.Errorf("SSH repo did not set authMode: ssh:\n%s", sshCfg)
	}
}

func TestWriteWritesAGitIgnore(t *testing.T) {
	dir := t.TempDir()
	res, err := Write(opts(dir))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range GitIgnoreLines {
		if !strings.Contains(string(b), "\n"+l+"\n") {
			t.Errorf(".gitignore lacks %s:\n%s", l, b)
		}
	}
	if !strings.HasPrefix(res.GitIgnore, "wrote ") {
		t.Errorf("GitIgnore = %q", res.GitIgnore)
	}
}

// An existing .gitignore keeps every line it has, and gains only the lines it
// lacks.
func TestWriteAddsToAnExistingGitIgnore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".gitignore")
	if err := os.WriteFile(path, []byte("# mine\n.env\n.local/"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Write(opts(dir))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	want := "# mine\n.env\n.local/\n# Added by cub kubara init\n**/charts/\n**/Chart.lock\n**/*.tgz\n"
	if string(b) != want {
		t.Errorf(".gitignore:\n%s\nwant:\n%s", b, want)
	}
	if res.GitIgnore != "added **/charts/, **/Chart.lock, **/*.tgz to "+path {
		t.Errorf("GitIgnore = %q", res.GitIgnore)
	}
}

func TestWriteLeavesACompleteGitIgnore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".gitignore")
	mine := "**/*.tgz\n**/Chart.lock\n**/charts/\n.env\n"
	if err := os.WriteFile(path, []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Write(opts(dir))
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != mine {
		t.Errorf(".gitignore changed:\n%s", b)
	}
	if !strings.HasPrefix(res.GitIgnore, "left ") {
		t.Errorf("GitIgnore = %q", res.GitIgnore)
	}
}
