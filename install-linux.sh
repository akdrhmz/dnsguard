#!/bin/bash
# dnsguard Linux kurulumu: binary + nft izni + otomatik başlatma
set -e
[ "$(id -u)" = 0 ] || { echo "sudo bash install-linux.sh"; exit 1; }
U="${SUDO_USER:-$(logname)}"
H=$(getent passwd "$U" | cut -d: -f6)
SRC="$(cd "$(dirname "$0")" && pwd)"

install -m 0755 "$SRC/dnsguard" /usr/local/bin/dnsguard

# nft yönlendirmesi için şifresiz izin (yalnız nft)
NFT=$(command -v nft)
cat > /etc/sudoers.d/dnsguard <<EOF
$U ALL=(root) NOPASSWD: $NFT -f /tmp/dnsguard-redirect.nft, $NFT delete table inet dnsguard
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
