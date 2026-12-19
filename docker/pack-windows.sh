#!/bin/bash
# dist/dnsguard-windows-amd64.zip üretir: dnsguard.exe + Qt6 DLL'leri + platform eklentisi.
# mingw64 Qt6 imajının (docker/win64-qt6.Dockerfile) içinde çalışır.
set -euo pipefail
DIST=${1:-dist}
SYSROOT=/usr/x86_64-w64-mingw32/sys-root/mingw
OUT="$DIST/pkg"
rm -rf "$OUT"
mkdir -p "$OUT/platforms" "$OUT/styles"

cp "$DIST/dnsguard.exe" "$OUT/"

# Qt6 modülleri (Widgets uygulaması için gerekli olanlar; varsa ekleri de alınır)
for d in Qt6Core Qt6Gui Qt6Widgets Qt6DBus Qt6Network Qt6Svg Qt6SvgWidgets; do
  [ -f "$SYSROOT/bin/$d.dll" ] && cp "$SYSROOT/bin/$d.dll" "$OUT/"
done
# MinGW çalışma zamanı
for d in libgcc_s_seh-1 libstdc++-6 libwinpthread-1; do
  [ -f "$SYSROOT/bin/$d.dll" ] && cp "$SYSROOT/bin/$d.dll" "$OUT/"
done
# ICU (Qt varsa bağımlıdır)
shopt -s nullglob
for f in "$SYSROOT"/bin/libicu*.dll; do
  cp "$f" "$OUT/"
done
shopt -u nullglob

# Platform eklentisi (zorunlu) ve modern Windows stili (varsa)
cp "$SYSROOT/lib/qt6/plugins/platforms/qwindows.dll" "$OUT/platforms/"
for f in "$SYSROOT"/lib/qt6/plugins/styles/qmodernwindowsstyle.dll; do
  [ -f "$f" ] && cp "$f" "$OUT/styles/"
done

# Paketle (kök dizin zip içinde düz)
(cd "$OUT" && zip -qr - .) > "$DIST/dnsguard-windows-amd64.zip"
rm -rf "$OUT"
ls -la "$DIST/dnsguard-windows-amd64.zip"
