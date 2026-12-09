# Releasing

## Without a certificate

`wails3 package` builds `bin/Greenhouse.app` with an ad-hoc signature, which
is enough on the Mac that built it. On another Mac, Gatekeeper blocks a
downloaded copy, and macOS may ask for permissions again after each
update, since an ad-hoc signature does not identify the developer.

`wails3 task darwin:package:dmg` makes a disk image of that same app.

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
