#!/bin/bash
# dnsguard Linux kurulumu: binary + nft izni + otomatik başlatma
set -e
[ "$(id -u)" = 0 ] || { echo "sudo bash install-linux.sh"; exit 1; }
U="${SUDO_USER:-$(logname)}"
H=$(getent passwd "$U" | cut -d: -f6)
SRC="$(cd "$(dirname "$0")" && pwd)"

install -m 0755 "$SRC/dnsguard" /usr/local/bin/dnsguard

# --- eski Python yığını (dnsproxy + dnsproxy-tray) varsa devre dışı bırak ---
if systemctl list-unit-files 2>/dev/null | grep -q '^dnsproxy-redirect.service'; then
  systemctl disable --now dnsproxy-redirect >/dev/null 2>&1 || true
  echo "eski dnsproxy-redirect servisi devre dışı bırakıldı"
fi
pkill -f dnsproxy-tray >/dev/null 2>&1 || true
# eski otomatik başlatma dosyasını autostart dizininden tamamen çıkar
# (KDE, *.desktop.eski dosyalarını da başlatıyor)
for f in dnsproxy-tray.desktop dnsproxy-tray.desktop.eski; do
  [ -f "$H/.config/autostart/$f" ] && mv "$H/.config/autostart/$f" "$H/.config/$f.eski"
done

# nft yönlendirmesi için şifresiz izin (yalnız nft)
NFT=$(command -v nft)
cat > /etc/sudoers.d/dnsguard <<EOF
$U ALL=(root) NOPASSWD: $NFT -f /tmp/dnsguard-redirect.nft, $NFT delete table inet dnsguard, $NFT list table inet dnsguard
EOF
chmod 440 /etc/sudoers.d/dnsguard
visudo -c >/dev/null

install -d -o "$U" -g "$U" "$H/.config/autostart"
cat > "$H/.config/autostart/dnsguard.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=dnsguard
Comment=DNS reklam engelleme
Exec=/usr/local/bin/dnsguard
Terminal=false
X-GNOME-Autostart-enabled=true
EOF
chown "$U:$U" "$H/.config/autostart/dnsguard.desktop"

echo "Kuruldu. Başlatmak için: dnsguard &  (ya da oturumu kapat/aç)"
