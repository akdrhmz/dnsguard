#!/bin/bash
# dist/dnsguard-windows-amd64.zip üretir: dnsguard.exe + Qt6 DLL'leri + platform eklentisi
# + tüm geçişli çalışma zamanı DLL'leri (ICU, OpenSSL, fontconfig/freetype/harfbuzz, pcre2, zlib...).
# mingw64 Qt6 imajının (docker/win64-qt6.Dockerfile) içinde çalışır.
set -euo pipefail
DIST=${1:-dist}
SYSROOT=/usr/x86_64-w64-mingw32/sys-root/mingw
BIN="$SYSROOT/bin"
OBJDUMP=x86_64-w64-mingw32-objdump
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

# Platform eklentisi (zorunlu) ve modern Windows stili (varsa)
cp "$SYSROOT/lib/qt6/plugins/platforms/qwindows.dll" "$OUT/platforms/"
for f in "$SYSROOT"/lib/qt6/plugins/styles/qmodernwindowsstyle.dll; do
  [ -f "$f" ] && cp "$f" "$OUT/styles/"
done

# Geçişli bağımlılık kapanışı: exe + DLL'lerin ithal ettiği DLL'leri sysroot/bin'den
# bulup ekle (Qt6Core -> icu*, pcre2, zlib; Qt6Gui -> freetype, harfbuzz, png,
# fontconfig; Qt6Network -> libcrypto ...). Sistem DLL'leri (KERNEL32, USER32...) atlanır.
resolve() {
  local f="$1" dep base
  while IFS= read -r dep; do
    dep=$(echo "$dep" | tr -d '\r')
    [ -z "$dep" ] && continue
    base=$(echo "$dep" | tr 'A-Z' 'a-z')
    if [ -f "$BIN/$dep" ]; then
      cp "$BIN/$dep" "$OUT/$dep"
      echo "  + $dep"
      resolve "$OUT/$dep"
    elif [ -f "$BIN/$base" ]; then
      cp "$BIN/$base" "$OUT/$dep"
      echo "  + $dep (kucuk harf)"
      resolve "$OUT/$dep"
    fi
  done < <("$OBJDUMP" -p "$f" | awk '/DLL Name:/{print $3}')
}
# Önceden kopyalanan Qt6 modülleri de taranmalı: dnsguard.exe Qt6Network/DBus'u
# doğrudan ithal etmez, ama Qt6Network -> libcrypto gibi geçişler gerekir.
for f in "$OUT"/*.dll "$OUT"/*.exe "$OUT"/platforms/*.dll "$OUT"/styles/*.dll; do
  [ -f "$f" ] || continue
  resolve "$f"
done

# Paketle (kök dizin zip içinde düz)
(cd "$OUT" && zip -qr - .) > "$DIST/dnsguard-windows-amd64.zip"
rm -rf "$OUT"
ls -la "$DIST/dnsguard-windows-amd64.zip"
