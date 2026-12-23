package store

import (
	"maps"
	"testing"

	"github.com/spf13/afero"
)

func TestShortcutsAreKeptInTheShapeTheWindowWrites(t *testing.T) {
	for _, c := range []struct {
		name string
		keys map[string]string
		ok   bool
	}{
		{"a letter", map[string]string{"next": "n"}, true},
		{"the space bar, which is no shortcut", map[string]string{"done": "space"}, false},
		{"shift and a letter", map[string]string{"redo": "shift+y"}, true},
		{"cmd, shift and a letter", map[string]string{"search": "cmd+shift+f"}, true},
		{"a slash", map[string]string{"search": "/"}, true},
		{"a German letter", map[string]string{"note": "ö"}, true},
		{"none, its key gone to another", map[string]string{"next": "", "reject": "j"}, true},
		{"an act in two words", map[string]string{"takeIn": "i"}, true},
		{"nothing chosen", map[string]string{}, true},
		{"an act with a capital first", map[string]string{"Next": "n"}, false},
		{"an act with a dash", map[string]string{"take-in": "i"}, false},
		{"no act", map[string]string{"": "n"}, false},
		{"a capital letter, which the window writes as shift", map[string]string{"next": "N"}, false},
		{"two characters", map[string]string{"next": "nn"}, false},
		{"shift before cmd", map[string]string{"next": "shift+cmd+n"}, false},
		{"option, which the window never writes", map[string]string{"next": "alt+n"}, false},
		{"a space as a character", map[string]string{"done": " "}, false},
		{"cmd and nothing", map[string]string{"next": "cmd+"}, false},
		{"one key for two acts", map[string]string{"next": "x", "reject": "x"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := &Data{Shortcuts: map[string]string{"preview": "o"}}
			err := d.SetShortcuts(c.keys)
			if (err == nil) != c.ok {
				t.Fatalf("SetShortcuts(%v) = %v, want ok %v", c.keys, err, c.ok)
			}
			want := c.keys
			if !c.ok {
				want = map[string]string{"preview": "o"}
			}
			if got := d.ShortcutsChosen(); !maps.Equal(got, want) {
				t.Fatalf("kept %v, want %v", got, want)
			}
		})
	}
}

func TestTooManyShortcutsAreRefused(t *testing.T) {
	keys := map[string]string{}
	for i := range MaxShortcuts + 1 {
		keys["act"+string(rune('a'+i/26))+string(rune('a'+i%26))] = ""
	}
	if err := (&Data{}).SetShortcuts(keys); err == nil {
		t.Fatalf("%d shortcuts were kept", len(keys))
	}
}

// The shortcuts are in the file, so they are there after a restart.
func TestShortcutsAreReadAgainAsTheyWereWritten(t *testing.T) {
	s, files, c := open(t)
	if err := s.Update(func(d *Data) error { return d.SetShortcuts(map[string]string{"next": "n", "reject": ""}) }); err != nil {
		t.Fatal(err)
	}
	again := reopened(t, files, c)
	var got map[string]string
	again.Read(func(d *Data) { got = d.ShortcutsChosen() })
	if want := map[string]string{"next": "n", "reject": ""}; !maps.Equal(got, want) {
		t.Fatalf("after opening the folder again the shortcuts are %v, want %v", got, want)
	}
}

// A file changed by hand, or by another build, gives no act anything but
// a key and no key to two acts once it is read.
func TestShortcutsReadFromAFileChangedByHand(t *testing.T) {
	_, files, c := open(t)
	file := `{"version": 1, "shortcuts": {"next": "j", "reject": "j", "Bad": "o", "draft": "Return", "edit": "", "note": "cmd+o"}}`
	if err := afero.WriteFile(files, "/app/ethertimes.json", []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	s := reopened(t, files, c)
	var got map[string]string
	s.Read(func(d *Data) { got = d.ShortcutsChosen() })
	if want := map[string]string{"next": "j", "edit": "", "note": "cmd+o"}; !maps.Equal(got, want) {
		t.Fatalf("the shortcuts read are %v, want %v", got, want)
	}
}
