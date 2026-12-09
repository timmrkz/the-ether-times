#!/bin/sh
# Everything this machine needs to build and run ethertimes, installed
# where it is missing.
#
#   scripts/tools.sh [LLAMA_DIR]
#
# make calls this on every build, so it has to cost nothing when there is
# nothing to do: every check below is a command -v or a file test, and no
# package manager is reached for unless something is actually missing.
#
# On macOS it uses Homebrew. Elsewhere it says what to install, because
# those need administrator rights, and docs/INSTALL.md has the commands.
#
# It never downloads a model. The app fetches the speech model and the
# language model itself, on first run, which is what a customer does and
# so is what this machine should do too.
set -e
SYSTEM=$(uname -s 2>/dev/null)
LLAMA_DIR=${1:-.build/llama}

if [ "$SYSTEM" != Darwin ]; then
	# Nothing to say when nothing is missing, because make calls this every
	# time and a line that is always there is a line nobody reads.
	if ! command -v go >/dev/null 2>&1 || ! command -v npm >/dev/null 2>&1; then
		echo "On this system, install the tools as docs/INSTALL.md describes."
		echo "make check shows what is missing."
	fi
	exit 0
fi

# What is missing, gathered first, so Homebrew is started once or not at
# all rather than once per tool.
missing=""
want() { command -v "$1" >/dev/null 2>&1 || missing="$missing $2"; }
want go go
want npm node
# What building our own llama-server needs, meson, ninja,
# pkg-config and cmake, comes from requirements.txt at the versions it
# pins, put in .build/tools by scripts/build-tools.sh as each build starts,
# and not from Homebrew, which has only its newest, #591. Their
# environment needs a Python of 3.10 or newer, and the one macOS brings is
# 3.9, so Homebrew brings one. llama.cpp itself is not installed from
# Homebrew any more: a customer has no Homebrew, so the llama-server that
# has to work is the one we build and ship, and the way to find out
# whether it works is to run that one every day.
[ -x /opt/homebrew/bin/python3 ] || [ -x /usr/local/bin/python3 ] || missing="$missing python"

if [ -n "$missing" ]; then
	if ! command -v brew >/dev/null 2>&1; then
		echo "These are missing and Homebrew is not here to install them:$missing"
		echo "Homebrew is at https://brew.sh, or see docs/INSTALL.md."
		exit 1
	fi
	xcode-select -p >/dev/null 2>&1 || {
		echo "Installing the command line tools"
		xcode-select --install
	}
	for formula in $missing; do
		echo "Installing $formula"
		brew install "$formula"
	done
fi

# The llama-server ethertimes ships, built from source from llama.cpp,
# which is MIT. It takes minutes and happens once for each version: after
# that the file is there and this is a file test and a checksum.
#
# They are built here rather than by hand because what is run every day has
# to be what a customer runs. A build that fails stops make. The app takes
# no tool from the search path, so a broken build never looks like a
# working one with somebody else's tool in it.
#
# A tool is built again when the script that builds it is not the one it
# was built with, which is what raising a pin is. It used to be built only
# when it was missing, so a Mac that pulled a new pin went on with the old
# tool and said nothing. Which script built it is in built beside it, a
# checksum of the file, which costs a read of one small file.
#
# A build that did not work is not tried again on every make. That would be
# minutes of nothing before every build, for as long as it stays broken. It
# is tried again the moment the script that does it changes, and make
# llama always tries again whatever happened.
build_tool() {
	name=$1 dir=$2 script=$3 target=$4
	recipe=$(cksum "$script" | cut -d' ' -f1)
	if [ -x "$dir/bin/$name" ] && [ "$(cat "$dir/built" 2>/dev/null)" = "$recipe" ]; then
		return 0
	fi
	if [ -x "$dir/bin/$name" ]; then
		echo "$script has changed since the $name ethertimes ships was built."
		rm -rf "$dir"
	fi
	if [ "$(cat "$dir/failed" 2>/dev/null)" = "$recipe" ]; then
		echo "The $name ethertimes ships did not build last time, and no other is used."
		echo "Try it again with: make $target"
		exit 1
	fi
	echo "Building the $name ethertimes ships. This takes several minutes, once."
	if sh scripts/build-tools.sh --then sh "$script" "$dir"; then
		rm -f "$dir/failed"
		echo "$recipe" >"$dir/built"
		return 0
	fi
	mkdir -p "$dir"
	echo "$recipe" >"$dir/failed"
	echo
	echo "The $name build did not work, and no other is used. Try it again with: make $target"
	exit 1
}
build_tool llama-server "$LLAMA_DIR" scripts/build-llama.sh llama
