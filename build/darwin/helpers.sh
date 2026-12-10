#!/bin/bash
# Builds the speech recognition programs that go next to the app:
#
#   helpers.sh <folder>    copy them there, building them first if needed
#
# They are kept in build/.cache: whisper.cpp only changes with its revision.
set -euo pipefail
cd "$(dirname "$0")/../.."

revision=96ec4d9823e9d0211944172da35f9f29134af990 # whisper.cpp v1.9.6
cache=build/.cache
whisper="$cache/greenhouse-whisper-$revision"
speech="$cache/greenhouse-speech"
mkdir -p "$cache" "$1"

if [ ! -x "$whisper" ]; then
  cmake=${CMAKE:-cmake}
  command -v "$cmake" > /dev/null || { echo "cmake is needed to build whisper.cpp: brew install cmake" >&2; exit 1; }
  src=$(mktemp -d)
  trap 'rm -rf "$src"' EXIT
  # The revision is a hash of the content: nothing else can come instead.
  git init -q "$src/whisper"
  git -C "$src/whisper" fetch -q --depth 1 https://github.com/ggml-org/whisper.cpp "$revision"
  git -C "$src/whisper" checkout -q FETCH_HEAD
  # GGML_NATIVE=OFF: runs on other Macs than this one too.
  "$cmake" -S "$src/whisper" -B "$src/build" -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF \
    -DCMAKE_OSX_DEPLOYMENT_TARGET=13.3 -DGGML_NATIVE=OFF -DGGML_OPENMP=OFF \
    -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_SERVER=OFF > /dev/null
  "$cmake" --build "$src/build" --target whisper-cli -j "$(sysctl -n hw.ncpu)" > /dev/null
  strip -x "$src/build/bin/whisper-cli" -o "$whisper.new"
  mv "$whisper.new" "$whisper"
fi
cp "$whisper" "$1/greenhouse-whisper"

if [ ! -x "$speech" ] || [ build/darwin/speech/main.swift -nt "$speech" ]; then
  # Needs the macOS 26 SDK. Without it the app only offers Whisper.
  swiftc -O -swift-version 5 -target "$(uname -m)-apple-macos26.0" build/darwin/speech/main.swift -o "$speech" ||
    { rm -f "$speech"; echo "warning: built without the speech recognition of macOS" >&2; }
fi
[ ! -x "$speech" ] || cp "$speech" "$1/greenhouse-speech"
