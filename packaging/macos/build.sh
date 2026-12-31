#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
[[ $(uname -s) == Darwin ]] || { echo "Requires macOS and Xcode Command Line Tools." >&2; exit 1; }
version=$(awk -F'"' '/^#define ReleaseVersion /{print $2}' installer.iss)
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
root="$tmp/root"
app="$root/Applications/Tail Multi Connect.app"
label=org.tailmulticonnect.service
service="$root/Library/PrivilegedHelperTools/$label"
unit="$root/Library/LaunchDaemons/$label.plist"
out="bin/TailMultiConnect-universal.pkg"
mkdir -p bin "$app/Contents/MacOS" "$app/Contents/Resources" "$(dirname "$service")" "$(dirname "$unit")" "$tmp/scripts"
sed "s/@VERSION@/$version/g" packaging/macos/Info.plist > "$app/Contents/Info.plist"
install -m 644 packaging/macos/daemon.plist "$unit"
install -m 755 packaging/macos/preinstall packaging/macos/postinstall "$tmp/scripts/"
plutil -lint "$app/Contents/Info.plist" "$unit" cmd/tail-multi-connect/login_darwin.plist
icons="$tmp/AppIcon.iconset"
mkdir "$icons"
for size in 16 32 128 256 512; do
  for scale in 1 2; do
    suffix=
    if [[ $scale == 2 ]]; then suffix=@2x; fi
    pixels=$((size*scale))
    sips -z "$pixels" "$pixels" cmd/tail-multi-connect/tray.png --out "$icons/icon_${size}x${size}${suffix}.png" >/dev/null
  done
done
iconutil -c icns "$icons" -o "$app/Contents/Resources/AppIcon.icns"
export CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=13.0
for arch in arm64 amd64; do
  export GOARCH=$arch
  go build -trimpath -o "$tmp/gui-$arch" ./cmd/tail-multi-connect
  go build -trimpath -tags ts_omit_logtail -ldflags "-X main.releaseVersion=v$version" -o "$tmp/service-$arch" ./cmd/tail-multi-connect-service
done
gui="$app/Contents/MacOS/TailMultiConnect"
lipo -create "$tmp/gui-arm64" "$tmp/gui-amd64" -output "$gui"
lipo -create "$tmp/service-arm64" "$tmp/service-amd64" -output "$service"
for binary in "$gui" "$service"; do
  lipo "$binary" -verify_arch arm64 x86_64
done
sign=(--sign -)
if [[ -n ${APP_IDENTITY:-} || -n ${INSTALLER_IDENTITY:-} || -n ${NOTARY_PROFILE:-} ]]; then
  : "${APP_IDENTITY:?}" "${INSTALLER_IDENTITY:?}"
  sign=(--options runtime --timestamp --sign "$APP_IDENTITY")
fi
for target in "$service" "$app"; do
  codesign --force "${sign[@]}" "$target"
  codesign --verify --strict "$target"
done
pkgbuild --analyze --root "$root" "$tmp/components.plist"
plutil -replace 0.BundleIsRelocatable -bool NO "$tmp/components.plist"
pkgbuild --root "$root" --component-plist "$tmp/components.plist" --ownership recommended \
  --scripts "$tmp/scripts" --identifier org.tailmulticonnect.pkg --version "$version" \
  --install-location / "$tmp/build.pkg"
if [[ -n ${INSTALLER_IDENTITY:-} ]]; then
  productsign --sign "$INSTALLER_IDENTITY" "$tmp/build.pkg" "$tmp/signed.pkg"
  mv "$tmp/signed.pkg" "$tmp/build.pkg"
fi
if [[ -n ${NOTARY_PROFILE:-} ]]; then
  xcrun notarytool submit "$tmp/build.pkg" --keychain-profile "$NOTARY_PROFILE" --wait
  xcrun stapler staple "$tmp/build.pkg"
  spctl --assess --type install "$tmp/build.pkg"
fi
mv "$tmp/build.pkg" "$out"
(cd bin && shasum -a 256 TailMultiConnect-universal.pkg > TailMultiConnect-universal.pkg.sha256)
