package games

import (
	"slices"
	"strings"
	"testing"

	"cybermat/game"
)

// checkWithout skips the given keys from a list of games with the keys in
// list, and checks the keys left, or that it failed if want is nil.
func checkWithout(t *testing.T, name string, list, skip, want []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		var infos []game.Info
		for _, k := range list {
			infos = append(infos, game.Info{Key: k})
		}
		got, err := Without(infos, skip)
		if want == nil {
			if err == nil {
				t.Errorf("skipping %v from %v: no error", skip, list)
			}
			return
		}
		var keys []string
		for _, g := range got {
			keys = append(keys, g.Key)
		}
		if err != nil || !slices.Equal(keys, want) {
			t.Errorf("skipping %v from %v: %v, %v; want %v", skip, list, keys, err, want)
		}
	})
}

func TestWithout(t *testing.T) {
	abc := strings.Fields("a b c")
	checkWithout(t, "nothing", abc, nil, abc)
	checkWithout(t, "one", abc, []string{"b"}, []string{"a", "c"})
	checkWithout(t, "all", abc, abc, []string{})
	checkWithout(t, "unknown key", abc, []string{"d"}, nil)
	checkWithout(t, "the same twice", abc, []string{"a", "a"}, nil)
}
