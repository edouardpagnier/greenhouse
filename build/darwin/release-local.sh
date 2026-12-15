#!/bin/bash
# Publishes a version of Greenhouse on GitHub, built and signed on this Mac
# with the local certificate (see local-signing.sh), so that the app's
# updater accepts it: it only installs an app signed like itself.
#
#   release-local.sh build <version>     set the version, build, sign and zip
#   release-local.sh publish <version>   commit, tag, push and create the release
#
# Notes for the release come from NOTES (a file), or else the commits since the
# previous version.
set -euo pipefail
cd "$(dirname "$0")/../.."

version="${2:-}"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "usage: $0 build|publish <x.y.z>" >&2; exit 2; }
files=(build/config.yml build/darwin/Info.plist build/darwin/Info.dev.plist)
app=bin/Greenhouse.app

archive() {
  local archs arch
  archs=$(lipo -archs "$app/Contents/MacOS/greenhouse")
  case "$archs" in
    arm64) arch=arm64 ;;
    x86_64) arch=amd64 ;;
    *) arch=universal ;;
  esac
  echo "bin/Greenhouse-$version-$arch.zip"
}

build() {
  [ -z "$(git status --porcelain)" ] || { echo "commit or stash your changes first" >&2; exit 1; }
  ! git rev-parse -q --verify "refs/tags/v$version" > /dev/null || { echo "v$version already exists" >&2; exit 1; }
  sed -i '' -E "s/^(  version: )\"[^\"]*\"/\1\"$version\"/" build/config.yml
  for plist in build/darwin/Info.plist build/darwin/Info.dev.plist; do
    for key in CFBundleVersion CFBundleShortVersionString; do
      /usr/libexec/PlistBuddy -c "Set :$key $version" "$plist"
    done
    /usr/libexec/PlistBuddy -c "Set :CFBundleGetInfoString Greenhouse $version" "$plist"
  done
  wails3 task darwin:package:local
  codesign --verify --deep --strict "$app"
  [ "$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$app/Contents/Info.plist")" = "$version" ]
  local zip
  zip=$(archive)
  rm -f bin/Greenhouse-*.zip bin/Greenhouse-*.zip.sha256
  ditto -c -k --keepParent "$app" "$zip"
  (cd bin && shasum -a 256 "$(basename "$zip")" > "$(basename "$zip").sha256")
  echo "Built $zip. Try $app, then: $0 publish $version"
}

publish() {
  local zip
  zip=$(archive)
  [ -f "$zip" ] && [ -f "$zip.sha256" ] || { echo "run $0 build $version first" >&2; exit 1; }
  (cd bin && shasum -a 256 -c "$(basename "$zip").sha256" > /dev/null)
  [ "$(git branch --show-current)" = main ] || { echo "publish from main" >&2; exit 1; }
  [ -z "$(git status --porcelain -- . ':!'"${files[0]}" ':!'"${files[1]}" ':!'"${files[2]}")" ] || { echo "only the version may be uncommitted" >&2; exit 1; }
  gh auth status > /dev/null
  notes=$(mktemp) # global: the trap runs after this function returns
  trap 'rm -f "$notes"' EXIT
  if [ -n "${NOTES:-}" ]; then
    cp "$NOTES" "$notes"
  else
    local previous
    previous=$(git describe --tags --abbrev=0 --match 'v*' 2> /dev/null || true)
    git log --no-merges --format='- %s' ${previous:+"$previous"..}HEAD | head -40 > "$notes"
  fi
  git add "${files[@]}"
  git diff --cached --quiet || git commit -m "Release v$version"
  git tag -a "v$version" -m "Greenhouse $version"
  git push origin main "v$version"
  gh release create "v$version" "$zip" "$zip.sha256" --title "Greenhouse $version" --notes-file "$notes"
}

case "${1:-}" in
  build) build ;;
  publish) publish ;;
  *) echo "usage: $0 build|publish <x.y.z>" >&2; exit 2 ;;
esac
