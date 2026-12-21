package updates

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
)

// What a channel has published, read for the release tool, which keeps
// the libraries of an earlier build as they were signed. It is read the
// way the app reads a build it updates to, with the same limits and
// waits, so there is one reader of what a build is published as.

// PublishedParts are the build a channel's own entry in Entries names,
// and its parts, read against the size and checksum of the zip that
// stores its files, the zip the parts make. A build published without
// parts has none to read.
func (s *Source) PublishedParts(ctx context.Context, channel string) (Build, Parts, error) {
	if s.Entries == "" || !ValidChannel(channel) {
		return Build{}, Parts{}, fmt.Errorf("%q is no channel", channel)
	}
	b, err := s.entry(ctx, channel)
	if err != nil {
		return Build{}, Parts{}, err
	}
	st, ok := b.AsStored()
	if !ok {
		return Build{}, Parts{}, errors.New("its build was published without parts")
	}
	data, err := s.read(ctx, PartsURL(b.URL))
	if err != nil {
		return Build{}, Parts{}, err
	}
	p, err := ParseParts(data, st.Size, st.SHA256)
	return b, p, err
}

// Piece is the file a part of the build b holds, downloaded packed from
// beside its parts and unpacked, and refused when it is not the file the
// part names.
func (s *Source) Piece(ctx context.Context, b Build, part Part) ([]byte, error) {
	return s.piece(ctx, PartsURL(b.URL), part, func(int64) {})
}

// PublishedZip writes to dst the zip a channel's own entry names, the one
// an app installs, downloaded the way the app downloads it, and refuses
// one that is not the zip the entry names, by its SHA-256. With Key, the
// entry is refused too when it is not signed as that build. The release
// tool reads main's build with it, so a pull request's check before
// publishing judges a build main ships before the check is merged.
func (s *Source) PublishedZip(ctx context.Context, channel string, dst io.Writer) (Build, error) {
	if s.Entries == "" || !ValidChannel(channel) {
		return Build{}, fmt.Errorf("%q is no channel", channel)
	}
	b, err := s.entry(ctx, channel)
	if err != nil {
		return Build{}, err
	}
	installed, _ := b.AsStored()
	if s.Key != nil {
		if err := VerifyClaim(s.Key, installed); err != nil {
			return Build{}, err
		}
	}
	r, err := Release(b)
	if err != nil {
		return Build{}, err
	}
	h := sha256.New()
	if err := s.Download(ctx, r, io.MultiWriter(dst, h), func(int64, int64) {}); err != nil {
		return Build{}, err
	}
	if !bytes.Equal(h.Sum(nil), r.Verification.Digest) {
		return Build{}, fmt.Errorf("the zip of %s is not the one its entry names", channel)
	}
	return b, nil
}
