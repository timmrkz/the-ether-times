# Installing what ethertimes needs

On a Mac, `make` does all of this page by itself, and `make check` shows
what is still missing. The steps below are the same work by hand, and
what Linux needs for the cloud sessions and CI, which build the app but
never run it.

## 1. A C compiler and Go

The speech recogniser is a native library, so building needs a C compiler
next to Go 1.27 or newer.

That library travels with the program rather than being found in the Go
module cache, which exists on no machine but the one that built it. Doing
that needs `install_name_tool` on a Mac, which comes with the command line
tools, and `patchelf` on Linux.

| System | Commands |
| --- | --- |
| macOS | `xcode-select --install` and `brew install go` |
| Debian, Ubuntu | `sudo apt install build-essential patchelf`, and Go 1.27 from go.dev, since the distribution's Go is older |

## 2. llama-server

The stories are judged and drafted by a language model running
on the Mac through llama.cpp's `llama-server`. `make` builds one from
source and puts it in `bin/` beside the app, the only place the app takes
it from. `make llama` builds it again from scratch. Why it is built this
way is in [PACKAGING.md](PACKAGING.md).

## 3. The models

The app fetches its four models from Settings, the way a person using it
gets them, into `~/.ethertimes/models`. `make models` fetches the same four
from a terminal. The app collects nothing before the language, the
embedding and the reading model are there, and dictates once the speech
model is.

- The language model is Google's Gemma 4 26B A4B in its official 4-bit
  version, a 14.4 GB download that needs about 18 GB of free memory while
  it runs.
- The embedding model, Qwen3 Embedding 0.6B, 639 MB, says which items tell
  the same news.
- The reading model, MiniLM SQuAD2, 133 MB to download, marks the words of a
  sentence that answer a question of research.
- The speech model, for dictation, is NVIDIA's Parakeet TDT 0.6B v3,
  about 670 MB to download and on disk. It covers 25 European
  languages, German and English among them.

## 4. The interface

The app needs the system web view, which macOS already has. Linux needs
the development packages for it:

```
sudo apt install libgtk-4-dev libwebkitgtk-6.0-dev
```

Building the interface needs the Node.js major the `FROM node:` line of
`docker/ci/Dockerfile` names, the one CI tests the app with, and make
stops before the interface on any other: `brew install node` on a Mac
while Homebrew's `node` is that major, and on Linux Node from
nodejs.org.

## 5. The keys

The app reads X, Exa and Farcaster through Neynar, follows links to
GitHub, and publishes through Ghost, with a key each. They go into Settings, which keeps each in
a file of its own in the app's folder, readable only by you. A variable of the environment
stands in for a key while none is saved, `ETHERTIMES_GITHUB_TOKEN` for
GitHub, and the other names are in `internal/keys/keys.go`. Settings says
where each key is made.

Ghost takes a staff access token, at the foot of your own profile in Ghost
Admin, and the address of that admin, which ends in `ghost.io`. Typed on
Ghost's tile, your own domain does too: the app asks it once, with no
token, for the `ghost.io` address behind it and keeps that. The key of
an integration does not do: it cannot say whose it is, and a test goes to
you. The token can do what you can do on the site, so make a new one
there, which ends the old one, when it may have been seen. Then switch
Ghost on under Publish to.

The brief starts with its lead story and the subject says its day, so in
Ghost Admin, under Settings, Newsletters, switch off the newsletter's own
header: its title, its name and icon, the post's title, the feature image
and the links to comments. Every post on the site names its author, the
person whose token it is. For no person's name there, change the full name
in that profile to the publication's.
Do it before the first brief goes out, and send a test to see it. A test
goes out as the brief does, to one subscriber alone, with `Test of` before
its subject, which keeps it apart from the brief in Gmail. So the address
in Send tests to on Ghost's tile, or while that is empty the one you sign
in to Ghost with, has to subscribe to your site.
The head of the preview says where the test went and, about five minutes
later, whether it was delivered. One the inbox refused says why in a toast.
Delivered and not to be seen, it lies with the spam. Ghost shows the last
test among its posts, as an email that is not on the site.

## 6. Before the first build

The build needs Go's C support switched on. Go switches it off by itself
when it finds no C compiler, and the build then fails with "build
constraints exclude all Go files" for a `sherpa-onnx-go` package. Check
with `go env CGO_ENABLED`, which must print `1`. If it prints `0`,
install the compiler from step 1, or clear a saved setting with
`go env -u CGO_ENABLED`.

The same shows up in an editor on its own. VS Code's Go extension runs the
language server with its own environment, so it can have C support off
while your terminal has it on. `asr.go` is then full of red, and `make` in
the terminal works. The repository carries `.vscode/settings.json` with
`CGO_ENABLED=1` for that reason. After pulling it, run "Go: Restart
Language Server" from the command palette.
