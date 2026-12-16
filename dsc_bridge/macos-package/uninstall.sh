#!/bin/bash
# Remove DSC Bridge. Run with:
#   sudo "/Applications/DSC Bridge.app/Contents/Resources/uninstall.sh"
set -e

if [ "$(id -u)" -ne 0 ]; then
    echo "Please run with sudo."
    exit 1
fi

APP="/Applications/DSC Bridge.app"
BIN="$APP/Contents/MacOS/dsc-bridge"

# Per-user cleanup (autostart, certificate trust), then system-wide.
if [ -n "$SUDO_USER" ] && [ "$SUDO_USER" != "root" ]; then
    sudo -u "$SUDO_USER" -H "$BIN" --pre-uninstall || true
fi
"$BIN" --pre-uninstall || true
pkill -f "$BIN" || true
rm -rf "$APP"
pkgutil --forget com.esign.dsc-bridge >/dev/null 2>&1 || true
echo "DSC Bridge removed."
