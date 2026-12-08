package handover

import (
	"os"
	"testing"

	"github.com/confighub/kubara-confighub/internal/agentmode"
	"github.com/confighub/kubara-confighub/internal/plan"
	"github.com/confighub/kubara-confighub/internal/platform"
)

// Agents run handover.sh and handback.sh: every cub write in them, and every
// command they print for someone else to run, says why it is made (ConfigHub
// v0.11.31 refuses one that does not when CONFIGHUB_AGENT is set). The
// platform is the two-cluster example under examples/cub-kubara.
func TestScriptsGiveTheDescriptionsAgentsMustGive(t *testing.T) {
	p, err := platform.Load("../apply/testdata/platform")
	if err != nil {
		t.Fatal(err)
	}
	pl, err := plan.Build(p, plan.Options{Prefix: "kx"})
	if err != nil {
		t.Fatal(err)
	}
	hubRender := func(_, _ string) ([]byte, error) { return fixture(t), nil }
	scripts := map[string]string{}
	for name, o := range map[string]Options{
		"handover.sh":                          {},
		"handover.sh --approve-stages dev":     {ApproveStages: []string{"dev"}},
		"handover.sh, a ConfigHub of your own": {Gateway: "http://host.docker.internal:5000", ConfigHubURL: "http://host.docker.internal:9090"},
	} {
		o.Out, o.Render = t.TempDir(), hubRender
		res, err := Write(pl, o)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(res.Script)
		if err != nil {
			t.Fatal(err)
		}
		scripts[name] = string(b)
	}
	res, err := WriteHandback(pl, HandbackOptions{Out: t.TempDir(), Render: func(_, cluster string) (map[string][]byte, error) {
		r := map[string][]byte{}
		for _, chart := range []string{"bootstrap-crds", "homer-dashboard", "traefik"} {
			r[chart] = []byte("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: " + chart + "\n  namespace: " + chart + "\n")
		}
		if cluster == "hub" {
			r["argo-cd"] = fixture(t)
		}
		return r, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(res.Script)
	if err != nil {
		t.Fatal(err)
	}
	scripts["handback.sh"] = string(b)
	for name, s := range scripts {
		for _, l := range agentmode.Missing(s) {
			t.Errorf("%s: %s", name, l)
		}
	}
}
