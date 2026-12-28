package main

import (
	"crypto/x509"
	"slices"
	"strings"
	"testing"
	"time"
)

// A publish says in its log that the certificate it signed with ends
// soon, from sixty days before, and says nothing until then, since a
// warning in every publish for years is one nobody reads.
//
// On the real disk: rcodesign's stand-in writes the files it signs.
func TestAPublishWarnsBeforeItsCertificateEnds(t *testing.T) {
	chain := newTeamChain(t, "TEAM123456")
	for _, c := range []struct {
		name string
		at   time.Time
		want string
	}{
		{"61 days before", leafEnds.AddDate(0, 0, -61), ""},
		{"45 days before", leafEnds.AddDate(0, 0, -45), "::warning::The Developer ID certificate that signs every build ends on 1 January 2036, 45 days from now. " +
			"From then on no build is published. How to make a new one is in docs/UPDATES.md, The Developer ID.\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var log strings.Builder
			d := signerOf(&fakeRcodesign{flags: flagRuntime, microphone: true, certs: [][]byte{chain.leaf.Raw, chain.between.Raw}})
			d.team, d.at, d.log = "TEAM123456", c.at, &log
			d.roots = x509.NewCertPool()
			d.roots.AddCert(chain.root)
			if err := d.signApp(bundle(t)); err != nil {
				t.Fatal(err)
			}
			if log.String() != c.want {
				t.Errorf("the publish said %q, want %q", log.String(), c.want)
			}
		})
	}
}

// The weekly check reads the day from main's published build and keeps
// one issue: none while the end is far, opened from sixty days before,
// written again each week, after the end too, and closed once main has a
// build signed with a new certificate.
func TestTheWeeklyCheckKeepsAnIssueOfACertificateThatEnds(t *testing.T) {
	t.Parallel()
	chain := newTeamChain(t, "TEAM123456")
	rel := newServedRelease(t)
	rel.build("main",
		rel.part(appName+"/Contents/Info.plist", []byte("<plist/>")),
		rel.part(appName+"/Contents/MacOS/"+appProgram, []byte("the app's own program, never downloaded for this")),
		rel.part(appName+"/Contents/Frameworks/libonnxruntime.dylib",
			signedLib(speech, 1, [][]byte{chain.leaf.Raw, chain.between.Raw}, true).bytes()))
	ends, err := publishedUntil(t.Context(), rel.source(), "TEAM123456")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2036, 1, 1, 0, 0, 0, 0, time.UTC); !ends.Equal(want) {
		t.Fatalf("main's certificate ends on %s, want %s", ends, want)
	}

	gh := &fakeGitHub{}
	for _, week := range []struct{ ends, now time.Time }{
		{ends, ends.AddDate(0, 0, -61)},
		{ends, ends.AddDate(0, 0, -59)},
		{ends, ends.AddDate(0, 0, 3)},
		{ends.AddDate(5, 0, 0), ends.AddDate(0, 0, 10)},
	} {
		if err := keepEnding(gh, week.ends, week.now, &strings.Builder{}); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"open #1 \"The certificate that signs every build has to be renewed\" [shipping priority/important size/small foundation]\n" +
			"The Developer ID certificate that signs every build ends on 1 January 2036, 59 days from now. From then on no build is published.\n\n## What to build\n\nA new certificate, by the user's own hand: steps 1 to 4 under The Developer ID in [docs/UPDATES.md]",
		"edit #1 The Developer ID certificate that signs every build ended on 1 January 2036, so no build is published any more.\n",
		"close #1 The certificate that signs every build ends on 1 January 2041.",
	}
	if !slices.EqualFunc(gh.did, want, strings.HasPrefix) {
		t.Errorf("GitHub was asked\n%s\nwant each to start as in\n%s", strings.Join(gh.did, "\n"), strings.Join(want, "\n"))
	}
}

// What the check cannot read is an error, which fails the weekly run and
// tells of itself, never a week in which all looks well: no build, a build
// with no library, one signed ad hoc and one of another team.
func TestACertificateThatCannotBeReadFailsTheCheck(t *testing.T) {
	t.Parallel()
	chain := newTeamChain(t, "OTHER12345")
	lib := appName + "/Contents/Frameworks/libonnxruntime.dylib"
	adhocLib := speech
	adhocLib.signed, adhocLib.flags = true, flagAdhoc
	for _, c := range []struct {
		name, file string
		data       []byte
		want       string
	}{
		{"no build", "", nil, "404"},
		{"no library", appName + "/Contents/Info.plist", []byte("<plist/>"), "holds no library"},
		{"signed ad hoc", lib, adhocLib.bytes(), "carries no certificate"},
		{"another team's", lib, signedLib(speech, 1, [][]byte{chain.leaf.Raw, chain.between.Raw}, true).bytes(), "no certificate of team TEAM123456"},
	} {
		rel := newServedRelease(t)
		if c.file != "" {
			rel.build("main", rel.part(c.file, c.data))
		}
		if _, err := publishedUntil(t.Context(), rel.source(), "TEAM123456"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: it said %v, want %q", c.name, err, c.want)
		}
	}
}
