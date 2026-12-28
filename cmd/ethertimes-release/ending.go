package main

// The Developer ID certificate that signs every build ends on a day Apple
// wrote into it, and from that day harden takes no signature by it, so no
// build is published. Two places say so before, from sixty days on: harden
// warns in every publish, and the weekly check in security.yml keeps one
// issue open, since nobody reads the log of a publish that worked. Both
// read the day from the certificate itself, harden from what it signed and
// the check from main's published build, so no date is written down that a
// new certificate would leave wrong.

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"ethertimes/updates"
)

// endingNotice is how long before its end the certificate is told of. The
// user makes a new one by hand, and may be away for weeks.
const endingNotice = 60 * 24 * time.Hour

// endingTitle is the issue's title, which is how the next week finds it.
const endingTitle = "The certificate that signs every build has to be renewed"

// endingLabels are the labels the issue opens with: once the certificate
// has ended nothing is published any more, and a new one is a few steps by
// hand.
var endingLabels = []string{"shipping", "priority/important", "size/small", "foundation"}

// ending says when the certificate ends and what that stops, or nothing
// while that is more than endingNotice away.
func ending(ends, now time.Time) string {
	day := ends.UTC().Format("2 January 2006")
	switch left := ends.Sub(now); {
	case left > endingNotice:
		return ""
	case left <= 0:
		return "The Developer ID certificate that signs every build ended on " + day + ", so no build is published any more."
	default:
		return fmt.Sprintf("The Developer ID certificate that signs every build ends on %s, %d days from now. From then on no build is published.", day, int(left.Hours()/24))
	}
}

func endingBody(said string) string {
	return said + "\n\n" +
		"## What to build\n\n" +
		"A new certificate, by the user's own hand: steps 1 to 4 under The Developer ID in [docs/UPDATES.md](https://github.com/timmrkz/the-ether-times/blob/main/docs/UPDATES.md#the-developer-id). Step 4 puts it in place of the old one in the two secrets of the environment `updates`. Builds signed before stay good.\n\n" +
		"Written by .github/workflows/security.yml through `ethertimes-release certificate`, which reads the certificate of main's published build, and closed by it once main has a build signed with a new one.\n"
}

// certificateCommand keeps the issue of the certificate that ends.
//
//	certificate [-team-file F]
func certificateCommand(args []string, gh gitHub, now time.Time, log io.Writer) error {
	fs := flag.NewFlagSet("certificate", flag.ContinueOnError)
	teamFile := fs.String("team-file", "build/team-id.txt", "the file that names the user's team")
	if err := fs.Parse(args); err != nil {
		return err
	}
	team, err := teamOf(*teamFile)
	if err != nil {
		return err
	}
	if team == "" {
		fmt.Fprintf(log, "No team in %s, so no build is signed with a certificate.\n", *teamFile)
		return nil
	}
	src := &updates.Source{Entries: updates.EntriesURL, Client: &http.Client{}}
	ends, err := publishedUntil(context.Background(), src, team)
	if err != nil {
		return fmt.Errorf("when the certificate ends is not known: %w", err)
	}
	return keepEnding(gh, ends, now, log)
}

// keepEnding keeps the issue as the certificate stands: open from
// endingNotice before its end, and closed once main's build is signed with
// one that ends later.
func keepEnding(gh gitHub, ends, now time.Time, log io.Writer) error {
	said, body := ending(ends, now), ""
	if said != "" {
		body = endingBody(said)
	}
	return keepIssue(gh, endingTitle, body, endingLabels,
		"The certificate that signs every build ends on "+ends.UTC().Format("2 January 2006")+".", log)
}

// publishedUntil is when the certificate that signed main's published
// build ends, read from the smallest library or program beside the app,
// each of which harden signs with it. The certificate is not checked
// against Apple's root: harden did that, a certificate that has ended would
// not pass, and nothing but the day is taken from it.
func publishedUntil(ctx context.Context, src *updates.Source, team string) (time.Time, error) {
	b, p, err := src.PublishedParts(ctx, "main")
	if err != nil {
		return time.Time{}, err
	}
	signed := slices.DeleteFunc(slices.Clone(p.Parts), func(part updates.Part) bool {
		return part.Bytes != nil || !keepable(part.Name)
	})
	if len(signed) == 0 {
		return time.Time{}, errors.New("main's build holds no library")
	}
	data, err := src.Piece(ctx, b, slices.MinFunc(signed, func(x, y updates.Part) int { return cmp.Compare(x.Packed, y.Packed) }))
	if err != nil {
		return time.Time{}, err
	}
	arches, err := certificatesOf(data)
	if err != nil {
		return time.Time{}, err
	}
	leaf, err := teamCertificate(arches[0], team)
	if err != nil {
		return time.Time{}, err
	}
	return leaf.NotAfter, nil
}
