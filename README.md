# VeloPanel — Hızlı PHP Odaklı Sunucu Kontrol Paneli

**VeloPanel**, PHP projeleri (Genel PHP, WordPress, Laravel, CodeIgniter/MVC) için sıfırdan tasarlanmış, **tek binary Go backend** + **gömülü React/TypeScript arayüzlü**, ultra hafif (~8 MB RAM) ve modern bir cPanel/WHM muadilidir.

---

## Temel Özellikler

- **Tek Binary Go Mimarisi:** ~7 MB statik binary, gömülü React arayüzü, boşta yalnızca **~2–8 MB RAM** tüketimi.
- **Çift Web Motoru (Nginx + LiteSpeed Enterprise):**
  - **Nginx + PHP-FPM** (ücretsiz, yüksek hız)
  - **LiteSpeed Web Server Enterprise (Ücretli / 15 Günlük Trial):** Tek tıkla sessiz kurulum, lisans yönetimi (`lshttpd -r / -V / -m`), **%100 `.htaccess` uyumu**, **LSPHP (LSAPI)**, **LSCache**, **HTTP/3 QUIC** ve Nginx ↔ LiteSpeed arası tek tıkla geçiş.
- **Multi-PHP (7.4, 8.1, 8.2, 8.3, 8.4):** Her site için anında PHP sürümü değiştirme ve sürüm bazlı `php.ini` yönetimi.
- **AutoSSL (Günlük Otomatik Let's Encrypt):** Her gün belirlenen saatte otomatik sertifika yenileme (`certbot.timer` + LiteSpeed/Nginx reload hook) ve DNS'i sunucuya yönlenen sitelere otomatik HTTPS + Force-HTTPS kurulumu.
- **Çok Kullanıcılı Site Müşteri Paneli (RBAC):** Root yönetici dışında her site için ayrı kullanıcı adı/şifre ve 8 ayrı granüler yetki (`Dosya Yöneticisi`, `Veritabanları`, `FTP`, `Cron (yalnızca www-data)`, `SSL`, `PHP`, `Loglar`, `VHost`).
- **Pure-FTPd (FTP / FTPS):** Site panel kullanıcısıyla aynı kullanıcı adı/şifre üzerinden otomatik FTP/FTPS (`:21`) girişi, `www-data` sahipliği, Chroot koruması ve pasif port aralığı (`30000–30500`).
- **MySQL / MariaDB + phpMyAdmin (`:8081`):** Hem Admin hem Müşteri panelinden veritabanı/kullanıcı oluşturma, mevcut hesap şifre değiştirme, tek tıkla `.sql` yedek indirme (`mariadb-dump`) ve phpMyAdmin erişimi.
- **Web Dosya Yöneticisi:** Klasör gezgini, kod editörü, `.zip` yükleyip tek tıkla çıkarma, `www-data` izin düzeltme ve tek tıkla WordPress kurulumu.
- **Cron İşleri (Root & Site Bazlı):** `/etc/cron.d/velopanel` atomik senkronizasyonu, Laravel/WordPress/PHP şablonları, anlık test çalıştırma ve çalışma logları.
- **Canlı Kaynak & Ağ Trafiği İzleme:** 2 saniyede bir güncellenen anlık İndirme (RX) / Yükleme (TX) hız grafiği, yazılım bazlı CPU/RAM tüketimi ve Top PID listesi.
- **Sistem & Paket Güncelleme Merkezi:** Multi-PHP/LSPHP, MariaDB, phpMyAdmin, LiteSpeed Enterprise ve Nginx güncellemelerini tek ekrandan takip etme ve güncelleme.

---

## Sistem Gereksinimleri

- **Önerilen İşletim Sistemi:** Temiz **Ubuntu 24.04 LTS (64-bit)** (alternatif: Debian 12)
- **Donanım:** En az 1–2 vCPU, 2 GB RAM, 20 GB SSD
- **Yetki:** `root` (veya `sudo`) erişimi

---

## Ubuntu 24.04 Hızlı Kurulum (Üretim Sunucusu)

Temiz Ubuntu 24.04 LTS sunucunuzda `root` olarak aşağıdaki komutları çalıştırın:

```bash
git clone https://github.com/dangerover/velopanel.git /opt/velopanel-src
cd /opt/velopanel-src
sudo bash scripts/install-ubuntu.sh
```

Kurulum tamamlandığında:
- **VeloPanel (Root & Müşteri Girişi):** `http://<SUNUCU_IP>:8080`
- **phpMyAdmin:** `http://<SUNUCU_IP>:8081`
- **FTP / FTPS:** `<SUNUCU_IP>:21`
- **İlk Yönetici Giriş Bilgileri:** Kurulum sonunda ekrana yazılır ve `/var/lib/velopanel/initial-credentials.txt` dosyasına kaydedilir.

> **LiteSpeed Enterprise (Ücretli veya 15 Gün Trial) Aktivasyonu:** Kurulum sonrası panele giriş yapıp sol menüden **Web Sunucusu / LiteSpeed** sekmesine girin; ücretli lisans anahtarınızı (`XXXX-XXXX-XXXX-XXXX`) veya **15 Gün Trial** seçeneğini girip tek tıkla kurup aktif edebilirsiniz.

---

## Yerel Geliştirme / Demo Modu (Docker)

Gerçek Linux sunucusu olmadan kendi bilgisayarınızda (Windows / macOS / Linux) **Mock/Demo** modunda denemek için:

```bash
docker compose up --build
```

Tarayıcıdan `http://localhost:8080` adresini açın (`admin` / `admin1234`).

---

## Kullanılan Portlar (UFW ile Otomatik Açılır)

| Port | Protokol | Servis |
| --- | --- | --- |
| `80` / `443` | TCP | HTTP / HTTPS (Nginx & LiteSpeed Enterprise) |
| `443` | UDP | HTTP/3 QUIC (LiteSpeed Enterprise) |
| `8080` | TCP | VeloPanel (Root + Site Müşteri Paneli) |
| `8081` | TCP | phpMyAdmin |
| `7080` | TCP | LiteSpeed Enterprise WebAdmin Konsolu |
| `21` | TCP | Pure-FTPd (FTP / Explicit FTPS) |
| `30000–30500` | TCP | Pure-FTPd Pasif Port Aralığı |

---

## Çevre Değişkenleri (Opsiyonel)

Systemd servis dosyası `/etc/systemd/system/velopanel.service` üzerinden özelleştirilebilir:

| Değişken | Varsayılan | Açıklama |
| --- | --- | --- |
| `VELOPANEL_MODE` | `linux` (root) / `mock` | Çalışma modu (`linux` veya `mock`) |
| `VELOPANEL_ADDR` | `:8080` | Dinlenecek IP ve port |
| `VELOPANEL_DATA_DIR` | `/var/lib/velopanel` | Durum (`state.json`) ve gizli anahtar dizini |
| `VELOPANEL_WWW_ROOT` | `/var/www` | Site dosyalarının kök dizini |
| `VELOPANEL_ADMIN_USER` | `admin` | İlk kurulumdaki root yönetici adı |
| `VELOPANEL_ADMIN_PASS` | *(otomatik üretilir)* | İlk kurulumdaki root yönetici şifresi |

---

## Güncelleme & Servis Yönetimi

```bash
# Panel servis durumu ve loglar
systemctl status velopanel
journalctl -u velopanel -f

# Kaynak koddan yeniden derleyip güncelleme
cd /opt/velopanel-src
git pull
cd web && npm install && npm run build
cd .. && CGO_ENABLED=0 go build -ldflags="-s -w" -o /usr/local/bin/velopanel.new .
mv /usr/local/bin/velopanel.new /usr/local/bin/velopanel
systemctl restart velopanel
```

## Güvenlik Önerileri
1. İlk girişten sonra **Ayarlar** sekmesinden yönetici şifrenizi değiştirin ve `/var/lib/velopanel/initial-credentials.txt` dosyasını silin.
2. Sunucunuzda `passwd root` ile root şifresini güncelleyin ve SSH için anahtar tabanlı giriş kullanın.
3. Site müşterilerine yalnızca kendi siteleri için **Panel Kullanıcıları** ekranından kısıtlı yetkili hesap açın.
