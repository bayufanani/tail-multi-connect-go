#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
case "$(go env GOARCH)" in
  amd64) arch=x86_64; digest=617aa77314d57c8b8e4fae9c3f0b35af7b30d5529cb69e98f64f92510ed98a46 ;;
  arm64) arch=aarch64; digest=9a72a744d221576c9347ec074243acc5c3c7568896b12714e0e82e9f0bf47900 ;;
  *) echo "Unsupported architecture" >&2; exit 1 ;;
esac
[[ $(uname -m) == "$arch" && $(go env GOOS) == linux ]]
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
app=$tmp/AppDir
mkdir -p "$app/usr/bin" "$app/usr/lib" "$app/usr/share/doc" bin
if [[ -n ${APPIMAGE_RUNTIME:-} ]]; then
  cp "$APPIMAGE_RUNTIME" "$tmp/runtime"
else
  curl -fLsS "https://github.com/AppImage/type2-runtime/releases/download/continuous/runtime-$arch" -o "$tmp/runtime"
fi
echo "$digest  $tmp/runtime" | sha256sum -c -
version=$(awk -F'"' '/^#define ReleaseVersion /{print $2}' installer.iss)
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
go build -trimpath -ldflags '-s -w' -o "$app/usr/bin/gui" ./cmd/tail-multi-connect
go build -trimpath -tags ts_omit_logtail -ldflags "-s -w -X main.releaseVersion=v$version" -o "$app/usr/bin/service" ./cmd/tail-multi-connect-service
install -m 644 packaging/linux/tail-multi-connect.service "$app/"
install -m 644 packaging/linux/setup.sh "$app/"
(cd "$app" && sha256sum usr/bin/service tail-multi-connect.service >service.sha256)
install -m 755 packaging/linux/AppRun "$app/"
install -m 644 packaging/linux/tail-multi-connect.desktop cmd/tail-multi-connect/tray.png "$app/"
ln -s tray.png "$app/.DirIcon"
for so in libxkbcommon-x11.so.0 libxcb-xkb.so.1; do
  path=$(ldd "$app/usr/bin/gui" | awk -v so="$so" '$1 == so {print $3}')
  install -m 644 "$path" "$app/usr/lib/$so"
done
for pkg in libxkbcommon-x11-0 libxcb-xkb1; do
  install -m 644 "${DOC_DIR:-/usr/share/doc}/$pkg/copyright" "$app/usr/share/doc/$pkg.txt"
done
out=TailMultiConnect-$arch.AppImage
mksquashfs "$app" "$tmp/$out" -offset "$(stat -c %s "$tmp/runtime")" -all-root -noappend -no-progress -quiet
dd if="$tmp/runtime" of="$tmp/$out" conv=notrunc status=none
chmod 755 "$tmp/$out"
(cd "$tmp" && "./$out" --appimage-extract >/dev/null && diff -qr AppDir squashfs-root)
mv "$tmp/$out" bin/
(cd bin && sha256sum "$out" > "$out.sha256")
