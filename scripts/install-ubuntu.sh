#!/usr/bin/env bash
set -euo pipefail

# VeloPanel Automated Ubuntu 24.04 LTS Installer
# Installs: Nginx, Multi-PHP (7.4-8.6), MariaDB, Certbot + AutoSSL hook,
#           phpMyAdmin (:8081), Pure-FTPd (FTP/FTPS :21), Cron, UFW, and VeloPanel (:8080)
# Usage: sudo bash scripts/install-ubuntu.sh

if [ "$(id -u)" -ne 0 ]; then
  echo "Hata: Bu script root yetkisi ile calistirilmalidir (sudo)."
  exit 1
fi

export DEBIAN_FRONTEND=noninteractive
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PUBLIC_IP="$(hostname -I | awk '{print $1}')"

echo "=== [1/7] Sistem paketleri, Nginx, MariaDB, Certbot, Node.js kuruluyor ==="
apt-get update -y
apt-get install -y software-properties-common curl wget git unzip zip pigz gnupg2 ca-certificates lsb-release ufw sqlite3 acl cron openssl
LC_ALL=C.UTF-8 add-apt-repository -y ppa:ondrej/php || true
if ! command -v node >/dev/null 2>&1; then
  curl -fsSL https://deb.nodesource.com/setup_20.x | bash -
fi
apt-get update -y
apt-get install -y nginx mariadb-server certbot python3-certbot-nginx nodejs pure-ftpd fail2ban redis-server memcached

echo "=== [2/7] Multi-PHP (7.4, 8.1, 8.2, 8.3, 8.4, 8.5, 8.6) kuruluyor ==="
for v in 7.4 8.1 8.2 8.3 8.4 8.5 8.6; do
  if ! apt-cache show "php${v}-fpm" >/dev/null 2>&1; then
    echo "Not: php${v}-fpm su an depoda mevcut degil, atlandi."
    continue
  fi
  apt-get install -y "php${v}-fpm" "php${v}-cli" "php${v}-common" || true
  for ext in mysql zip gd mbstring curl xml bcmath intl sqlite3 opcache; do
    if apt-cache show "php${v}-${ext}" >/dev/null 2>&1; then
      apt-get install -y "php${v}-${ext}" || true
    fi
  done
  INI="/etc/php/${v}/fpm/php.ini"
  if [ -f "$INI" ]; then
    sed -i 's/^;\?\s*memory_limit\s*=.*/memory_limit = 256M/' "$INI"
    sed -i 's/^;\?\s*upload_max_filesize\s*=.*/upload_max_filesize = 64M/' "$INI"
    sed -i 's/^;\?\s*post_max_size\s*=.*/post_max_size = 64M/' "$INI"
    sed -i 's/^;\?\s*max_execution_time\s*=.*/max_execution_time = 120/' "$INI"
    sed -i 's/^;\?\s*max_input_vars\s*=.*/max_input_vars = 3000/' "$INI"
  fi
  systemctl enable --now php${v}-fpm || true
done

echo "=== [3/7] phpMyAdmin (:8081) kuruluyor ==="
PMA_DIR="/usr/share/velopanel-pma"
PMA_TMP="/var/lib/velopanel/pma-tmp"
mkdir -p "$PMA_DIR" "$PMA_TMP"
if [ ! -f "$PMA_DIR/index.php" ]; then
  curl -fsSL "https://www.phpmyadmin.net/downloads/phpMyAdmin-latest-all-languages.tar.gz" -o /tmp/pma.tar.gz
  tar -xzf /tmp/pma.tar.gz --strip-components=1 -C "$PMA_DIR"
  rm -f /tmp/pma.tar.gz
fi
if [ ! -f "$PMA_DIR/config.inc.php" ]; then
  BLOWFISH=$(openssl rand -hex 16)
  cat >"$PMA_DIR/config.inc.php" <<EOF
<?php
declare(strict_types=1);
\$cfg['blowfish_secret'] = '${BLOWFISH}';
\$i = 0;
\$i++;
\$cfg['Servers'][\$i]['auth_type'] = 'cookie';
\$cfg['Servers'][\$i]['host'] = '127.0.0.1';
\$cfg['Servers'][\$i]['compress'] = false;
\$cfg['Servers'][\$i]['AllowNoPassword'] = false;
\$cfg['TempDir'] = '${PMA_TMP}';
\$cfg['DefaultLang'] = 'tr';
EOF
fi
chown -R www-data:www-data "$PMA_DIR" "$PMA_TMP"
chmod 750 "$PMA_TMP"

cat >/etc/nginx/sites-available/00-velopanel-pma.conf <<'NGINX'
server {
    listen 8081;
    listen [::]:8081;
    server_name _;
    root /usr/share/velopanel-pma;
    index index.php;
    client_max_body_size 128M;
    location / { try_files $uri $uri/ =404; }
    location ~ \.php$ {
        try_files $uri =404;
        include fastcgi_params;
        fastcgi_index index.php;
        fastcgi_param SCRIPT_FILENAME $realpath_root$fastcgi_script_name;
        fastcgi_pass unix:/run/php/php8.3-fpm.sock;
        fastcgi_read_timeout 300;
    }
    location ~ /\.(?!well-known).* { deny all; }
}
NGINX
ln -sf /etc/nginx/sites-available/00-velopanel-pma.conf /etc/nginx/sites-enabled/00-velopanel-pma.conf

echo "=== [4/7] Pure-FTPd (FTP/FTPS + Chroot + www-data) yapilandiriliyor ==="
echo "yes" > /etc/pure-ftpd/conf/ChrootEveryone
echo "yes" > /etc/pure-ftpd/conf/NoAnonymous
echo "yes" > /etc/pure-ftpd/conf/CreateHomeDir
echo "yes" > /etc/pure-ftpd/conf/DontResolve
echo "no"  > /etc/pure-ftpd/conf/PAMAuthentication
echo "no"  > /etc/pure-ftpd/conf/UnixAuthentication
echo "33"  > /etc/pure-ftpd/conf/MinUID
echo "/etc/pure-ftpd/pureftpd.pdb" > /etc/pure-ftpd/conf/PureDB
echo "30000 30500" > /etc/pure-ftpd/conf/PassivePortRange
echo "${PUBLIC_IP}" > /etc/pure-ftpd/conf/ForcePassiveIP
echo "1" > /etc/pure-ftpd/conf/TLS
ln -sf /etc/pure-ftpd/conf/PureDB /etc/pure-ftpd/auth/50pure
rm -f /etc/pure-ftpd/auth/65unix /etc/pure-ftpd/auth/70pam
touch /etc/pure-ftpd/pureftpd.passwd
pure-pw mkdb
mkdir -p /etc/ssl/private
if [ ! -f /etc/ssl/private/pure-ftpd.pem ]; then
  openssl req -x509 -nodes -days 3650 -newkey rsa:2048 \
    -keyout /etc/ssl/private/pure-ftpd.pem \
    -out /etc/ssl/private/pure-ftpd.pem \
    -subj "/CN=${PUBLIC_IP}/O=VeloPanel/C=TR" 2>/dev/null
  chmod 600 /etc/ssl/private/pure-ftpd.pem
fi

echo "=== [5/7] Go derleyici kontrol ediliyor ==="
if ! command -v go >/dev/null 2>&1; then
  curl -fsSL "https://go.dev/dl/go1.23.6.linux-amd64.tar.gz" -o /tmp/go.tar.gz
  rm -rf /usr/local/go
  tar -C /usr/local -xzf /tmp/go.tar.gz
  rm -f /tmp/go.tar.gz
  ln -sf /usr/local/go/bin/go /usr/local/bin/go
fi

echo "=== [6/7] VeloPanel (React UI + Go Tek Binary) derleniyor ==="
cd "$SCRIPT_DIR/web"
npm install --no-audit --no-fund
npm run build

cd "$SCRIPT_DIR"
export PATH="/usr/local/go/bin:$PATH"
go mod tidy
CGO_ENABLED=0 go build -ldflags="-s -w" -o /usr/local/bin/velopanel .
chmod +x /usr/local/bin/velopanel

echo "=== [7/7] Systemd servisleri & UFW yapilandiriliyor ==="
mkdir -p /var/www /var/lib/velopanel
chown -R www-data:www-data /var/www

cat >/etc/systemd/system/velopanel.service <<'EOF'
[Unit]
Description=VeloPanel — Fast PHP Hosting Control Panel
After=network.target nginx.service mariadb.service

[Service]
Type=simple
ExecStart=/usr/local/bin/velopanel
Environment=VELOPANEL_MODE=linux
Environment=VELOPANEL_ADDR=:8080
Environment=VELOPANEL_DATA_DIR=/var/lib/velopanel
Environment=VELOPANEL_WWW_ROOT=/var/www
Restart=always
RestartSec=3
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
sed -i 's/ssl_prefer_server_ciphers on;/ssl_prefer_server_ciphers off;/' /etc/nginx/nginx.conf || true
nginx -t && systemctl enable --now nginx
systemctl enable --now mariadb cron pure-ftpd certbot.timer velopanel
systemctl restart pure-ftpd || true

ufw allow 21/tcp || true
ufw allow 22/tcp || true
ufw allow 80/tcp || true
ufw allow 443/tcp || true
ufw allow 443/udp || true
ufw allow 7080/tcp || true
ufw allow 8080/tcp || true
ufw allow 8081/tcp || true
ufw allow 30000:30500/tcp || true
ufw --force enable || true

sleep 2
echo "=================================================="
echo " VeloPanel kurulumu tamamlandi!"
echo " Panel      : http://${PUBLIC_IP}:8080"
echo " phpMyAdmin : http://${PUBLIC_IP}:8081"
echo " FTP / FTPS : ${PUBLIC_IP}:21"
if [ -f /var/lib/velopanel/initial-credentials.txt ]; then
  echo " Giris Bilgileri:"
  cat /var/lib/velopanel/initial-credentials.txt
fi
echo "=================================================="
