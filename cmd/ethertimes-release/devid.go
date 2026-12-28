package main

// Every build the user updates to is signed again with their Developer ID
// and Apple's hardened runtime, by harden, which publish.yml runs on Linux
// before it packs and signs the build for updates. See docs/UPDATES.md,
// The Developer ID, and
// docs/decisions/2026-12-14-how-a-build-reaches-the-app.md.
//
// The hardened runtime keeps other programs from putting their own code
// into the app: macOS ignores the DYLD_ settings it is started with,
// refuses debuggers, and loads only libraries signed by Apple or by the
// same developer as the app. So every library and every program beside the
// app is signed with the same Developer ID first, and the app around them
// last. Inside out, as Apple asks, and as docs/PACKAGING.md plans it.
//
// It signs with rcodesign, from apple-codesign, which writes what Apple's
// codesign writes on any system, so publishing waits for no Mac. GitHub's
// Macs are few and were once not given to a publish at all, and nothing
// then said the build was never published. What only a Mac can say, that
// macOS takes what rcodesign wrote, mac-nightly.yml checks with Apple's own
// codesign, see hardened_real_darwin_test.go.
//
// Builds made on the Mac with make stay signed ad hoc and without the
// hardened runtime, the way Xcode's Sign to Run Locally does, because under
// it an app signed ad hoc may load no library but Apple's, and the speech
// libraries are not Apple's.

import (
	"archive/zip"
	"bytes"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed"
	"encoding/asn1"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/appbuild"
)

// appName is the bundle in a build's zip, and appProgram its own program.
const (
	appName    = appbuild.AppName
	appProgram = appbuild.AppProgram
)

// appleRoot is Apple Root CA, which every Developer ID certificate is
// issued under, as Apple publishes it at
// https://www.apple.com/appleca/AppleIncRootCertificate.cer. Its SHA-256
// is B0B1730E…01F024, which TestTheAppleRootIsApplesOwn holds it to.
//
//go:embed apple-root-ca.cer
var appleRoot []byte

// signer runs rcodesign. Tests hand in their own.
type signer func(args ...string) ([]byte, error)

// rcodesign is the real one, by the full path the workflow installed it
// at after it checked its SHA-256, never one found through PATH, which a
// build's files must never be able to put a program of their own ahead
// of.
func rcodesign(program string) (signer, error) {
	if !filepath.IsAbs(program) {
		return nil, fmt.Errorf("-rcodesign %q is no full path", program)
	}
	return func(args ...string) ([]byte, error) {
		out, err := exec.Command(program, args...).CombinedOutput()
		if err != nil {
			return out, fmt.Errorf("rcodesign %s: %w\n%s", filepath.Base(args[len(args)-1]), err, strings.TrimSpace(string(out)))
		}
		return out, nil
	}, nil
}

// devID says how to sign: with which certificate, and whether with
// Apple's time stamp, which a real build has, so its signature stays good
// after the certificate runs out. The test on a Mac signs with a
// certificate made for it and no time stamp.
type devID struct {
	sign          signer
	p12, password string
	entitlements  string
	timestamp     bool
	// team, when set, is the user's team, which every program and the
	// app must be signed by, through Apple's own authority, see
	// signedByTeam. roots are the authorities that is checked against,
	// Apple's own but in tests.
	team  string
	roots *x509.CertPool
	// at is when the certificates are checked, now but in tests.
	at time.Time
	// kept is the folder signed-before wrote earlier copies of the
	// libraries to, or empty, see keepSigned.
	kept string
	// now and wait are the clock signAgain reads and the pause it takes,
	// the real ones when nil. Tests hand in their own.
	now  func() time.Time
	wait func(time.Duration)
	// log is where a certificate about to end is said, the run's log when
	// nil.
	log io.Writer
}

// harden is the command.
//
//	harden -zip F -team-file F -rcodesign P [-kept D]
//	    in publish.yml: sign the app in a build's zip with the Developer ID
//	    from ETHERTIMES_DEVELOPER_ID, base64, and its password from
//	    ETHERTIMES_DEVELOPER_ID_PASSWORD. With no team in the file, it
//	    says so and signs nothing. With a team and no certificate, it
//	    fails.
func harden(args []string) error {
	return hardenWith(nil, nil, args)
}

// hardenWith is harden with rcodesign and the roots handed in, which
// tests stand in for. With none, it runs the one -rcodesign names, and
// checks against Apple's root.
func hardenWith(sign signer, roots *x509.CertPool, args []string) (err error) {
	fs := flag.NewFlagSet("harden", flag.ExitOnError)
	refusal := fs.String("refusal", "", "where to keep why the build was not signed, for not-published")
	zipPath := fs.String("zip", "", "the build's zip, signed in place")
	teamFile := fs.String("team-file", "build/team-id.txt", "the file that names the user's team")
	program := fs.String("rcodesign", "", "the full path of rcodesign")
	entitlements := fs.String("entitlements", "build/entitlements.plist", "what the app is signed as entitled to")
	kept := fs.String("kept", "", "the folder signed-before wrote earlier copies of the libraries to")
	_ = fs.Parse(args)
	defer func() { err = refused(*refusal, err, os.Stderr) }()
	// The secrets are read once and leave the environment at once, so no
	// program harden starts inherits them.
	cert := os.Getenv("ETHERTIMES_DEVELOPER_ID")
	password := os.Getenv("ETHERTIMES_DEVELOPER_ID_PASSWORD")
	for _, k := range []string{"ETHERTIMES_DEVELOPER_ID", "ETHERTIMES_DEVELOPER_ID_PASSWORD"} {
		if err := os.Unsetenv(k); err != nil {
			return err
		}
	}
	team, err := teamOf(*teamFile)
	if err != nil {
		return err
	}
	if team == "" {
		fmt.Printf("::notice::No team in %s, so the build stays signed ad hoc, without the hardened runtime. See docs/UPDATES.md, The Developer ID.\n", *teamFile)
		return nil
	}
	if _, err := teamRequirement(team); err != nil {
		return fmt.Errorf("%s: %w", *teamFile, err)
	}
	if cert == "" {
		return fmt.Errorf("%s names team %s, but ETHERTIMES_DEVELOPER_ID is not set. See docs/UPDATES.md, The Developer ID", *teamFile, team)
	}
	if sign == nil {
		if sign, err = rcodesign(*program); err != nil {
			return err
		}
	}
	if roots == nil {
		if roots, err = appleRoots(); err != nil {
			return err
		}
	}
	d := devID{sign: sign, password: password, entitlements: *entitlements, timestamp: true,
		team: team, roots: roots, kept: *kept}
	return d.signZip(*zipPath, cert)
}

// appleRoots holds Apple Root CA alone.
func appleRoots() (*x509.CertPool, error) {
	root, err := x509.ParseCertificate(appleRoot)
	if err != nil {
		return nil, fmt.Errorf("apple-root-ca.cer: %w", err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	return roots, nil
}

// teamRequirement is what codesign checks code signed with the Developer
// ID against: signed through Apple's own authority, by a certificate
// Apple gave to the team. That is read from the certificate, which
// nobody but Apple can make, not from the team a code directory names,
// which is only a string. The team goes into it as written, so only a
// team ID as Apple gives them is taken. harden checks the same in Go,
// see signedByTeam, and the app on a Mac with codesign.
func teamRequirement(team string) (string, error) {
	if len(team) != 10 || strings.Trim(team, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
		return "", fmt.Errorf("%q is no team ID, which is ten capital letters and digits", team)
	}
	return `anchor apple generic and certificate leaf[subject.OU] = "` + team + `"`, nil
}

// teamOf is the team the file names, or none when there is no file.
func teamOf(file string) (string, error) {
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(string(b)), err
}

// signZip unpacks the build, signs the app in it and packs it again in its
// place, the way builds.yml packed it: one entry at the top, the .app.
func (d devID) signZip(zipPath, cert string) error {
	dir, err := os.MkdirTemp("", "developer-id")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	p12, err := base64.StdEncoding.DecodeString(strings.TrimSpace(cert))
	if err != nil {
		return fmt.Errorf("ETHERTIMES_DEVELOPER_ID is not base64: %w", err)
	}
	if err := readableP12(p12); err != nil {
		return fmt.Errorf("ETHERTIMES_DEVELOPER_ID %w. Export it again from Keychain Access, or with openssl pkcs12 -legacy. See docs/UPDATES.md, The Developer ID", err)
	}
	d.p12 = filepath.Join(dir, "developer-id.p12")
	if err := os.WriteFile(d.p12, p12, 0o600); err != nil {
		return err
	}
	// Unpacked by the same reader check read it with, and only what lies
	// inside the .app, so what is signed is what was checked.
	unpacked := filepath.Join(dir, "unpacked")
	if err := unpack(zipPath, unpacked); err != nil {
		return err
	}
	app := filepath.Join(unpacked, appName)
	if err := d.signApp(app); err != nil {
		return err
	}
	packed := filepath.Join(dir, "signed.zip")
	if err := zipApp(app, packed); err != nil {
		return err
	}
	return os.Rename(packed, zipPath)
}

// signApp signs the bundle inside out and reads every program back. The
// certificate's password goes to rcodesign in a file only this user can
// read, made here and gone when it returns, never on its command line.
func (d devID) signApp(app string) (err error) {
	if _, err := os.Stat(filepath.Join(app, "Contents", "MacOS", appProgram)); err != nil {
		err = fmt.Errorf("%s holds no %s: %w", app, appProgram, err)
		if errors.Is(err, fs.ErrNotExist) {
			return refusal{err}
		}
		return err
	}
	dir, err := os.MkdirTemp("", "password")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	password := filepath.Join(dir, "password")
	if err := os.WriteFile(password, []byte(d.password), 0o600); err != nil {
		return err
	}
	inner, err := innerCode(app)
	if err != nil {
		return err
	}
	with := []string{"sign", "--p12-file", d.p12, "--p12-password-file", password, "--code-signature-flags", "runtime"}
	if !d.timestamp {
		with = append(with, "--timestamp-url", "none")
	}
	// The sums the app was built with are of the tools as they are now,
	// before signing changes them, see resum.
	built, err := toolSums(app)
	if err != nil {
		return err
	}
	// Each part of the app is signed as a part of it, never as what its
	// name or an Info.plist built into it says, see codeIdentifier.
	for _, code := range inner {
		if err := d.signAgain(slices.Concat(with, []string{"--binary-identifier", codeIdentifier(code), code})...); err != nil {
			return err
		}
	}
	// A library whose code did not change keeps the bytes it was signed
	// with before, before the app is sealed around it, see kept.go. It is
	// checked below like every other.
	if err := keepSigned(filepath.Dir(app), d.kept, inner, os.Stdout); err != nil {
		return err
	}
	// The app runs only the tools it carries the sums of, and they are
	// signed now, so it carries the sums of the signed ones.
	if err := resum(app, built); err != nil {
		return err
	}
	// Signing the bundle signs its program, with the entitlements, and
	// seals everything else in it as it is now, the way codesign does
	// without --deep: --exclude '**' keeps rcodesign from signing again
	// what was signed above, which would undo the keeping. The program is
	// signed as the Info.plist's CFBundleIdentifier, which rcodesign
	// takes over anything it is told, and readBack refuses an app signed
	// as anything but com.ethertimes.app, so no build is ever signed as
	// another app of the same team, which macOS would trust with that
	// app's permissions and keychain items.
	if err := d.signAgain(slices.Concat(with, []string{"--entitlements-xml-file", d.entitlements, "--exclude", "**", app})...); err != nil {
		return err
	}
	if err := readBack(app, inner); err != nil {
		return err
	}
	if d.team != "" {
		own := filepath.Join(app, "Contents", "MacOS", appProgram)
		var leaf *x509.Certificate
		for _, code := range append([]string{own}, inner...) {
			if leaf, err = d.signedByTeam(code); err != nil {
				return err
			}
		}
		// Every part is signed with the one certificate, a kept copy
		// too, see kept.go, so the last says it for all.
		d.warnOfTheEnd(leaf)
	}
	fmt.Printf("Signed %s with the hardened runtime: %d programs and libraries, then the app\n", app, len(inner))
	return nil
}

// warnOfTheEnd says in the run's log that the certificate leaf ends soon,
// see ending.go.
func (d devID) warnOfTheEnd(leaf *x509.Certificate) {
	log, at := d.log, d.at
	if log == nil {
		log = os.Stdout
	}
	if at.IsZero() {
		at = time.Now()
	}
	if said := ending(leaf.NotAfter, at); said != "" {
		fmt.Fprintf(log, "::warning::%s How to make a new one is in docs/UPDATES.md, The Developer ID.\n", said)
	}
}

// signAgain signs once, and once more when only Apple's time-stamp
// server failed the first time. That server misses a request now and
// then, three builds in four days in December 2026, issue 198, and a
// build whose signing failed waits for a later run. The pause is as long
// as the failed try took, so a server that answered slowly is given as
// long again. Once, not a count of tries: every miss seen was one
// request, never two in a row, so two misses in a row fail the build,
// with what rcodesign said, since Apple's server is then down.
func (d devID) signAgain(args ...string) error {
	now, wait := d.now, d.wait
	if now == nil {
		now = time.Now
	}
	if wait == nil {
		wait = time.Sleep
	}
	start := now()
	_, err := d.sign(args...)
	if err == nil || !d.timestamp || !timestampMissed(err) {
		return err
	}
	took := now().Sub(start)
	fmt.Printf("::warning::Apple's time-stamp server failed signing %s, so it is signed again in %.1f s: %v\n", filepath.Base(args[len(args)-1]), took.Seconds(), stampLine(err))
	wait(took)
	if _, again := d.sign(args...); again != nil {
		return fmt.Errorf("signed twice, and Apple's time stamp failed the first time: %w", again)
	}
	return nil
}

// timestampMissed says whether rcodesign failed only for Apple's
// time-stamp server, which it says as a Time-Stamp Protocol error, as
// in publish run 50164144086 on 17 December 2026.
func timestampMissed(err error) bool {
	return strings.Contains(err.Error(), "Time-Stamp Protocol error")
}

// stampLine is the line of err that says how the time stamp failed,
// rcodesign's own reason, which comes after the line of its exit status.
func stampLine(err error) string {
	for line := range strings.Lines(err.Error()) {
		if strings.Contains(line, "Time-Stamp Protocol error") {
			return strings.TrimSpace(line)
		}
	}
	return err.Error()
}

// signedByTeam says whether every architecture of code is signed by a
// certificate Apple's own authority gave to the team for signing code,
// the requirement teamRequirement writes for codesign, read from the
// certificates the signature carries, and which certificate that is. A
// Developer ID of another team, or one not Apple's, is refused, and
// nothing of it is published.
func (d devID) signedByTeam(code string) (*x509.Certificate, error) {
	data, err := os.ReadFile(code)
	if err != nil {
		return nil, err
	}
	arches, err := certificatesOf(data)
	if err != nil {
		return nil, fmt.Errorf("%s %w", code, err)
	}
	var leaf *x509.Certificate
	for _, certs := range arches {
		if leaf, err = d.byTeam(certs); err != nil {
			return nil, fmt.Errorf("%s: %w", code, err)
		}
	}
	return leaf, nil
}

// certificatesOf are the certificates the signature of each architecture
// of a program carries, one architecture at least.
func certificatesOf(data []byte) ([][]*x509.Certificate, error) {
	arches, err := archesOf(data)
	if err != nil || len(arches) == 0 {
		return nil, fmt.Errorf("is no program: %v", err)
	}
	out := make([][]*x509.Certificate, 0, len(arches))
	for _, a := range arches {
		blob, err := signatureBlob(a.f, a.data, cmsSlot, cmsMagic)
		if err != nil || blob == nil {
			return nil, fmt.Errorf("carries no certificate: %v", err)
		}
		ders, err := cmsCertificates(blob)
		if err != nil {
			return nil, fmt.Errorf("carries no certificate that can be read: %w", err)
		}
		certs := make([]*x509.Certificate, 0, len(ders))
		for _, der := range ders {
			c, err := x509.ParseCertificate(der)
			if err != nil {
				return nil, fmt.Errorf("carries a certificate that is none: %w", err)
			}
			certs = append(certs, c)
		}
		out = append(out, certs)
	}
	return out, nil
}

// developerIDApplication is the extension Apple marks a Developer ID
// Application certificate with, as critical, which is what
// anchor apple generic reads it by. Go's own check does not know it, so
// it is taken as known here, and a certificate without it is no
// Developer ID Application certificate.
var developerIDApplication = asn1.ObjectIdentifier{1, 2, 840, 113635, 100, 6, 1, 13}

// teamCertificate is the team's Developer ID Application certificate
// among certs.
func teamCertificate(certs []*x509.Certificate, team string) (*x509.Certificate, error) {
	for _, c := range certs {
		if !slices.Contains(c.Subject.OrganizationalUnit, team) {
			continue
		}
		if !slices.ContainsFunc(c.Extensions, func(e pkix.Extension) bool { return e.Id.Equal(developerIDApplication) }) {
			return nil, fmt.Errorf("its certificate of team %s is no Developer ID Application certificate", team)
		}
		return c, nil
	}
	return nil, fmt.Errorf("it is signed by no certificate of team %s", team)
}

// byTeam is the team's Developer ID Application certificate among certs,
// when it is for signing code and leads through the others to one of the
// roots, and an error otherwise.
func (d devID) byTeam(certs []*x509.Certificate) (*x509.Certificate, error) {
	c, err := teamCertificate(certs, d.team)
	if err != nil {
		return nil, err
	}
	between := x509.NewCertPool()
	for _, c := range certs {
		between.AddCert(c)
	}
	leaf := *c
	leaf.UnhandledCriticalExtensions = slices.DeleteFunc(slices.Clone(c.UnhandledCriticalExtensions),
		func(id asn1.ObjectIdentifier) bool { return id.Equal(developerIDApplication) })
	_, err = leaf.Verify(x509.VerifyOptions{Roots: d.roots, Intermediates: between, CurrentTime: d.at,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning}})
	if err != nil {
		return nil, fmt.Errorf("its certificate of team %s is not Apple's: %w", d.team, err)
	}
	return c, nil
}

// innerCode is what is signed before the app: every library in
// Contents/Frameworks, then every program in Contents/MacOS but the app's
// own, llama-server above all, which the app starts as a process of its
// own and which needs no entitlement.
func innerCode(app string) ([]string, error) {
	libs, err := filepath.Glob(filepath.Join(app, "Contents", "Frameworks", "*.dylib"))
	if err != nil {
		return nil, err
	}
	programs, err := filepath.Glob(filepath.Join(app, "Contents", "MacOS", "*"))
	if err != nil {
		return nil, err
	}
	own := filepath.Join(app, "Contents", "MacOS", appProgram)
	programs = slices.DeleteFunc(programs, func(p string) bool { return p == own })
	slices.Sort(libs)
	slices.Sort(programs)
	return slices.Concat(libs, programs), nil
}

// readBack reads every program the way the release check will, and says
// what is not signed with the hardened runtime by a developer, a program
// signed as anything but its part of the app, or an app signed without
// the microphone, which would then hear only silence.
func readBack(app string, inner []string) error {
	own := filepath.Join(app, "Contents", "MacOS", appProgram)
	var found []string
	for _, code := range append([]string{own}, inner...) {
		data, err := os.ReadFile(code)
		if err != nil {
			return err
		}
		arches, err := archesOf(data)
		if err != nil || len(arches) == 0 {
			found = append(found, fmt.Sprintf("%s is no program: %v", code, err))
			continue
		}
		for _, a := range arches {
			s, err := signingOf(a)
			switch {
			case err != nil:
				found = append(found, fmt.Sprintf("%s: %v", code, err))
			case !s.signed || s.flags&flagAdhoc != 0 || s.flags&flagRuntime == 0:
				found = append(found, fmt.Sprintf("%s is not signed with the hardened runtime, flags %#x", code, s.flags))
			}
			if err == nil && s.ident != codeIdentifier(code) {
				found = append(found, fmt.Sprintf("%s is signed as %q, not %s", code, s.ident, codeIdentifier(code)))
			}
			if code == own {
				keys, err := entitlements(a.f, a.data)
				if err != nil || !slices.Contains(keys, "com.apple.security.device.audio-input") {
					found = append(found, fmt.Sprintf("%s is signed without the microphone, so Dictate on Report a Problem would hear only silence: %q %v", code, keys, err))
				}
			}
		}
	}
	// A program anywhere else keeps whatever signature the branch gave
	// it, which nothing here made.
	err := filepath.WalkDir(app, func(file string, e os.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() || file == own || slices.Contains(inner, file) {
			return err
		}
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		head := make([]byte, 4)
		_, err = io.ReadFull(f, head)
		f.Close()
		if err == nil && startsLikeAProgram(head) {
			found = append(found, file+" is a program outside what harden signs, Contents/MacOS and the libraries in Contents/Frameworks")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(found) > 0 {
		return refusal{fmt.Errorf("the app is not signed as it should be:\n  %s", strings.Join(found, "\n  "))}
	}
	return nil
}

// zipApp packs the app into out the way builds.yml packed it, with ditto
// on a Mac: one entry at the top, the .app, then its folders and files in
// order, each with its mode and its time, every file deflated. A file
// that is not a file or a folder is refused, as unpack refuses it.
func zipApp(app, out string) error {
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	w := zip.NewWriter(f)
	root := filepath.Dir(app)
	err = filepath.WalkDir(app, func(file string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("%s is no file", file)
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		h, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		h.Name = filepath.ToSlash(rel)
		if info.IsDir() {
			h.Name += "/"
			_, err = w.CreateHeader(h)
			return err
		}
		h.Method = zip.Deflate
		zw, err := w.CreateHeader(h)
		if err != nil {
			return err
		}
		r, err := os.Open(file)
		if err != nil {
			return err
		}
		_, err = io.Copy(zw, r)
		if cerr := r.Close(); err == nil {
			err = cerr
		}
		return err
	})
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// unpack writes the files of the build's zip into dir, refusing any entry
// that is not a file or folder inside the .app, so nothing in it lands
// anywhere else on the runner.
func unpack(zipPath, dir string) error {
	z, err := zip.OpenReader(zipPath)
	if err != nil {
		return unreadable(fmt.Errorf("the build is not a zip: %w", err))
	}
	defer z.Close()
	for _, f := range z.File {
		if !insideApp(f.Name) {
			return refusal{fmt.Errorf("%s lies outside %s", f.Name, appName)}
		}
		target := filepath.Join(dir, filepath.FromSlash(path.Clean(f.Name)))
		mode := f.Mode()
		switch {
		case mode.IsDir():
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		case !mode.IsRegular():
			return refusal{fmt.Errorf("%s is no file", f.Name)}
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		r, err := f.Open()
		if err != nil {
			return unreadable(err)
		}
		w, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm()&0o755)
		if err != nil {
			r.Close()
			return err
		}
		_, err = io.Copy(w, io.LimitReader(r, int64(f.UncompressedSize64)+1))
		r.Close()
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return unreadable(err)
		}
	}
	return nil
}

// The OIDs a .p12 names what it is sealed with by: SHA-1 for its MAC,
// and PBES2, which OpenSSL 3 packs with by default, with AES.
var (
	oidSHA1  = asn1.ObjectIdentifier{1, 3, 14, 3, 2, 26}
	oidPBES2 = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 5, 13}
)

// readableP12 says when a .p12 is sealed in a way rcodesign cannot
// read: with PBES2, AES among it, or with a MAC that is not SHA-1.
// rcodesign then says only that the password is wrong, which sends the
// user to the wrong place. Keychain Access packs a .p12 with RC2,
// triple DES and SHA-1, which it reads. What this cannot read it leaves
// to rcodesign.
func readableP12(data []byte) error {
	var pfx struct {
		Version  int
		AuthSafe asn1.RawValue
		MacData  struct {
			Mac struct {
				Algorithm pkix.AlgorithmIdentifier
				Digest    []byte
			}
			Salt       []byte
			Iterations int `asn1:"optional,default:1"`
		} `asn1:"optional"`
	}
	if _, err := asn1.Unmarshal(data, &pfx); err != nil {
		return nil
	}
	if alg := pfx.MacData.Mac.Algorithm.Algorithm; len(alg) > 0 && !alg.Equal(oidSHA1) {
		return fmt.Errorf("is sealed with a MAC of %v, not SHA-1, which rcodesign cannot read", alg)
	}
	pbes2, err := asn1.Marshal(oidPBES2)
	if err == nil && bytes.Contains(data, pbes2) {
		return errors.New("is packed with PBES2, AES among it, which rcodesign cannot read")
	}
	return nil
}
