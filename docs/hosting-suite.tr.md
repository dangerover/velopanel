# VeloPanel 1.1.0-beta.1

Bu dalı önce ayrı bir Linux test makinesinde deneyin. Mevcut siteler otomatik taşınmaz. Harici servisler için kendi erişim bilgilerinizi sunucuda yapılandırın. Gizli değerleri Git'e eklemeyin.

## Yerel kontrol

Go 1.23 veya yeni bir sürüm, Node.js 22 veya üzeri ve npm kullanın. Ön yüz, Go uygulamasının içine gömülür.

```sh
cd web
npm ci
npm run build
cd ..
go test ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o velopanel .
php -l integrations/whmcs/velopanel/velopanel.php
```

Aşağıdaki komutlar yalnızca yerel deneme içindir. İlk giriş bilgilerini deneme veri dizinindeki `initial-credentials.txt` dosyasından okuyun. Linux'ta root olarak çalıştırırken deneme modunu açıkça seçin.

```sh
export VELOPANEL_MODE=mock
export VELOPANEL_ADDR=127.0.0.1:8080
export VELOPANEL_HOSTING_ADDR=127.0.0.1:2082
go run .
```

## Müşteri ve bayi yönetimi

1. Paketler ve Bayiler ekranından bir paket tanımlayın. Sıfır değeri sınırsız anlamına gelir. CPU değeri yüzde olarak girilir. Örneğin 100, bir mantıksal işlemciye karşılık gelir.
2. Siteyi pakete bağlayın. Sınırlar her site için ayrı hesaplanır. Veritabanı kotasına MariaDB ve PostgreSQL birlikte sayılır. Birincil alan adı ve ek alan adları kotaya dahildir. Birincil adın www takma adı hariçtir.
3. Ek müşteri veya bayi olarak bir panel kullanıcısı seçin. VeloHost kullanıcısı kendisine atanmış siteler arasında geçiş yapabilir. Yetkiler kullanıcının mevcut izinlerinden gelir. Bu sürümde bayi kendi başına yeni abonelik açamaz.
4. Panel parolası FTP hesabı oluşturmaz ve FTP parolalarını değiştirmez. Önceki kurulumlarda aynı parolayı kullanan mevcut hesaplar için FTP parolasını ayrıca yenileyin.
5. Kullanım ekranı site dizinindeki dosyaların boyutunu ve dizin girdilerini ölçer. Trafik bilgisi o aya ait mevcut Nginx erişim kayıtlarındaki yanıt gövdesi boyutlarının toplamıdır. Silinmiş kayıtlar, FTP ve posta trafiği dahil değildir. Trafik sınırı uyarı üretir.

## Nginx ve Linux kaynak sınırları

Yeni site formunda ayrı kullanıcı seçeneğini etkinleştirin. Linux sürücüsü siteye özel bir Linux hesabı, gerektiğinde PHP-FPM servisi ve Unix soketi oluşturur. PHP-FPM havuzları istek üzerine işçi başlatır. İlgili PHP sürümü sunucuda kurulu olmalıdır. Yeni siteler için önerilen sürüm 8.5'tir. [PHP destek takvimi](https://www.php.net/supported-versions.php) uygulamanızın uyumluluk testinin yerini tutmaz.

- Siteye bağlı cron, FTP ve Node.js görevleri ilgili hesapla çalışır. Ayrı kullanıcı kullanan siteler varken LiteSpeed geçişi kapalıdır. Ortak kullanıcıyla çalışan eski siteleri güvenilmeyen müşterilerle aynı ortamda çalıştırmayın.
- **Uygulama Araçları → Kaynaklar** ekranında paket sınırlarını uygulayın. PHP-FPM veya Node.js servisine systemd CPU ve bellek sınırları atanır. Statik sitelerde uygulama servisi yoktur. Disk ve inode için kullanıcı kotaları desteklenen bir dosya sistemi, `setquota` ve `VP_QUOTA_MOUNT` gerekir. Bu değişkeni ilgili bağlama noktasına ayarlayın. Dosya sistemi kotası uygulanamazsa servis sınırları uygulanmış olabilir. Paket değişince işlemi tekrarlayın.
- Site silindiğinde ayrı Linux kullanıcısı otomatik silinmez. Artık ihtiyaç duyulmayan hesapları ve Supervisor görevlerini yönetici kontrol etmelidir.
- Yedekleme ve geri yükleme kodu bu çalışmanın dışındadır. Mevcut geri yükleme işlemi sahipliği `www-data` olarak ayarlayabilir. Ayrı kullanıcı kullanan bir siteyi geri yüklediğinizde trafiği açmadan önce **Dosya sahipliğini onar** işlemini uygulayın ve sahipliği doğrulayın. Yeni ayar dosyalarının eski arşivlerde bulunacağını varsaymayın.

## Giriş ve oturumlar

Güvenlik Merkezi'nde veya müşteri parola ekranında iki aşamalı girişi açın. Uygulamaya kurulum anahtarını girip altı haneli kodu doğrulayın. Sekiz tek kullanımlık kurtarma kodunu güvenli bir yerde saklayın. Oturum listesi bellekte tutulur. Paneli yeniden başlatmak tüm tarayıcı oturumlarını sonlandırır.

- `VP_REQUIRE_ADMIN_MFA=1` yönetici için ilk girişte 2FA kurulumunu zorunlu tutar. İlk kurulumu yalnızca güvendiğiniz bir ağdan HTTPS üzerinden yapın.
- `VP_PANEL_ADMIN_ONLY=1` Linux sistem parolası ile web girişini kapatıp panelin kayıtlı yönetici hesabını kullanır. Önce kayıtlı yönetici hesabını ve konsol erişiminizi doğrulayın. Mevcut kurulumların kayıtlı yönetici adı değişmiş olabilir.
- MFA bilgileri ve kurtarma kodlarının özetleri panel veri dizininde yalnızca servis hesabının okuyabileceği dosyalarda tutulur. Sunucu yöneticisi bu dizini korumalıdır.

## Bildirimler ve entegrasyonlar

Ayarları doğrudan hizmetin ortamına veya erişimi kısıtlı bir systemd EnvironmentFile dosyasına ekleyin. Hizmet yeniden başlatılınca okunurlar. Deneme modunda Linux işlemleri ve bildirimler çalışmaz.

| Değişken | Kullanım |
| --- | --- |
| `VP_WEBHOOK` | HTTPS adresine text alanlı JSON gönderir. |
| `VP_TELEGRAM_TOKEN` ve `VP_TELEGRAM_CHAT` | [Telegram Bot API](https://core.telegram.org/bots/api#sendmessage) ile bildirim gönderir. |
| `VP_MAIL_TO` | Yerel sendmail ile e-posta gönderir. |
| `VP_MONITOR_HTTP=1` | Yerel web sunucusunda alan adıyla HTTP HEAD kontrolü yapar. İnternet üzerinden uçtan uca erişimi ölçmez. |
| `VP_CF_TOKEN` ve `VP_CF_ZONE` | [Cloudflare DNS](https://developers.cloudflare.com/api/resources/dns/subresources/records/methods/create/) üzerinde tek bir bölgeye A veya AAAA kaydı ekler. İlgili bölgeye özel DNS düzenleme yetkisi verin. |
| `VP_METRICS_TOKEN` | Uzak sunucuda salt okunur ölçüm erişimi sağlar. |
| `VP_BILLING_TOKEN` | WHMCS hesap işlemleri için ayrı anahtardır. |

Sunucu yaklaşık beş dakikada bir disk, hizmet, kota, PHP ve sertifika durumlarını değerlendirir. Bildirimler durum değişiminde gönderilir. Her API anahtarı için en az 32 karakter uzunluğunda farklı rastgele değerler kullanın. Uzak uçlarda doğrulanabilir HTTPS sertifikası gerekir.

**Çoklu sunucu görünümü** için yönetici panelinin veri dizinine izinleri 0600 olan `fleet.json` dosyası yerleştirin. Dizi içindeki her kayıtta Name, URL ve Token alanları bulunur. URL diğer panelin HTTPS ana adresidir. Token alanı o sunucunun ölçüm anahtarıdır. Uzak sunucunun yükünü, disk kullanımını ve site sayısını görebilir, kendi panelini açabilirsiniz.

**WHMCS** için [modül dizinini](../integrations/whmcs/velopanel) WHMCS içindeki `modules/servers/velopanel` dizinine kopyalayın. Sunucu adı alanına panelin sertifikalı ana bilgisayar adını, sunucu parolasına faturalama anahtarını, Plan alanına mevcut paket adını girin. HTTPS bağlantısı 8443 portunu kullanır. [Desteklenen modül işlevleri](https://developers.whmcs.com/provisioning-modules/supported-functions/) arasında hesap açma, paket değiştirme, askıya alma ve yeniden etkinleştirme uygulanmıştır. Askıya alma, web ve panel erişimini etkiler. FTP, cron ve posta hizmetlerini ayrı yönetin. Hesap silme otomasyonu yoktur.

## Uygulama araçları

- WordPress için [WP-CLI](https://developer.wordpress.org/cli/commands/plugin/update/) gerekir. Çekirdek doğrulama, bakım modu, tema ve eklenti listeleri, güncellemeler ve otomatik güncelleme seçenekleri vardır.
- Laravel işçileri için PHP CLI ile Supervisor ve `/etc/supervisor/conf.d` gerekir. Artisan eylemleri izin verilen komutlarla sınırlıdır.
- ClamAV için `clamscan` ve güncel imza verisi gerekir. Tarama dosya silmez.
- Git dağıtımı için Git ve rsync kurun. Herkese açık GitHub veya GitLab HTTPS deposunu ve dalı seçin. İlk dağıtım hemen yapılır. Otomatik mod dalın sonraki değişikliklerini denetler. Dosyalar yerinde eşitlenir, eski dosyalar silinmez. Derleme ve bağımlılık kurulumu ayrı adımlardır.
- Staging için boş ve ayrı kullanıcılı bir hedef site oluşturun. Web dosyalarını kaynak siteden kopyalayın. Gizli uygulama ayarlarını ve veritabanını test ortamına özel oluşturun. Kopyalamadan önce özel verileri kontrol edin.
- cPanel aktarımı önceden açılmış `/var/lib/velopanel-import/KULLANICI/homedir/public_html` dizinini okur. Önizlemede dosya sayısı ve boyut görünür. Web dosyalarını yeni hedef siteye kopyalar. SQL, posta, DNS ve uygulama sırları ayrı taşınmalıdır. DNS'i değiştirmeden önce hedef sitede test yapın.

## Yayın öncesi kontroller

Go testleri sahte sürücü ile hesap geçişlerini, kullanıcı yetkilerini, kota uygulamasını, MFA ve cihaz iptalini, WHMCS işlemlerini, trafik sayımını ve havuz ayarlarını kontrol eder. Ayrı Linux deneme ortamında servislerin gerçekten başladığını, dosya izinlerini, ağ bağlantılarını, sertifikaları ve müşteri ayrımını doğrulayın. Gerçek API anahtarlarıyla harici yazma işlemlerini önce test hesaplarında deneyin.
