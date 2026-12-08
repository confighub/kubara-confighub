package handover

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/confighub/kubara-confighub/internal/plan"
	"github.com/confighub/kubara-confighub/internal/platform"
)

var update = flag.Bool("update", false, "rewrite the golden files under examples/cub-kubara")

const golden = "../../examples/cub-kubara/apply-two-clusters"

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/argo-cd.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

var charts = map[string]bool{"argo-cd": true, "cert-manager": true, "traefik": true}

func TestRouteKeepsKubarasShapeAndPointsAtConfigHub(t *testing.T) {
	in := fixture(t)
	out, routed, err := RouteApplicationSets(in, charts, "kx", DefaultGateway)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range routed.Routes {
		got[r.ApplicationSet] = r.RepoURL
	}
	want := map[string]string{
		"argocd":       "oci://oci.hub.confighub.com/space/kx-argo-cd-{{name}}",
		"cert-manager": "oci://oci.hub.confighub.com/space/kx-cert-manager-{{name}}",
		"traefik":      "oci://oci.hub.confighub.com/space/kx-traefik-{{name}}",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("route %s = %q, want %q", k, got[k], v)
		}
	}
	if len(routed.Routes) != 3 || len(routed.OnGit) != 14 {
		t.Fatalf("routes=%d onGit=%d %v", len(routed.Routes), len(routed.OnGit), routed.OnGit)
	}
	two, err := Only(out, "argocd,traefik,hx-dev-dev")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(two), "kind: ApplicationSet"); n != 2 || !strings.HasPrefix(string(two), "apiVersion: argoproj.io/v1alpha1\nkind: AppProject") {
		t.Errorf("Only(argocd,traefik,hx-dev-dev) gave %d ApplicationSets, or not the AppProject first:\n%s", n, two)
	}
	if _, err := Only(out, "traefik,nope"); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("Only with a missing name: err = %v", err)
	}
	doc, err := Only(out, "traefik")
	if err != nil {
		t.Fatal(err)
	}
	s := string(doc)
	for _, w := range []string{
		"repoURL: oci://oci.hub.confighub.com/space/kx-traefik-{{name}}",
		"targetRevision: latest",
		"- /data\n",
		"- /stringData\n",
		"preserveResourcesOnDeletion: false", // Kubara's settings stay
		"prune: true",
		"- RespectIgnoreDifferences=true",
		"name: '{{name}}'",
	} {
		if !strings.Contains(s, w) {
			t.Errorf("routed traefik lacks %q:\n%s", w, s)
		}
	}
	if strings.Contains(s, "sources:") || strings.Contains(s, "github.com/example/platform") {
		t.Fatalf("routed traefik still reads Git:\n%s", s)
	}
}

// Every document that is not a routed ApplicationSet, or the AppProject they
// use, keeps its exact bytes, including argocd-cm, whose block scalars a YAML
// round trip rewrites.
func TestRouteChangesNothingElse(t *testing.T) {
	in := fixture(t)
	out, routed, err := RouteApplicationSets(in, charts, "kx", DefaultGateway)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(routed.Used, ",") != "hx-dev-dev" || strings.Join(routed.Projects, ",") != "hx-dev-dev" {
		t.Fatalf("used=%v projects=%v", routed.Used, routed.Projects)
	}
	// Kubara's AppProject lists no sources: its Git is a project-scoped
	// repository. It gains a list holding only the gateway.
	project, err := Only(out, "hx-dev-dev")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(project), "sourceRepos:\n    - oci://oci.hub.confighub.com/space/kx-*\n") {
		t.Errorf("the AppProject does not permit the gateway:\n%s", project)
	}
	inDocs, outDocs := docSeparator.Split(string(in), -1), docSeparator.Split(string(out), -1)
	if len(inDocs) != len(outDocs) {
		t.Fatalf("documents %d -> %d", len(inDocs), len(outDocs))
	}
	routedName := regexp.MustCompile(`(?m)^kind: (ApplicationSet\nmetadata:\n  name: (argocd|cert-manager|traefik)|AppProject\nmetadata:\n  name: hx-dev-dev)\n`)
	for i := range inDocs {
		if routedName.MatchString(inDocs[i]) {
			continue
		}
		if inDocs[i] != outDocs[i] {
			t.Fatalf("document %d changed:\n%s", i, outDocs[i][:200])
		}
	}
}

func TestRouteTwiceChangesNothing(t *testing.T) {
	once, _, err := RouteApplicationSets(fixture(t), charts, "kx", DefaultGateway)
	if err != nil {
		t.Fatal(err)
	}
	twice, routed, err := RouteApplicationSets(once, charts, "kx", DefaultGateway)
	if err != nil {
		t.Fatal(err)
	}
	if string(once) != string(twice) {
		t.Fatal("a second route changed the render")
	}
	if len(routed.Routes) != 3 {
		t.Fatalf("an already routed render should still report its routes: %v", routed.Routes)
	}
}

func TestProjectThatListsSourcesGainsTheGateway(t *testing.T) {
	in := `apiVersion: argoproj.io/v1alpha1
kind: AppProject
metadata:
  name: platform
spec:
  sourceRepos:
    - https://github.com/example/platform.git
---
apiVersion: argoproj.io/v1alpha1
kind: ApplicationSet
metadata:
  name: traefik
spec:
  template:
    spec:
      project: platform
      sources:
        - repoURL: https://github.com/example/platform.git
          path: platform-components/helm/traefik
`
	out, routed, err := RouteApplicationSets([]byte(in), charts, "kx", DefaultGateway)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(routed.Projects, ",") != "platform" || !strings.Contains(string(out), "- oci://oci.hub.confighub.com/space/kx-*") {
		t.Fatalf("projects=%v\n%s", routed.Projects, out)
	}
}

func TestWouldPrune(t *testing.T) {
	app := `{"spec":{"destination":{"namespace":"traefik"}},"status":{"resources":[
	  {"group":"apps","kind":"Deployment","namespace":"traefik","name":"traefik"},
	  {"kind":"Secret","namespace":"traefik","name":"traefik-admin"},
	  {"group":"apiextensions.k8s.io","kind":"CustomResourceDefinition","name":"ingressroutes.traefik.io"},
	  {"kind":"ConfigMap","namespace":"traefik","name":"gone"}]}}`
	release := `apiVersion: apps/v1
kind: Deployment
metadata:
  name: traefik
---
apiVersion: v1
kind: Secret
metadata:
  name: traefik-admin
  namespace: traefik
data:
  password: ""
---
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: ingressroutes.traefik.io
`
	gone, err := WouldPrune([]byte(app), []byte(release))
	if err != nil {
		t.Fatal(err)
	}
	if len(gone) != 1 || gone[0].String() != "ConfigMap traefik/gone" {
		t.Fatalf("would prune %v", gone)
	}
}

func TestWriteHandoverScript(t *testing.T) {
	p, err := platform.Load("../apply/testdata/platform")
	if err != nil {
		t.Fatal(err)
	}
	pl, err := plan.Build(p, plan.Options{Prefix: "kx"})
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	res, err := Write(pl, Options{Out: out, Render: func(_, cluster string) ([]byte, error) {
		if cluster != "hub" {
			t.Fatalf("rendered %s; handover reads only the hub's argo-cd", cluster)
		}
		return fixture(t), nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(res.WithKubara, ",") != "bootstrap-crds" {
		t.Fatalf("with Kubara = %v", res.WithKubara)
	}
	b, err := os.ReadFile(res.Script)
	if err != nil {
		t.Fatal(err)
	}
	script := string(b)
	// argo-cd is released last, so the hub switches only once every release it reads exists.
	if strings.LastIndex(script, "publish kx-traefik-edge") > strings.Index(script, "publish kx-argo-cd-hub") {
		t.Fatal("argo-cd must be released after every other component")
	}
	if strings.Contains(script, "kx-bootstrap-crds") {
		t.Fatal("no ApplicationSet delivers bootstrap-crds, so handover must leave it alone")
	}
	check(t, "handover.sh", script)
	// The hub reports live status only once it reads ConfigHub: k8sbot is the last step.
	if strings.Index(script, "k apply -f k8sbot.yaml") < strings.Index(script, "drop_git_sources\n") {
		t.Fatal("k8sbot must be installed after the hub reads ConfigHub")
	}
	// ConfigHub v0.10 took the Target off Units: a Unit is released to its
	// Space's release Target, and cub unit set-target is gone.
	if strings.Contains(script, "set-target") || !strings.Contains(script, "cub space update --patch kx-traefik-edge --release-target kx-targets/edge --quiet") {
		t.Error("each variant Space, not each Unit, names the Target it releases to")
	}
	// A hub an earlier version handed over runs argobot, k8sbot's old name: it
	// leaves the hub before k8sbot starts, and its Channel and service account
	// go once k8sbot reports.
	removeOld := strings.Index(script, "k delete namespace argobot")
	start := strings.Index(script, "k apply -f k8sbot.yaml")
	reported := strings.Index(script, "k8sbot has not reported every Application")
	dropOld := strings.Index(script, "cub serviceaccount delete kx-argobot --quiet")
	if removeOld < 0 || start < removeOld || reported < start || dropOld < reported ||
		!strings.Contains(script, "k -n argocd delete role,rolebinding argobot --ignore-not-found") ||
		!strings.Contains(script, "cub channel delete kx-targets/argobot --quiet") {
		t.Error("handover.sh removes argobot from the hub, installs k8sbot, and once k8sbot reports, drops argobot's Channel and account")
	}
	// From ConfigHub v0.11.26 a Space gets an empty release when step 2 gives
	// it a release Target. Only a release that bundles a Unit counts, and the
	// hub is not switched while any variant has only the empty one: Argo CD
	// would delete everything Git deployed.
	if !strings.Contains(script, `select(.Release.Published and (.Release.UnitCount // 0) > 0)`) {
		t.Error("released must not count the empty release a Space gets with its release Target")
	}
	guard := strings.Index(script, `released "$space" || { echo "$space has no release that holds its Unit yet`)
	if guard < 0 || guard > strings.Index(script, "would_prune edge-traefik") || guard < strings.Index(script, `step "5/6`) {
		t.Error("step 5 checks that every variant has a release holding its Unit before it changes the hub")
	}
	if !strings.Contains(script, `select(.LiveStatus.Reporter == "k8sbot"`) {
		t.Error("handover.sh waits for a status k8sbot wrote, not one an earlier bot left")
	}
	// Two service accounts and no worker: Argo CD pulls with a token of one
	// that can only read, and k8sbot records live status with a key of the
	// other, which alone holds EditChildren. Each credential is kept while
	// ConfigHub still lists it, and replaced when it does not.
	for _, w := range []string{
		"cub serviceaccount create kx-delivery --allow-exists --quiet",
		"cub serviceaccount create kx-k8sbot --allow-exists --quiet",
		"--permission View:serviceaccount:kx-delivery --permission ViewChildren:serviceaccount:kx-delivery",
		"--permission View:serviceaccount:kx-k8sbot --permission ViewChildren:serviceaccount:kx-k8sbot --permission EditChildren:serviceaccount:kx-k8sbot",
		`cub serviceaccount token create kx-delivery --description 'Argo CD on Kubara'\''s hub, kx' -o json) || { no_impersonate kx-delivery; exit 1; }`,
		`--from-literal=username=token --from-file=password=<(printf '%s' "$token")`,
		`k annotate --local -f - confighub.com/token-jti="$jti"`,
		`cub serviceaccount token revoke kx-delivery "$old"`,
		"--permission Claim:serviceaccount:kx-k8sbot",
		`cub serviceaccount key list kx-k8sbot -o json | jq -e --arg k "$kid" 'any(.[].UserKey; .Kid == $k)'`,
		`cub serviceaccount key add kx-k8sbot --generate "$key_dir/k8sbot.jwk"`,
		`cub serviceaccount key delete kx-k8sbot "$old"`,
		`cub release list --space "$1" --where "Published = true"`,
		`this script needs v0.9.0 or later`,
	} {
		if !strings.Contains(script, w) {
			t.Errorf("handover.sh lacks %q", w)
		}
	}
	// Credential Secrets are written with create or replace: kubectl apply
	// would keep a copy of the token or key in last-applied-configuration.
	for _, w := range []string{
		`k annotate --local -f - confighub.com/token-jti="$jti" -o yaml | write_secret argocd confighub-kx-targets`,
		"--dry-run=client -o yaml | write_secret k8sbot k8sbot-secrets",
	} {
		if !strings.Contains(script, w) {
			t.Errorf("handover.sh lacks %q", w)
		}
	}
	for _, l := range strings.Split(script, "\n") {
		if strings.Contains(l, "secret") && strings.Contains(l, "k apply -f -") {
			t.Errorf("handover.sh applies a Secret: %s", l)
		}
	}
	for _, bad := range []string{"confighub.com/live-status", "cub worker", "bot_user", "EditChildren:serviceaccount:kx-delivery"} {
		if strings.Contains(script, bad) {
			t.Errorf("handover.sh still has %q", bad)
		}
	}
	manifest, err := os.ReadFile(filepath.Join(out, "k8sbot.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "k8sbot.yaml", string(manifest))
}

func TestK8sbotHasOnlyWhatItNeeds(t *testing.T) {
	m := k8sbotManifest("kx-targets")
	for _, w := range []string{
		"image: " + K8sbotImage,
		`resources: ["applications"]`,
		`verbs: ["get", "list", "watch", "patch"]`,
		"name: k8sbot-secrets",
		"key: CONFIGHUB_AUTH_PRIVATE_KEY",
		"value: kx-targets/k8sbot",
		"value: argocd\n",
		"namespace: k8sbot",
	} {
		if !strings.Contains(m, w) {
			t.Errorf("k8sbot.yaml lacks %q", w)
		}
	}
	// Kubara's Argo CD namespace holds repository credentials; k8sbot must
	// not be able to read them, nor anything outside Applications.
	for _, bad := range []string{`"secrets"`, "- secrets", `"*"`, "ClusterRole", "CONFIGHUB_WORKER", "ARGO_SYNC_MODE", "CONFIGHUB_SUBSCRIPTION_NAME"} {
		if strings.Contains(m, bad) {
			t.Errorf("k8sbot.yaml grants or holds %q", bad)
		}
	}
}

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
		t.Fatalf("%s: %v (run go test ./internal/handover -update)", path, err)
	}
	if string(want) != got {
		t.Fatalf("%s differs from the output; rerun with -update after reviewing:\n%s", path, got)
	}
}

func TestParseGateway(t *testing.T) {
	for in, want := range map[string]Gateway{
		"":                                 {Host: DefaultGateway},
		"oci.hub.confighub.com":            {Host: "oci.hub.confighub.com"},
		"https://oci.example.com/":         {Host: "oci.example.com"},
		"oci://oci.example.com":            {Host: "oci.example.com"},
		"http://host.docker.internal:5000": {Host: "host.docker.internal:5000", PlainHTTP: true},
		"localhost:5000":                   {Host: "localhost:5000"},
	} {
		got, err := ParseGateway(in)
		if err != nil || got != want {
			t.Errorf("ParseGateway(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"ftp://host", "http://", "http://host/space/x", "host?x=1"} {
		if g, err := ParseGateway(bad); err == nil {
			t.Errorf("ParseGateway(%q) = %+v; want an error", bad, g)
		}
	}
}

func TestWriteHandoverScriptForAPlainHTTPGateway(t *testing.T) {
	p, err := platform.Load("../apply/testdata/platform")
	if err != nil {
		t.Fatal(err)
	}
	pl, err := plan.Build(p, plan.Options{Prefix: "kx"})
	if err != nil {
		t.Fatal(err)
	}
	write := func(o Options) string {
		t.Helper()
		o.Out = t.TempDir()
		o.Render = func(_, _ string) ([]byte, error) { return fixture(t), nil }
		res, err := Write(pl, o)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(res.Script)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	script := write(Options{Gateway: "http://host.docker.internal:5000", ConfigHubURL: "http://host.docker.internal:9090"})
	for _, w := range []string{
		// Argo CD's repoURLs and the credential name the host; the credential says plain HTTP.
		"#   argocd                   oci://host.docker.internal:5000/space/kx-argo-cd-{{name}}",
		"--from-literal=url=oci://host.docker.internal:5000/space/kx- \\\n  --from-literal=insecureOCIForceHttp=true \\\n",
		"--gateway host.docker.internal:5000 ",
		"case \"$(reads \"$app\")\" in oci://host.docker.internal:5000/*)",
		// k8sbot reaches ConfigHub at the address the hub knows it by.
		"--from-literal=CONFIGHUB_URL='http://host.docker.internal:9090' \\\n",
	} {
		if !strings.Contains(script, w) {
			t.Errorf("handover.sh lacks %q", w)
		}
	}
	for _, bad := range []string{"oci://http://", "oci.hub.confighub.com", "cub context get"} {
		if strings.Contains(script, bad) {
			t.Errorf("handover.sh has %q", bad)
		}
	}
	// ConfigHub's own gateway serves TLS: no insecure credential, and k8sbot uses cub's context.
	def := write(Options{})
	if strings.Contains(def, "insecureOCIForceHttp") || !strings.Contains(def, "cub context get -o jq=.coordinate.serverURL") {
		t.Error("the default handover.sh must use TLS and cub's current context")
	}
	if _, err := Write(pl, Options{Out: t.TempDir(), Gateway: "ftp://x", Render: func(_, _ string) ([]byte, error) { return fixture(t), nil }}); err == nil {
		t.Error("handover took an ftp:// gateway")
	}
}
