#!/bin/sh
set -eu
[ "$(id -u)" = 0 ] || exit 1
name=tail-multi-connect
dest=/usr/local/lib/$name
unit=/etc/systemd/system/$name.service
case "$1" in
  --install-service)
    src=$2
    user=$3
    cd "$src"
    sha256sum -c service.sha256
    getent group "$name" >/dev/null || groupadd --system "$name"
    install -d -m 755 -o root -g root "$dest"
    tmp=$(mktemp -d "$dest/.install.XXXXXXXX")
    trap 'rm -rf "$tmp"' EXIT
    install -m 755 usr/bin/service "$tmp/service"
    install -m 644 "$name.service" "$tmp/unit"
    if [ -f "$dest/service" ]; then cp -p "$dest/service" "$tmp/previous"; fi
    if [ -f "$unit" ]; then cp -p "$unit" "$tmp/previous.unit"; fi
    active=false
    if systemctl is-active --quiet "$name.service"; then
      active=true
      systemctl stop "$name.service"
    fi
    if ! (mv "$tmp/service" "$dest/service" &&
          install -m 644 "$tmp/unit" "$unit" &&
          systemctl daemon-reload &&
          systemctl enable --now "$name.service" &&
          systemctl is-active --quiet "$name.service"); then
      echo "Service installation failed. Restoring previous files." >&2
      if [ -f "$tmp/previous" ]; then mv "$tmp/previous" "$dest/service"; else rm -f "$dest/service"; fi
      if [ -f "$tmp/previous.unit" ]; then
        install -m 644 "$tmp/previous.unit" "$unit"
      else
        systemctl disable "$name.service" || true
        rm -f "$unit"
      fi
      systemctl daemon-reload
      if "$active"; then systemctl restart "$name.service"; fi
      exit 1
    fi
    usermod -aG "$name" -- "$user"
    echo "Service installed. Sign out and back in to activate group membership."
    ;;
  --uninstall-service)
    systemctl disable --now "$name.service"
    rm -f "$unit" "$dest/service"
    systemctl daemon-reload
    rmdir "$dest" 2>/dev/null || true
    echo "Service removed. Account data and access group retained."
    ;;
  *) exit 2 ;;
esac
