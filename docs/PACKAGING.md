# Packaging and shipping

How ethertimes becomes an app on a Mac, and the reasoning behind it, so a
decision does not have to be made twice. How a build reaches the Mac and
updates itself is in [UPDATES.md](UPDATES.md).

## What is already solved

There is no JavaScript to ship. `cmd/ethertimes-app/main.go` embeds the
built interface with `go:embed`, so the Svelte app is inside the binary.
Nothing needs Node at runtime, and the webview is the system's own, WebKit
on a Mac. That is the whole reason for Wails.

## Decided

### 1. macOS on Apple silicon only

It is the machine the app is made for and tested on. A local model runs
from memory, and an Intel Mac has neither the memory nor the speed for it.
Building for one would cost every binary twice, an x86_64 half of
llama-server as well as of the app, and a second runner to build them on.

So everything is arm64. The `.app` is not a universal binary.

### 2. No model ships

The language model is a 14.4 GB download that wants about 18 GB of free
memory, and the speech model is 670 MB. Neither belongs in an app that
updates itself with every pull request. The app fetches both from
Settings, once, into `~/.ethertimes/models`, and says what each costs to
fetch before anything starts. The embedding model, 639 MB, which groups
items by meaning and sets aside the items not about crypto, is fetched the same way into
`~/.ethertimes/models/embedding`, a folder of its own, so the language
model is still the only model file in the models folder. The reading model, 133 MB, which
marks the words of a sentence that answer a question, goes into
`~/.ethertimes/models/reading` the same way. Its maker publishes no file llama-server
reads, so the app checks the maker's by its SHA-256, makes one of 68 MB of it, and
checks that too, see `engine/reader/gguf.go`. A download nobody agreed to is a download
nobody wanted.

The language model comes with a helper, 462 MB, in
`~/.ethertimes/models/helper`: a small model that guesses the next words,
which the language model checks several at a time, so it writes faster and
writes the same, see `engine/helper.go`. A new download brings both. A Mac
that has the language model already is offered the helper alone, by the
same Download in Settings, and until then judges and writes as before. A
Mac without the memory for it, about 32 GB, is not offered it.

### 3. llama-server is built by us and shipped beside the app

`scripts/build-llama.sh` builds llama-server from llama.cpp at a pinned
commit, checked before the build, and reads the finished binary back: it
stops if the binary names a library from the machine that built it. That
check found a real leak in the app this one began as, a llama-server that
named the build machine's OpenSSL. `make` puts it in `bin/`, and a
published build puts it in `Contents/MacOS/`, the only places the app
takes it from, never the search path.

## The words, because three of them get mixed up

**Bundle** is a noun on macOS, not a verb. `The Ether Times.app` is a
folder that Finder draws as one icon, holding `Contents/MacOS/`,
`Contents/Frameworks/` and `Contents/Info.plist`. It is not an archive and
nothing unpacks it. It **is** the application.

That collides with what Vite does to the interface, which here is
**building the interface**, into `cmd/ethertimes-app/dist/app/`.
**Bundler** is a JavaScript word and is not used for shipping at all.

**Nothing is ever compiled on a Mac that runs the app** but the user's
own, with `make`. Every later build arrives through Updates, built and
signed in CI.

## What is where

| Piece | Who builds it | Ends up |
| --- | --- | --- |
| The app, interface embedded | us | `Contents/MacOS/` |
| sherpa-onnx and onnxruntime | k2-fsa, their release without speech synthesis, because the one in the Go module carries espeak-ng, which is GPL 3. We copy and sign again, see [THIRD_PARTY.md](THIRD_PARTY.md#the-speech-library-without-speech-synthesis) | `Contents/Frameworks/` |
| llama-server | us, from llama.cpp, MIT | `Contents/MacOS/` |
| Licence notices | us, from `notices/`, see [THIRD_PARTY.md](THIRD_PARTY.md) | built into the app, and beside llama-server |
| The speech model and the language model | NVIDIA and Google, we never touch them | `~/.ethertimes/models/`, fetched from Settings |
| The settings, the briefs, the log of decisions and the keys | the app | `~/Library/Application Support/The Ether Times` |

## The libraries travel with the program

sherpa-onnx ships shared libraries, and its cgo directive writes the Go
module cache into the executable as the place to find them. Nobody else
has that folder, so a program built that way runs only on the machine
that built it.

`ethertimes-release carry-libs`, `carry.go` in `internal/appbuild`, copies
the libraries beside the program and points the program at them. It runs
on every build, not only when packaging, so what runs every day is what is
shipped.

On a Mac the libraries already call themselves
`@rpath/libsherpa-onnx-c-api.dylib`, so the whole question is the rpath.
`carry-libs` adds the folder the libraries are really in, deletes the
module cache rpath with `install_name_tool -delete_rpath`, and its check,
`carry-libs -verify`, resolves each `@rpath/` library against each rpath
by hand. It fails if one cannot be found or if any rpath names the module
cache. `otool -L` is no check for this: it lists what a program needs,
not where it looks, and a check built on it once passed on every build
while the rewriting did nothing.

On Linux, where CI builds the app but never runs it, the libraries sit
beside the binary with the runpath set to `$ORIGIN`, which needs
`patchelf`.

## The icon

One file: `build/icon.png`, square, 1024 by 1024, with transparency. That
is the only thing anybody ever changes. `scripts/make-icon.sh` turns it
into the `.icns` the bundle carries, with `sips` and `iconutil`, which are
on every Mac. The `.icns` is build output and is not in the repository.

An `.icns` holds the same artwork at ten sizes, from 16 to 1024, and macOS
picks which one the Dock, Finder, Spotlight and the switcher each get.

A macOS app icon's rounded square fills about 824 of the 1024, centred,
and the rest is left for the shadow the system draws. An icon that fills
its square comes out larger than every icon next to it in the Dock.
`build/icon.png` is on that grid. macOS 26 keeps a legacy `.icns` in its
own shape rather than masking it, so the grid is right.

The artwork is flat and stays flat. The Dock on macOS 26 draws a bright
rim along the top and shades off towards the bottom, so the icon reads as
a lit object. That depth belongs to macOS, and none of it is in the file.

`build/icon-full-bleed.png` is the same artwork filling the whole square,
which is what a web favicon wants, because it does not inset the way macOS
does.

## How the building works

`make` calls `go build` directly and `ethertimes-release` assembles the
bundle. Wails' own `build/` folder of Taskfiles is not used.

**Cross-compiling is not possible.** cgo rules it out, through sherpa-onnx,
through the `_darwin` files linking Cocoa, and through Wails itself. A Mac
build is made on a Mac, and signing needs one anyway.

Signing is inside-out. Every nested binary is signed first, each dylib and
llama-server, and the app around them last.

## Who builds the disk image

Nobody yet. The first download for somebody other than the user will be
a release job on a tag, on a Mac runner:

| Step | What happens |
| --- | --- |
| 1 | Build the interface, then the app for arm64 |
| 2 | Assemble the `.app`: `Info.plist`, the icon, the speech libraries into `Contents/Frameworks/`, llama-server into `Contents/MacOS/` and the licence texts into `Contents/Resources/`, because codesign takes anything in `Contents/MacOS/` for code |
| 3 | Sign inside-out with the Developer ID, with the hardened runtime |
| 4 | Make the `.dmg`, the `.app` beside a shortcut to Applications |
| 5 | Send it to Apple to notarise, and staple the ticket to it |

Steps 1 to 3 are what every build to update to already does, see
[UPDATES.md](UPDATES.md).

## Signing on macOS, and what entitlements are

An entitlement is a key and a value baked into the code signature. It is
not a file the app reads. The system enforces it and changing one means
signing again.

Two things share the word and only one of them is ours:

- **App Sandbox** confines an app to a container. It is required for the
  Mac App Store, and we are not going there.
- **The hardened runtime** is required for notarisation. This one is ours.

Under the hardened runtime an entitlement is mostly permission to
**switch a protection back off**, not permission to do something.

| Protection | What it stops | What we need |
| --- | --- | --- |
| Library validation | loading a library signed by another team | nothing. We sign the speech libraries ourselves |
| Unsigned executable memory, and JIT | memory that is writable and executable at once | nothing |
| `DYLD_*` variables | they are ignored | nothing |

Starting another program is not one of the things it restricts, so
running llama-server needs no entitlement.

The microphone is the one place a prompt needs an entitlement. Under the
hardened runtime an app that opens the microphone needs
`com.apple.security.device.audio-input` as well as
`NSMicrophoneUsageDescription`, or macOS hands it silence without asking.
Dictation records, so `ethertimes-release harden` signs every build to
update to with the Developer ID, the hardened runtime and
`build/entitlements.plist`, see The Developer ID in
[UPDATES.md](UPDATES.md). A build made with `make` keeps its ad hoc
signature, with no hardened runtime, and needs nothing.

Dictate asks macOS before it opens the microphone, with
`AVAudioApplication` from AVFAudio, in
`cmd/ethertimes-app/microphone_darwin.go`. When macOS has no answer
yet, it shows its prompt and the recording waits for the answer. When
the answer was no, Dictate records nothing and says so at once. macOS
asks an app only once and no app can make it ask again, so a Dictate
after an earlier no opens System Settings at Privacy & Security,
Microphone, where one switch allows it. The app asks for macOS's answer
once as it starts, without a prompt, because in the first run of a new
build the answer took 1.9 to 3.4 s and the first Dictate waited for it. macOS 13 has no `AVAudioApplication`, so there Core Audio asks by
itself as it opens, and a no shows as a recording of nothing but zeros.
A build made on the Mac is signed ad hoc, so macOS may not match an
answer given to another build. To forget the answer and be asked again
at the next Dictate, run `tccutil reset Microphone com.ethertimes.app`
in Terminal and open the app again.

The other prompt is the Desktop, where Report a Problem puts a report.
The words of both prompts come from the purpose strings in `Info.plist`,
in `internal/appbuild/bundle.go`.

## Still open

- **Notarisation**, for the first download by somebody other than the
  user. Builds that arrive through Updates need none, because the app
  downloads them itself and no quarantine flag is set.
- **WebKit's own settings.** The app reaches three settings of WebKit that
  are not Apple's public API, all in `cmd/ethertimes-app/refresh_darwin.go`:
  `_features` with `_setEnabled:forFeature:`, which lets the page update at
  the screen's own rate, `_setWindowOcclusionDetectionEnabled:`, which
  keeps a covered app drawn, and the web view's `drawsBackground`, which
  stops it painting white behind the page. Each is asked for by name, and
  the log says when a WebKit no longer has it. That is fine outside the
  App Store, which refuses an app that calls WebKit's own API.
  Beside them it registers values for three of WebKit's settings by their
  names, in `cmd/ethertimes-app/spelling_darwin.go`, which put a line under
  a misspelled word and a wrong sentence.
