package memory

import (
	"os"
	"testing"
	"time"
)

func TestZZCompare(t *testing.T) {
	teach, _ := os.ReadFile("/tmp/texts/teach.txt")
	held, _ := os.ReadFile("/tmp/texts/held.txt")
	start := time.Now()
	said, _, err := Run(t.Context(), teach, held, []Shaper{Shapers[0], Shapers[1], Shapers[3]}, Plan{Guessed: 1000, Judged: 300, Checked: 50, Window: 256, Texts: 1500}, 6, nil)
	t.Logf("%v\n%s\n%v", err, said, time.Since(start))
}
