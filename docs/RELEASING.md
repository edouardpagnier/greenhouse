# Releasing

## Without a certificate

`wails3 package` builds `bin/Greenhouse.app` with an ad-hoc signature, which
is enough to try it on the Mac that built it. On another Mac, Gatekeeper
blocks a downloaded copy. An ad-hoc signature identifies one exact build:
macOS asks for the microphone and system audio again after each update.

`wails3 task darwin:package:dmg` makes a disk image of that same app.

## With a certificate of your own Mac

A free, self-signed certificate avoids that on the Mac where it was made. Once:

```sh
build/darwin/local-signing.sh create
```

Then build with `wails3 task darwin:package:local`. macOS asks for access to
"Greenhouse signing keychain": choose *Allow*, not *Always Allow*.

The key is in its own keychain, `greenhouse-signing`, locked except while
signing. Its password is random and kept in the login keychain, readable only
with your agreement. Whoever gets this key can sign a program that inherits
Greenhouse's permissions on this Mac. No trust setting is changed: the
certificate is worth nothing elsewhere. To remove it all:

```sh
security delete-keychain greenhouse-signing.keychain-db
security delete-generic-password -s "Greenhouse signing keychain"
```

## Publishing a version

The app updates itself from the GitHub releases (Settings › Version), and only
installs an app signed with the same certificate as itself. Releases are
therefore built and signed on the Mac that has the certificate, not by
GitHub Actions: the key never leaves this Mac.

```sh
build/darwin/release-local.sh build 0.2.0    # sets the version, builds, signs, zips
# try bin/Greenhouse.app
build/darwin/release-local.sh publish 0.2.0  # commits the version, tags, pushes, creates the release
```

`build` needs a clean working tree. It writes the version in
`build/config.yml` and both plists of `build/darwin`, and makes
`bin/Greenhouse-<version>-<arch>.zip` with its `.sha256`, the names the
updater looks for (`arm64`, `amd64` or `universal`). `publish` needs `gh`,
signed in; the notes are the commits since the previous version, or the file
given in `NOTES`.

A copy signed otherwise (ad hoc, or a Developer ID later) cannot update a copy
signed with the local certificate: install it by hand once.

## Signed and notarized

This needs a paid Apple Developer account. Once:

1. Create a **Developer ID Application** certificate (Xcode, or
   developer.apple.com) and install it in the keychain. Check with
   `security find-identity -v -p codesigning`.
2. Store the notarization credentials in the keychain. The command asks for
   the Apple ID, an app-specific password and the team ID:

   ```sh
   xcrun notarytool store-credentials greenhouse
   ```

Then, for each release:

1. Set the version in `build/config.yml` and in both plists of `build/darwin`.
2. Build, sign, notarize and staple the app, then its disk image:

   ```sh
   wails3 task darwin:release IDENTITY="Developer ID Application: …" PROFILE=greenhouse
   ```

3. `bin/Greenhouse.dmg` runs on Apple silicon and Intel, macOS 13 or later.

The certificate, the password and the team stay in the keychain: never write
them in the repository.

Notarization requires the hardened runtime. Greenhouse has one entitlement,
the microphone (`build/darwin/entitlements.plist`): macOS attributes what
`claude` asks for to the app that runs it.

## Icon

`build/appicon.svg` is the source of `build/appicon.png` (1024 px, transparent
around the tile), and `build/darwin/dmg-background.svg` that of the disk image
background. Export the PNG after a change; the build makes the `.icns` and
`.ico` files from it.
