package games_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"cybermat/game/gametest"
	"cybermat/games"
)

// TestRenderers records a few CPU rounds of every game and replays them
// through the game's renderer with web/smoke.mjs, which fails if one
// throws or draws at NaN.  It needs Node, and is skipped without it.
func TestRenderers(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node to run the renderers in")
	}
	dir := t.TempDir()
	args := []string{"../web/smoke.mjs"}
	for _, info := range games.All {
		for seed := uint64(1); seed <= 3; seed++ {
			data, err := json.Marshal(gametest.Sample(info, seed, 20))
			if err != nil {
				t.Fatalf("%s seed %d: %v", info.Key, seed, err)
			}
			file := filepath.Join(dir, fmt.Sprintf("%s-%d.json", info.Key, seed))
			if err := os.WriteFile(file, data, 0o644); err != nil {
				t.Fatal(err)
			}
			args = append(args, file)
		}
	}
	out, err := exec.Command(node, args...).CombinedOutput()
	if err != nil {
		t.Errorf("renderers failed: %v\n%s", err, out)
	}
}
