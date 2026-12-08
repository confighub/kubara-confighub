package agentmode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMissingCatchesAWriteWithoutOne(t *testing.T) {
	bad := Missing(`cub unit update --space s u f.yaml --quiet
echo "  cub variant demote --change-order b/o && cub release publish s"
cub unit update --space s u --merge-source x \
  --merge-base 2 --quiet
cub unit update --space s u f.yaml --change-desc 'ok' --quiet
cub unit update --space s u --merge-source "$(cub unit get --space g u -o jq=.Unit.UnitID)" \
  --merge-base 2 --change-desc "$desc" --quiet
# cub unit create --space s u
case "$(cub variant create --help 2>&1)" in *x*) ;; esac
run cub variant promote --change-order b/o --target-stage prod --dry-run
cub serviceaccount token create a --description "d" -o jq=.Token
cub serviceaccount key add a --generate k.jwk >/dev/null
cub function set --space s --unit u --change-desc=why set-replicas 2`)
	want := []string{
		"cub unit update --space s u f.yaml --quiet",
		`echo "  cub variant demote --change-order b/o && cub release publish s"`,
		"cub unit update --space s u --merge-source x --merge-base 2 --quiet",
		"cub serviceaccount key add a --generate k.jwk >/dev/null",
	}
	if strings.Join(bad, "\n") != strings.Join(want, "\n") {
		t.Errorf("want\n%s\ngot\n%s", strings.Join(want, "\n"), strings.Join(bad, "\n"))
	}
}

func TestShellReadsOnlyShellBlocks(t *testing.T) {
	md := "Run `cub unit create` to make one.\n\n```bash\ncub unit create --space s u f.yaml\n```\n\n```yaml\ncub unit create: x\n```\n"
	if got := Missing(Shell(md)); len(got) != 1 {
		t.Errorf("want the one command in the bash block, got %q", got)
	}
}

// The scripts committed beside the plugin, and the commands its guides tell a
// person or an agent to run. The golden scripts under examples/cub-kubara are
// what apply, handover and handback write for the two-cluster example; their
// own tests keep them equal to what the plugin writes, and the apply and
// handover packages check freshly written scripts too.
func TestCommittedScriptsAndGuides(t *testing.T) {
	root := "../.."
	scripts, _ := filepath.Glob(filepath.Join(root, "examples/cub-kubara/apply-two-clusters/*.sh"))
	lab, _ := filepath.Glob(filepath.Join(root, "examples/kind-lab/*.sh"))
	scripts = append(scripts, lab...)
	if len(scripts) < 8 {
		t.Fatalf("found only %d scripts: %v", len(scripts), scripts)
	}
	for _, path := range scripts {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range Missing(string(b)) {
			t.Errorf("%s: %s", path, l)
		}
	}
	for _, doc := range []string{"README.md", "docs/user/cub-kubara.md", "examples/kind-lab/README.md"} {
		b, err := os.ReadFile(filepath.Join(root, doc))
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range Missing(Shell(string(b))) {
			t.Errorf("%s: %s", doc, l)
		}
	}
}
