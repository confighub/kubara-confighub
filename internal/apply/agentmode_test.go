package apply

import (
	"os"
	"testing"

	"github.com/confighub/kubara-confighub/internal/agentmode"
)

// Agents run apply.sh: every cub write in it, and every command it prints,
// says why the change is made (ConfigHub v0.11.31 refuses one that does not
// when CONFIGHUB_AGENT is set).
func TestApplyScriptGivesTheDescriptionsAgentsMustGive(t *testing.T) {
	for _, allow := range []bool{true, false} {
		res, err := Write(build(t), Options{Out: t.TempDir(), AllowAuthors: allow, Render: fakeRender})
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(res.Script)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range agentmode.Missing(string(b)) {
			t.Errorf("apply.sh (allow authors %v): %s", allow, l)
		}
	}
}
