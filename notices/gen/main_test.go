package main

import (
	"testing"

	"github.com/spf13/afero"
)

// A Go module's notice carries the version and the text of the module the
// build really uses, and one under a licence nobody allowed stops the
// build.
func TestAModuleIsNoticedAsTheBuildHasIt(t *testing.T) {
	fsys := afero.NewMemMapFs()
	write := func(path, body string) {
		if err := afero.WriteFile(fsys, path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("/cache/zerolog@v1.35.1/LICENSE", "Permission is hereby granted, free of charge, to any person")
	write("/cache/sherpa@v1.13.8/LICENSE", "Apache License\n  Version 2.0, January 2004")
	write("/cache/gpl@v1.0.0/COPYING", "GNU GENERAL PUBLIC LICENSE Version 3")

	n, sources, err := moduleNotice(fsys, module{"github.com/rs/zerolog", "v1.35.1", "/cache/zerolog@v1.35.1"})
	if err != nil {
		t.Fatal(err)
	}
	if n.Version != "1.35.1" || n.Licence != "MIT" || n.Part != partApp || len(sources) != 1 {
		t.Errorf("zerolog noticed as %+v with %d texts", n, len(sources))
	}
	n, _, err = moduleNotice(fsys, module{"github.com/k2-fsa/sherpa-onnx-go", "v1.13.8", "/cache/sherpa@v1.13.8"})
	if err != nil || n.Part != partSpeech || n.Licence != "Apache-2.0" {
		t.Errorf("the speech bindings noticed as %+v, %v", n, err)
	}
	if _, _, err := moduleNotice(fsys, module{"example.com/gpl", "v1.0.0", "/cache/gpl@v1.0.0"}); err == nil {
		t.Error("a module under the GPL was let in")
	}
	if _, _, err := moduleNotice(fsys, module{"example.com/gone", "v1.0.0", ""}); err == nil {
		t.Error("a module that is not in the cache was let in")
	}
}

// An npm package is noticed from the folder the bundle took it from, so a
// copy one package carries in its own node_modules is named for itself,
// at its own version. The Wails runtime, published without a licence
// file, has the Wails module's text, and is refused at any other version.
func TestAPackageIsNoticedFromTheFolderTheBundleTookItFrom(t *testing.T) {
	fsys := afero.NewMemMapFs()
	write := func(path, body string) {
		if err := afero.WriteFile(fsys, path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("/f/node_modules/bits-ui/package.json", `{"name": "bits-ui", "version": "2.20.0", "license": "MIT"}`)
	write("/f/node_modules/bits-ui/LICENSE", "MIT, bits-ui")
	write("/f/node_modules/bits-ui/node_modules/@floating-ui/dom/package.json", `{"name": "@floating-ui/dom", "version": "2.0.0", "license": "MIT"}`)
	write("/f/node_modules/bits-ui/node_modules/@floating-ui/dom/LICENSE", "MIT, floating-ui")
	write("/f/node_modules/@wailsio/runtime/package.json", `{"name": "@wailsio/runtime", "version": "3.0.0-beta.23", "license": "MIT"}`)
	write("/cache/wails/LICENSE", "MIT, Wails")
	write("/f/node_modules/copyleft/package.json", `{"name": "copyleft", "version": "1.0.0", "license": "GPL-3.0-only"}`)
	write("/f/node_modules/copyleft/LICENSE", "GPL")

	wails := module{Path: wailsModule, Version: "v3.0.0-beta.23", Dir: "/cache/wails"}
	n, sources, err := packageNotice(fsys, "/f", "node_modules/bits-ui/node_modules/@floating-ui/dom", wails)
	if err != nil {
		t.Fatal(err)
	}
	if n.Name != "@floating-ui/dom" || n.Version != "2.0.0" || n.Part != partScreen || string(sources["npm-floating-ui-dom.txt"]) != "MIT, floating-ui" {
		t.Errorf("the nested copy noticed as %+v with %q", n, sources)
	}
	n, sources, err = packageNotice(fsys, "/f", "node_modules/@wailsio/runtime", wails)
	if err != nil || string(sources["npm-wailsio-runtime.txt"]) != "MIT, Wails" {
		t.Errorf("the Wails runtime noticed as %+v with %q, %v", n, sources, err)
	}
	wails.Version = "v3.0.0-beta.24"
	if _, _, err := packageNotice(fsys, "/f", "node_modules/@wailsio/runtime", wails); err == nil {
		t.Error("a Wails runtime of another version than Wails was let in")
	}
	if _, _, err := packageNotice(fsys, "/f", "node_modules/copyleft", wails); err == nil {
		t.Error("a package under the GPL was let in")
	}
}

// Every module the programs compile, on each system they ship on, is under
// a licence the app may ship, with its text where the build reads it. The
// build checks only the system it builds for, so this is where Windows is
// checked.
//
// On the real disk: what is read is the Go module cache, where go keeps
// the modules the programs compile.
func TestEveryModuleTheProgramsCompileMayShip(t *testing.T) {
	t.Parallel()
	for _, goos := range []string{"darwin", "linux", "windows"} {
		modules, err := compiled("../..", goos)
		if err != nil {
			t.Fatalf("%s: %v", goos, err)
		}
		for _, m := range modules {
			if _, _, err := moduleNotice(afero.NewOsFs(), m); err != nil {
				t.Errorf("%s: %v", goos, err)
			}
		}
	}
}
