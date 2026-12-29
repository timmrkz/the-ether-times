package main

import (
	"archive/zip"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/standin"
)

// The signing with the Developer ID runs rcodesign, which no test here
// has. These hand in one of their own, which writes into each file it
// signs a program signed the way the test says, so what harden reads back
// is what such an rcodesign would have left.

// fakeRcodesign records every command and signs the way it is told.
type fakeRcodesign struct {
	commands [][]string
	// flags and microphone are how it signs.
	flags      uint32
	microphone bool
	// as, when set, is what it signs the app as, the way an Info.plist
	// that says so would have rcodesign do, and inner what it signs
	// llama-server as, the way a build that got around the identifier
	// would.
	as, inner string
	// failOn makes the command whose last argument ends with it fail.
	failOn string
	// missOn makes the command whose last argument ends with it fail the
	// way rcodesign does when Apple's time-stamp server fails, misses
	// times.
	missOn string
	misses int
	// certs, when set, are the certificates it signs with, which puts a
	// CMS blob in each signature, with a time that is new on each
	// signing, as Apple's codesign and rcodesign do. stamps counts the
	// signings.
	certs  [][]byte
	stamps int
	// sealed is the app's own program as it was when the bundle was
	// signed, which this rcodesign writes over.
	sealed []byte
	// passwords are what the file of the certificate's password held at
	// each signing, and passwordFiles where it was.
	passwords, passwordFiles []string
}

// sign stands in for rcodesign.
//
// On the real disk: harden hands rcodesign the paths of files, so the
// stand-in writes the files where harden will read them, and reads the
// password from the file harden wrote.
func (m *fakeRcodesign) sign(args ...string) ([]byte, error) {
	m.commands = append(m.commands, args)
	if i := slices.Index(args, "--p12-password-file"); i >= 0 {
		m.passwordFiles = append(m.passwordFiles, args[i+1])
		info, err := os.Stat(args[i+1])
		if err != nil || info.Mode().Perm() != 0o600 {
			return nil, errors.New("the password file is not the user's alone")
		}
		b, _ := os.ReadFile(args[i+1])
		m.passwords = append(m.passwords, string(b))
	}
	target := args[len(args)-1]
	if m.failOn != "" && strings.HasSuffix(target, m.failOn) {
		return nil, errors.New("rcodesign failed")
	}
	if m.missOn != "" && strings.HasSuffix(target, m.missOn) && m.misses > 0 {
		m.misses--
		return nil, errors.New("rcodesign " + filepath.Base(target) + ": exit status 1\nerror: Time-Stamp Protocol error: HTTP error: error sending request for url (http://timestamp.apple.com/ts01)")
	}
	p := speech
	p.ident = strings.TrimSuffix(filepath.Base(target), ".dylib")
	if i := slices.Index(args, "--binary-identifier"); i >= 0 {
		p.ident = args[i+1]
	}
	if m.inner != "" && filepath.Base(target) == "llama-server" {
		p.ident = m.inner
	}
	if strings.HasSuffix(target, ".app") {
		p = app
		if m.microphone && slices.Contains(args, "--entitlements-xml-file") {
			p.entitled = plistHead + "<key>com.apple.security.device.audio-input</key><true/>\n</dict>\n</plist>\n"
		}
		target = filepath.Join(target, "Contents", "MacOS", appProgram)
		m.sealed, _ = os.ReadFile(target)
		// rcodesign signs the app's program as its Info.plist says.
		p.ident = bundleID
		if m.as != "" {
			p.ident = m.as
		}
	}
	p.signed, p.flags, p.team = true, m.flags, "TEAM123456"
	if m.certs != nil {
		m.stamps++
		p.cms = testCMS(m.certs, m.stamps, true)
	}
	return nil, standin.Write(target, p.bytes(), 0o755)
}

// signed are the targets of the signing commands, in order.
func (m *fakeRcodesign) signed() []string {
	var out []string
	for _, c := range m.commands {
		out = append(out, c[len(c)-1])
	}
	return out
}

func signerOf(m *fakeRcodesign) devID {
	return devID{sign: m.sign, p12: "developer-id.p12", password: "the password",
		entitlements: "build/entitlements.plist", timestamp: true}
}

// bundle lays out the app as make builds it: the program, with the
// SHA-256 of llama-server built in, llama-server and the speech
// libraries, signed ad hoc.
//
// On the real disk: harden signs a bundle in a folder, because rcodesign
// signs files, and reads them back from there.
func bundle(t *testing.T) string {
	t.Helper()
	return bundleOf(t, sha256hex(asMade(speech).bytes()))
}

// bundleOf is a bundle whose program was built with sum as the SHA-256
// of llama-server.
//
// On the real disk: harden signs a bundle in a folder, because rcodesign
// signs files, and reads them back from there.
func bundleOf(t *testing.T, sum string) string {
	t.Helper()
	own := asMade(adhoc)
	own.text += "ffmpeg=,llama-server=" + sum
	app := filepath.Join(t.TempDir(), appName)
	files := map[string]program{
		"Contents/MacOS/" + appProgram:                     own,
		"Contents/MacOS/llama-server":                      asMade(speech),
		"Contents/Frameworks/libonnxruntime.dylib":         asMade(speech),
		"Contents/Frameworks/libsherpa-onnx-c-api.dylib":   asMade(speech),
		"Contents/Frameworks/libsherpa-onnx-cxx-api.dylib": asMade(speech),
	}
	for name, p := range files {
		file := filepath.Join(app, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := standin.Write(file, p.bytes(), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return app
}

// sha256hex is the SHA-256 of data the way make builds it into a
// program.
func sha256hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// The app runs a tool only when it carries the tool's SHA-256, and the
// signing changes every tool. So the app is sealed carrying the sum of
// llama-server as signed, and no longer the one make built in, or every
// signed build refuses its tools.
//
// On the real disk: rcodesign's stand-in writes the files it signs.
func TestTheAppIsSealedWithTheSumsOfItsSignedTools(t *testing.T) {
	m := &fakeRcodesign{flags: flagRuntime, microphone: true}
	app := bundle(t)
	built := sha256hex(asMade(speech).bytes())
	if err := signerOf(m).signApp(app); err != nil {
		t.Fatal(err)
	}
	signed, err := os.ReadFile(filepath.Join(app, "Contents", "MacOS", "llama-server"))
	if err != nil {
		t.Fatal(err)
	}
	if now := sha256hex(signed); now == built {
		t.Fatal("the stand-in signed llama-server and left it as it was")
	}
	if !bytes.Contains(m.sealed, []byte("llama-server="+sha256hex(signed))) {
		t.Error("the app was sealed without the SHA-256 of llama-server as signed")
	}
	if bytes.Contains(m.sealed, []byte(built)) {
		t.Error("the app was sealed still carrying the SHA-256 of llama-server as make built it")
	}
	if !bytes.Contains(m.sealed, []byte("ffmpeg=,")) {
		t.Error("the sums around llama-server's moved")
	}
}

// An app that was not built with the SHA-256 of a tool it carries would
// refuse that tool, so it is not signed at all.
//
// On the real disk: rcodesign's stand-in writes the files it signs.
func TestAnAppWithoutTheSumOfItsToolIsNotSigned(t *testing.T) {
	m := &fakeRcodesign{flags: flagRuntime, microphone: true}
	err := signerOf(m).signApp(bundleOf(t, sha256hex([]byte("another llama-server"))))
	if err == nil || !strings.Contains(err.Error(), "SHA-256 of llama-server") {
		t.Errorf("signing it said %v", err)
	}
	if m.sealed != nil {
		t.Error("the app was signed all the same")
	}
}

// Every library and llama-server are signed before the app, each as its
// part of the app, with the hardened runtime, Apple's time stamp and the
// Developer ID, and only the app with the entitlements. The app is signed
// without signing again what lies in it, so a library kept as signed
// before stays as it was.
//
// On the real disk: rcodesign's stand-in writes the files it signs.
func TestTheAppIsSignedInsideOut(t *testing.T) {
	m := &fakeRcodesign{flags: flagRuntime, microphone: true}
	app := bundle(t)
	if err := signerOf(m).signApp(app); err != nil {
		t.Fatal(err)
	}
	var targets []string
	for i, c := range m.commands {
		target := c[len(c)-1]
		targets = append(targets, strings.TrimPrefix(target, app))
		for _, want := range [][]string{{"--p12-file", "developer-id.p12"}, {"--code-signature-flags", "runtime"}} {
			if i := slices.Index(c, want[0]); i < 0 || c[i+1] != want[1] {
				t.Errorf("%s was signed without %q: %q", target, want, c)
			}
		}
		if slices.Contains(c, "--timestamp-url") {
			t.Errorf("%s was signed without Apple's time stamp: %q", target, c)
		}
		last := i == len(m.commands)-1
		if slices.Contains(c, "--entitlements-xml-file") != last {
			t.Errorf("%s: entitlements %v", target, slices.Contains(c, "--entitlements-xml-file"))
		}
		if at := slices.Index(c, "--exclude"); last && (at < 0 || c[at+1] != "**") {
			t.Errorf("the app was signed so that rcodesign signs again what is in it: %q", c)
		}
		// Each part of the app as a part of it, never as what its name
		// or an Info.plist built into it says.
		if at := slices.Index(c, "--binary-identifier"); !last && (at < 0 || c[at+1] != codeIdentifier(target)) {
			t.Errorf("%s was not signed as %s: %q", target, codeIdentifier(target), c)
		}
	}
	want := []string{
		"/Contents/Frameworks/libonnxruntime.dylib",
		"/Contents/Frameworks/libsherpa-onnx-c-api.dylib",
		"/Contents/Frameworks/libsherpa-onnx-cxx-api.dylib",
		"/Contents/MacOS/llama-server",
		"",
	}
	if !slices.Equal(targets, want) {
		t.Errorf("signed %q, want %q", targets, want)
	}
}

// The certificate's password reaches rcodesign in a file only the user
// can read, never on its command line, where every process of the
// runner can read it, and the file is gone once the signing is over,
// also when it failed half way.
//
// On the real disk: harden writes the password to a file for rcodesign.
func TestThePasswordGoesInAFileThatIsGoneAfter(t *testing.T) {
	for _, failOn := range []string{"", "llama-server"} {
		m := &fakeRcodesign{flags: flagRuntime, microphone: true, failOn: failOn}
		err := signerOf(m).signApp(bundle(t))
		if (err != nil) != (failOn != "") {
			t.Fatalf("failing on %q said %v", failOn, err)
		}
		if len(m.passwords) == 0 {
			t.Fatal("rcodesign was given no password")
		}
		for _, p := range m.passwords {
			if p != "the password" {
				t.Errorf("the password file held %q", p)
			}
		}
		for _, c := range m.commands {
			if slices.ContainsFunc(c, func(a string) bool { return strings.Contains(a, "the password") }) {
				t.Errorf("the password is on the command line: %q", c)
			}
		}
		for _, f := range m.passwordFiles {
			if _, err := os.Stat(f); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("failing on %q left the password file %s: %v", failOn, f, err)
			}
		}
	}
}

// What rcodesign left is read back as the release check reads it, so an
// app it signed without the hardened runtime, ad hoc, as another app or
// without the microphone is refused here, before it is packed.
//
// On the real disk: rcodesign's stand-in writes the files it signs.
func TestAnAppSignedWrongIsRefused(t *testing.T) {
	cases := []struct {
		name       string
		flags      uint32
		microphone bool
		as, inner  string
		want       string
	}{
		{"without the hardened runtime", 0, true, "", "", "llama-server is not signed with the hardened runtime"},
		{"ad hoc", flagRuntime | flagAdhoc, true, "", "", "libonnxruntime.dylib is not signed with the hardened runtime"},
		{"without the microphone", flagRuntime, false, "", "", "signed without the microphone"},
		{"as another app", flagRuntime, true, "com.other.app", "", `ethertimes-app is signed as "com.other.app", not com.ethertimes.app`},
		{"llama-server as another app", flagRuntime, true, "", "com.other.app", `llama-server is signed as "com.other.app", not com.ethertimes.app.llama-server`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := signerOf(&fakeRcodesign{flags: c.flags, microphone: c.microphone, as: c.as, inner: c.inner}).signApp(bundle(t))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("signing it said %v, want %q", err, c.want)
			}
		})
	}
}

// Until build/team-id.txt names the user's team, a build stays signed ad hoc
// and the run says so. Once it does, a build without the certificate
// fails, never quietly.
//
// On the real disk: the team's file is a file.
func TestHardenGoesByTheTeamFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ETHERTIMES_DEVELOPER_ID", "")
	if err := harden([]string{"-zip", filepath.Join(dir, "app.zip"), "-team-file", filepath.Join(dir, "none.txt")}); err != nil {
		t.Errorf("with no team it said %v", err)
	}
	team := filepath.Join(dir, "team-id.txt")
	if err := os.WriteFile(team, []byte("TEAM123456\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := harden([]string{"-zip", filepath.Join(dir, "app.zip"), "-team-file", team})
	if err == nil || !strings.Contains(err.Error(), "ETHERTIMES_DEVELOPER_ID is not set") {
		t.Errorf("with a team and no certificate it said %v", err)
	}
}

// harden runs rcodesign only by the full path the workflow put it at
// after checking its SHA-256, and the programs it starts never inherit
// the secrets.
//
// On the real disk: the team file and the zip are files harden is
// handed by their paths, as the workflow hands them.
func TestHardenKeepsItsSecretsAndToolsToItself(t *testing.T) {
	for _, p := range []string{"rcodesign", "bin/rcodesign", ""} {
		if _, err := rcodesign(p); err == nil || !strings.Contains(err.Error(), "no full path") {
			t.Errorf("rcodesign at %q said %v", p, err)
		}
	}
	dir := t.TempDir()
	team := filepath.Join(dir, "team-id.txt")
	if err := os.WriteFile(team, []byte("TEAM123456\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ETHERTIMES_DEVELOPER_ID", "c2VjcmV0")
	t.Setenv("ETHERTIMES_DEVELOPER_ID_PASSWORD", "the password")
	err := harden([]string{"-zip", filepath.Join(dir, "app.zip"), "-team-file", team, "-rcodesign", "rcodesign"})
	if err == nil || !strings.Contains(err.Error(), "no full path") {
		t.Errorf("harden with rcodesign found through PATH said %v", err)
	}
	for _, k := range []string{"ETHERTIMES_DEVELOPER_ID", "ETHERTIMES_DEVELOPER_ID_PASSWORD"} {
		if _, set := os.LookupEnv(k); set {
			t.Errorf("%s is still in the environment the tools are started with", k)
		}
	}
}

// The root harden checks every signature against is Apple's own, the
// Apple Root CA of 2006 that every Developer ID certificate leads to,
// by the SHA-256 Apple publishes for it.
func TestTheAppleRootIsApplesOwn(t *testing.T) {
	sum := sha256.Sum256(appleRoot)
	if got := hex.EncodeToString(sum[:]); got != "b0b1730ecbc7ff4505142c49f1295e6eda6bcaed7e2c68c5be91b5a11001f024" {
		t.Errorf("apple-root-ca.cer has SHA-256 %s", got)
	}
	roots, err := appleRoots()
	if err != nil || roots == nil {
		t.Fatalf("Apple's root reads as %v", err)
	}
}

// teamChain is a root, an authority under it, and a certificate for
// signing code under that, given to team.
type teamChain struct {
	root, between, leaf *x509.Certificate
	betweenKey          *ecdsa.PrivateKey
}

func newTeamChain(t *testing.T, team string) teamChain {
	t.Helper()
	root, rootKey := certificate(t, "Apple Root CA", nil, nil)
	between, betweenKey := certificate(t, "Developer ID Certification Authority", root, rootKey)
	return teamChain{root: root, between: between, leaf: leafOf(t, team, between, betweenKey), betweenKey: betweenKey}
}

// leafOf is a Developer ID Application certificate given to team,
// signed by parent, marked the way Apple marks one.
func leafOf(t *testing.T, team string, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) *x509.Certificate {
	t.Helper()
	return leafMarked(t, team, parent, parentKey, true)
}

// leafEnds is when a certificate of leafOf ends.
var leafEnds = time.Date(2036, 1, 1, 0, 0, 0, 0, time.UTC)

// leafMarked is leafOf, with Apple's mark of a Developer ID Application
// certificate or without it.
func leafMarked(t *testing.T, team string, parent *x509.Certificate, parentKey *ecdsa.PrivateKey, marked bool) *x509.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "Developer ID Application: an invented developer (" + team + ")", OrganizationalUnit: []string{team}},
		NotBefore:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:     leafEnds,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
	}
	if marked {
		tmpl.ExtraExtensions = []pkix.Extension{{Id: developerIDApplication, Critical: true, Value: []byte{0x05, 0x00}}}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, &key.PublicKey, parentKey)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Once everything is signed, harden reads the certificates each program
// and the app are signed with, and takes them only when one is the
// user's team's, for signing code, under Apple's root: not only the
// string a code directory carries, which anybody can write.
//
// On the real disk: rcodesign's stand-in writes the files it signs.
func TestEverythingSignedIsCheckedAgainstTheTeam(t *testing.T) {
	good := newTeamChain(t, "TEAM123456")
	otherTeam := newTeamChain(t, "OTHER12345")
	notApples := newTeamChain(t, "TEAM123456")
	cases := []struct {
		name  string
		certs []*x509.Certificate
		want  string
	}{
		{"the team's", []*x509.Certificate{good.leaf, good.between}, ""},
		{"another team's", []*x509.Certificate{otherTeam.leaf, otherTeam.between}, "signed by no certificate of team TEAM123456"},
		{"under another root", []*x509.Certificate{notApples.leaf, notApples.between}, "is not Apple's"},
		{"without the authority between", []*x509.Certificate{good.leaf}, "is not Apple's"},
		{"not marked as a Developer ID Application", []*x509.Certificate{leafMarked(t, "TEAM123456", good.between, good.betweenKey, false), good.between},
			"is no Developer ID Application certificate"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var ders [][]byte
			for _, cert := range c.certs {
				ders = append(ders, cert.Raw)
			}
			m := &fakeRcodesign{flags: flagRuntime, microphone: true, certs: ders}
			d := signerOf(m)
			d.team = "TEAM123456"
			d.roots = x509.NewCertPool()
			d.roots.AddCert(good.root)
			err := d.signApp(bundle(t))
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Errorf("signing it said %v, want %q", err, c.want)
			}
		})
	}
	// Signed with no certificate at all, as ad hoc, it is refused too.
	d := signerOf(&fakeRcodesign{flags: flagRuntime, microphone: true})
	d.team, d.roots = "TEAM123456", x509.NewCertPool()
	if err := d.signApp(bundle(t)); err == nil || !strings.Contains(err.Error(), "carries no certificate") {
		t.Errorf("signing without a certificate said %v", err)
	}
}

// In publish.yml, harden reads the team from build/team-id.txt and checks
// everything against it. A file that names no team ID as Apple gives
// them stops it before the certificate is touched.
//
// On the real disk: the build's zip and the team's file are files.
func TestHardenChecksTheBuildAgainstTheTeamInTheFile(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "app.zip")
	team := filepath.Join(dir, "team-id.txt")
	chain := newTeamChain(t, "TEAM123456")
	roots := x509.NewCertPool()
	roots.AddCert(chain.root)
	for _, c := range []struct{ team, want string }{
		{"TEAM123456\n", ""},
		{"team123456\n", `"team123456" is no team ID`},
		{`T" or true` + "\n", `is no team ID`},
	} {
		if err := os.WriteFile(zipPath, zippedApp(t, bundle(t)), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(team, []byte(c.team), 0o644); err != nil {
			t.Fatal(err)
		}
		m := &fakeRcodesign{flags: flagRuntime, microphone: true, certs: [][]byte{chain.leaf.Raw, chain.between.Raw}}
		t.Setenv("ETHERTIMES_DEVELOPER_ID", "c2VjcmV0")
		err := hardenWith(m.sign, roots, []string{"-zip", zipPath, "-team-file", team})
		if c.want != "" {
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("team %q said %v, want %q", c.team, err, c.want)
			}
			if len(m.commands) > 0 {
				t.Errorf("team %q still ran %q", c.team, m.commands[0])
			}
			continue
		}
		if err != nil {
			t.Fatalf("team %q said %v", c.team, err)
		}
		if len(m.commands) != 5 {
			t.Errorf("signed %d times, want 4 programs and the app: %q", len(m.commands), m.signed())
		}
		// What is in the zip now is what was signed.
		if err := checkHardened(zipPath, "TEAM123456"); err != nil {
			t.Errorf("the signed zip reads as %v", err)
		}
	}
}

// zippedApp is the app in a zip, as builds.yml packs it.
//
// On the real disk: zipApp packs a folder into a file.
func zippedApp(t *testing.T, app string) []byte {
	t.Helper()
	out := filepath.Join(t.TempDir(), "app.zip")
	if err := zipApp(app, out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The signed app is packed again the way builds.yml packed it with
// ditto: the .app at the top, its folders and files under it, each with
// its mode, so the programs are still programs once the app unpacks
// them, and with the same bytes.
//
// On the real disk: zipApp packs a folder, and unpack writes one.
func TestTheSignedAppIsPackedAsTheBuildWas(t *testing.T) {
	app := bundle(t)
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte("plist"), 0o644); err != nil {
		t.Fatal(err)
	}
	packed := zippedApp(t, app)
	z, err := zip.NewReader(bytes.NewReader(packed), int64(len(packed)))
	if err != nil {
		t.Fatal(err)
	}
	if z.File[0].Name != appName+"/" || !z.File[0].Mode().IsDir() {
		t.Errorf("the zip starts with %q", z.File[0].Name)
	}
	for _, f := range z.File {
		if !insideApp(f.Name) {
			t.Errorf("%s lies outside the app", f.Name)
		}
		if f.Mode().IsDir() {
			continue
		}
		want := os.FileMode(0o644)
		if strings.Contains(f.Name, "/MacOS/") || strings.HasSuffix(f.Name, ".dylib") {
			want = 0o755
		}
		if f.Mode().Perm() != want {
			t.Errorf("%s is packed with mode %v, want %v", f.Name, f.Mode().Perm(), want)
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		on, err := os.ReadFile(filepath.Join(filepath.Dir(app), filepath.FromSlash(f.Name)))
		if err != nil || !bytes.Equal(got, on) {
			t.Errorf("%s is packed with other bytes: %v", f.Name, err)
		}
	}
	zipPath := filepath.Join(t.TempDir(), "app.zip")
	if err := os.WriteFile(zipPath, packed, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := unpack(zipPath, filepath.Join(t.TempDir(), "unpacked")); err != nil {
		t.Errorf("the packed app does not unpack: %v", err)
	}
}

// certificate is a certificate authority named name, signed by parent, or
// by itself when parent is nil.
func certificate(t *testing.T, name string, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: name},
		NotBefore:             time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:              time.Date(2036, 1, 1, 0, 0, 0, 0, time.UTC),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	if parent == nil {
		parent, parentKey = tmpl, key
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, &key.PublicKey, parentKey)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c, key
}

// The team goes into codesign's requirement as it is written, so only
// a team ID Apple could have given passes.
func TestATeamThatIsNoTeamIsRefused(t *testing.T) {
	for _, team := range []string{"TEAM12345", "team123456", `T" or true`, "TEAM1234567"} {
		if _, err := teamRequirement(team); err == nil {
			t.Errorf("%q was taken as a team", team)
		}
	}
	if r, err := teamRequirement("C4XN6QQPS9"); err != nil || r != `anchor apple generic and certificate leaf[subject.OU] = "C4XN6QQPS9"` {
		t.Errorf("the user's team gave %q, %v", r, err)
	}
}

// A program outside Contents/MacOS and the libraries of
// Contents/Frameworks is not signed by harden, so it is refused before
// the build is packed, whatever signature it came with.
//
// On the real disk: rcodesign's stand-in writes the files it signs.
func TestAProgramLeftUnsignedInTheAppIsRefused(t *testing.T) {
	app := bundle(t)
	extra := filepath.Join(app, "Contents", "Resources", "helper")
	if err := os.MkdirAll(filepath.Dir(extra), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := standin.Write(extra, devid(speech, "TEAM123456").bytes(), 0o755); err != nil {
		t.Fatal(err)
	}
	err := signerOf(&fakeRcodesign{flags: flagRuntime, microphone: true}).signApp(app)
	if err == nil || !strings.Contains(err.Error(), "helper is a program outside what harden signs") {
		t.Errorf("signing it said %v", err)
	}
}

// harden unpacks a branch's build on the runner that holds the Developer ID
// and the update key, and check refuses neither a name that leads out of
// the folder nor a link. So unpack is the one guard: every entry that is
// not a file or folder inside the .app is refused, and nothing lands
// outside the folder it unpacks to.
//
// On the real disk: unpack writes what it unpacks, and what is checked is
// that nothing landed beside its folder.
func TestABuildIsUnpackedOnlyInsideItsApp(t *testing.T) {
	cases := []struct {
		name string
		mode os.FileMode
		want string
	}{
		{appName + "/../x", 0o644, "lies outside"},
		{"/x", 0o644, "lies outside"},
		{"x", 0o644, "lies outside"},
		{appName + "/Contents/../../x", 0o644, "lies outside"},
		{appName + `\..\x`, 0o644, "lies outside"},
		{"Other.app/Contents/MacOS/x", 0o644, "lies outside"},
		{appName + "/Contents/link", os.ModeSymlink | 0o777, "is no file"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			var b bytes.Buffer
			w := zip.NewWriter(&b)
			good, err := w.Create(appName + "/Contents/Info.plist")
			if err == nil {
				_, err = good.Write([]byte("plist"))
			}
			if err != nil {
				t.Fatal(err)
			}
			h := &zip.FileHeader{Name: c.name, Method: zip.Store}
			h.SetMode(c.mode)
			bad, err := w.CreateHeader(h)
			if err == nil {
				_, err = bad.Write([]byte("../../escaped"))
			}
			if err == nil {
				err = w.Close()
			}
			if err != nil {
				t.Fatal(err)
			}
			zipPath := filepath.Join(dir, "app.zip")
			if err := os.WriteFile(zipPath, b.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			err = unpack(zipPath, filepath.Join(dir, "out", "unpacked"))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("unpacking %q said %v, want %q", c.name, err, c.want)
			}
			for _, where := range []string{dir, filepath.Join(dir, "out")} {
				entries, err := os.ReadDir(where)
				if err != nil {
					t.Fatal(err)
				}
				for _, e := range entries {
					if e.Name() != "app.zip" && e.Name() != "out" && e.Name() != "unpacked" {
						t.Errorf("unpacking %q wrote %s beside its folder", c.name, filepath.Join(where, e.Name()))
					}
				}
			}
		})
	}
}

// A Developer ID Application certificate as Apple really issues one, with
// its mark as a critical extension Go's own check does not know, is
// taken under Apple's real root and authority, as the team's it names
// and no other's, and only while it is good. The certificate is
// apple-codesign's own, from its test data, good from April 2021 to
// April 2026.
//
// On the real disk: the certificates are files of testdata.
func TestApplesRealDeveloperIDIsTaken(t *testing.T) {
	var certs []*x509.Certificate
	for _, f := range []string{"developer-id-application.cer", "developer-id-ca.cer"} {
		der, err := os.ReadFile(filepath.Join("testdata", f))
		if err != nil {
			t.Fatal(err)
		}
		c, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		certs = append(certs, c)
	}
	roots, err := appleRoots()
	if err != nil {
		t.Fatal(err)
	}
	good := time.Date(2023, 6, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		team string
		at   time.Time
		want string
	}{
		{"its team's", "MK22MZP987", good, ""},
		{"another team's", "TEAM123456", good, "signed by no certificate of team TEAM123456"},
		{"once it ran out", "MK22MZP987", time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), "is not Apple's"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := devID{team: c.team, roots: roots, at: c.at}.byTeam(certs)
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Errorf("it said %v, want %q", err, c.want)
			}
		})
	}
}

// A .p12 sealed the way OpenSSL 3 seals one by default, with AES and a
// SHA-256 MAC, is one rcodesign cannot read, and it would say only that
// the password is wrong. So harden says what is wrong before signing
// anything, and takes one sealed the way Keychain Access seals one. Both
// were made with openssl from a certificate made for the test.
//
// On the real disk: the .p12 files are files of testdata, and the team
// file and the zip are files harden is handed by their paths.
func TestAP12RcodesignCannotReadIsSaidSo(t *testing.T) {
	for _, c := range []struct{ file, want string }{
		{"legacy.p12", ""},
		{"aes.p12", "rcodesign cannot read"},
		{"developer-id-ca.cer", ""},
	} {
		data, err := os.ReadFile(filepath.Join("testdata", c.file))
		if err != nil {
			t.Fatal(err)
		}
		err = readableP12(data)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s said %v, want %q", c.file, err, c.want)
		}
	}
	aes, err := os.ReadFile(filepath.Join("testdata", "aes.p12"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	team := filepath.Join(dir, "team-id.txt")
	if err := os.WriteFile(team, []byte("TEAM123456\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(dir, "app.zip")
	if err := os.WriteFile(zipPath, zippedApp(t, bundle(t)), 0o644); err != nil {
		t.Fatal(err)
	}
	m := &fakeRcodesign{flags: flagRuntime, microphone: true}
	t.Setenv("ETHERTIMES_DEVELOPER_ID", base64.StdEncoding.EncodeToString(aes))
	err = hardenWith(m.sign, x509.NewCertPool(), []string{"-zip", zipPath, "-team-file", team})
	if err == nil || !strings.Contains(err.Error(), "Export it again from Keychain Access") {
		t.Errorf("harden with a .p12 sealed with AES said %v", err)
	}
	if len(m.commands) > 0 {
		t.Errorf("it still ran rcodesign %q", m.commands[0])
	}
}

// Apple's time-stamp server misses a request now and then, and one miss
// left a whole build unsigned, issue 198. A part whose time stamp
// failed once is signed again, after a pause as long as the failed try
// took. A second miss in a row, or any other failure, still fails.
//
// On the real disk: rcodesign's stand-in writes the files it signs.
func TestAPartIsSignedAgainWhenOnlyItsTimeStampFailed(t *testing.T) {
	for _, c := range []struct {
		name          string
		m             fakeRcodesign
		signs, pauses int
		fails         bool
	}{
		{"one miss", fakeRcodesign{missOn: "libonnxruntime.dylib", misses: 1}, 6, 1, false},
		{"one miss of the app", fakeRcodesign{missOn: ".app", misses: 1}, 6, 1, false},
		{"two misses", fakeRcodesign{missOn: "libonnxruntime.dylib", misses: 2}, 2, 1, true},
		{"another failure", fakeRcodesign{failOn: "libonnxruntime.dylib"}, 1, 0, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := c.m
			m.flags, m.microphone = flagRuntime, true
			d := signerOf(&m)
			at := time.Date(2026, 12, 17, 21, 40, 0, 0, time.UTC)
			d.now = func() time.Time { at = at.Add(3 * time.Second); return at }
			var pauses []time.Duration
			d.wait = func(p time.Duration) { pauses = append(pauses, p) }
			err := d.signApp(bundle(t))
			if (err != nil) != c.fails {
				t.Fatalf("signing gave %v, want failing %v", err, c.fails)
			}
			if len(m.commands) != c.signs {
				t.Errorf("rcodesign ran %d times, want %d: %q", len(m.commands), c.signs, m.signed())
			}
			if len(pauses) != c.pauses {
				t.Errorf("paused %d times, want %d", len(pauses), c.pauses)
			}
			for _, p := range pauses {
				if p != 3*time.Second {
					t.Errorf("paused %v, want the 3s the failed try took", p)
				}
			}
		})
	}
}

// A build is refused only for what is wrong with the build itself, which
// trying again finds again. A signing that broke for any other reason
// leaves no refusal, so publish.yml tries it again. Every failure but a
// missed time stamp was a refusal once, so a signer that broke for a
// moment, or a certificate not in place, gave the build up for good.
//
// On the real disk: the build's zip, the team's file and the refusal are files.
func TestOnlyWhatIsWrongWithTheBuildIsARefusal(t *testing.T) {
	chain := newTeamChain(t, "TEAM123456")
	roots := x509.NewCertPool()
	roots.AddCert(chain.root)
	whole := zippedApp(t, bundle(t))
	noProgram := bundle(t)
	if err := os.Remove(filepath.Join(noProgram, "Contents", "MacOS", appProgram)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		m       fakeRcodesign
		cert    string
		zip     []byte
		refused bool
	}{
		{"time stamp missed twice", fakeRcodesign{missOn: "libonnxruntime.dylib", misses: 2}, "c2VjcmV0", whole, false},
		{"rcodesign fails", fakeRcodesign{failOn: "libonnxruntime.dylib"}, "c2VjcmV0", whole, false},
		{"no certificate", fakeRcodesign{}, "", whole, false},
		{"a certificate that is not base64", fakeRcodesign{}, "?", whole, false},
		{"no zip on the disk", fakeRcodesign{}, "c2VjcmV0", nil, false},
		{"what is no zip", fakeRcodesign{}, "c2VjcmV0", []byte("no zip"), true},
		{"a build without the app's program", fakeRcodesign{}, "c2VjcmV0", zippedApp(t, noProgram), true},
		{"tools the app was not built with", fakeRcodesign{}, "c2VjcmV0", zippedApp(t, bundleOf(t, sha256hex([]byte("another")))), true},
		{"signed as another app", fakeRcodesign{as: "com.example.other"}, "c2VjcmV0", whole, true},
	} {
		dir := t.TempDir()
		zipPath, team, refusal := filepath.Join(dir, "app.zip"), filepath.Join(dir, "team-id.txt"), filepath.Join(dir, "refused.txt")
		for file, data := range map[string][]byte{zipPath: c.zip, team: []byte("TEAM123456\n")} {
			if data == nil {
				continue
			}
			if err := os.WriteFile(file, data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		m := c.m
		m.flags, m.microphone, m.certs = flagRuntime, true, [][]byte{chain.leaf.Raw, chain.between.Raw}
		t.Setenv("ETHERTIMES_DEVELOPER_ID", c.cert)
		if err := hardenWith(m.sign, roots, []string{"-zip", zipPath, "-team-file", team, "-refusal", refusal}); err == nil {
			t.Errorf("%s: the build passed", c.name)
		}
		if _, err := os.Stat(refusal); (err == nil) != c.refused {
			t.Errorf("%s: a refusal was left: %v, want %v", c.name, err == nil, c.refused)
		}
	}
}

// The check and the signing of the entry keep the same to it: a build
// they find something wrong with is refused, and one they could not read
// from the disk is not.
//
// On the real disk: the commands read the build's zip and write the refusal.
func TestABuildThatCouldNotBeReadIsNotRefused(t *testing.T) {
	dir := t.TempDir()
	team := filepath.Join(dir, "team-id.txt")
	zipped, broken := filepath.Join(dir, "app.zip"), filepath.Join(dir, "broken.zip")
	for file, data := range map[string][]byte{team: []byte("TEAM123456\n"), zipped: zippedApp(t, bundle(t)), broken: []byte("no zip")} {
		if err := os.WriteFile(file, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, command := range []struct {
		name string
		run  func([]string) error
		args []string
	}{
		{"check", check, nil},
		{"sign", sign, []string{"-team-file", team}},
	} {
		for _, c := range []struct {
			name, zip string
			refused   bool
		}{
			{"one not on the disk", filepath.Join(dir, "none.zip"), false},
			{"what is no zip", broken, true},
			// Signed ad hoc, with a llama-server that links what is not on its list.
			{"one with something wrong", zipped, true},
		} {
			refusal := filepath.Join(t.TempDir(), "refused.txt")
			if err := command.run(append([]string{"-zip", c.zip, "-refusal", refusal}, command.args...)); err == nil {
				t.Errorf("%s: %s passed", command.name, c.name)
			}
			if _, err := os.Stat(refusal); (err == nil) != c.refused {
				t.Errorf("%s: %s left a refusal: %v, want %v", command.name, c.name, err == nil, c.refused)
			}
		}
	}
}

// A signing without Apple's time stamp, the test on a Mac, has no time
// stamp to miss, so a failure that reads like one is not tried again.
//
// On the real disk: rcodesign's stand-in writes the files it signs.
func TestTheWarningSaysWhyTheTimeStampFailed(t *testing.T) {
	err := errors.New("rcodesign libonnxruntime.dylib: exit status 1\nerror: Time-Stamp Protocol error: HTTP error: error sending request")
	if got := stampLine(err); got != "error: Time-Stamp Protocol error: HTTP error: error sending request" {
		t.Errorf("warning says %q, want rcodesign's reason", got)
	}
}

func TestASigningWithoutATimeStampIsNotTriedAgain(t *testing.T) {
	m := fakeRcodesign{flags: flagRuntime, microphone: true, missOn: "libonnxruntime.dylib", misses: 1}
	d := signerOf(&m)
	d.timestamp = false
	d.wait = func(time.Duration) { t.Error("it paused to sign again") }
	if err := d.signApp(bundle(t)); err == nil {
		t.Error("a failed signing without a time stamp passed")
	}
	if len(m.commands) != 1 {
		t.Errorf("rcodesign ran %d times, want 1", len(m.commands))
	}
}
