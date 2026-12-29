# Kiara

[English README](../README.md)

Eski cihazlardan yapılan ev masaüstü robotu. Her şey evdeki LG netbook'ta (Debian 12 i386) çalışan iki küçük
Go programıdır: `kiara` (beyin ve sunucu) ve `kiara-ekran` (netbook'un kendi ekranı). Tabletler, telefonlar ve
bilgisayarlar sadece tarayıcıdan `http://<netbook-ip>` adresini açar.

## Ne yapıyor

- **Kişiler:** herkes kendi rengi, 4 haneli PIN'i ve kendi adını verdiği robotuyla girer (PIN bcrypt ile saklanır,
  5 yanlışta 1 dakika kilit). Dil kişiye özeldir: Türkçe ya da English.
- **Görevler:** her kişinin kendi listesi, herkesin gördüğü **aile** listesi ve ortak **alışveriş** listesi.
  Ekle, tikle, sil. "Dünden kalanlar", "Bugün", "Bugün bitenler". Başkasının aile listesine eklediği görevler
  "yeni" diye işaretlenir, "Gördüm" ile sıfırlanır. Kişisel görevler başkasının ekranında hiç görünmez.
- **Kiara:** yazarak ya da konuşarak soru sorulur, iş verilir; cevabını yazar ve söyler.
- **Araçlar:** saat, hesap, zamanlayıcı, hatırlatma, not, hava ve UV, müzik, takvim, fotoğraflar, sabah özeti, pomodoro, mail bildirimi, GitHub takibi.
- **Canlı güncelleme:** SSE (`/api/events`), çünkü iPad 1 (iOS 5) yeni WebSocket'i konuşamıyor.
  Bağlantı kopsa bile açık liste 30 saniyede bir tazelenir.
- **Olay günlüğü:** her işlem `events` tablosuna yazılır; LG ekranındaki düşünce akışı buradan gelir.
- **Gece yedeği:** her gece 03:30'da `/var/lib/kiara/yedek/` içine, son 7 gece saklanır.

## Kiara'nın yüzü

Tek adres var: `http://<netbook-ip>`. Her cihaz yüzle açılır; görevler ve yazışma aynı sayfadadır, menüden gidilir.
Giriş yapılmamışsa önce "Kim geldi?" sorar, PIN'le girince robot kendini tanıtır. Eski `/yuz.html` simgeleri de çalışır.
Chrome menüsünden "Ana ekrana ekle" denirse tam ekran açılır. Simge ve altındaki ad, giriş yapan kişinin robotuna göredir
(gözleri + adının baş harfi, `internal/web/simge.go`); ad ya da renk sonradan değişirse simge silinip yeniden eklenir.

- **Dokunma:** tek dokun = sev (mutlu olur; açık kartı kapatır, konuşuyorsa susturur). Çift dokun = menü.
  Basılı tut = doğrudan Yaz / Konuş.
- **Menü** (sırası bilerek böyle): robotun adı (Yaz / Konuş), İsim, renk ve süs, Durum; Mail, Hava, Takvim;
  Müzik, Fotoğraflar, Görevler; Notlar, Anımsatıcılar, Zamanlayıcı; Hesap makinesi, Ev, Diğer profiller (kişi seçimini açar).
  Robotun adının içinde: Yaz, Konuş, Günün özeti, GitHub (sadece `-github-kisi`).
  Ev'in içinde: Aile mesajı, Alışkanlıklar, Ev işleri, Yemek menüsü, Alışveriş.
  Durum'un içinde: boşta, dinliyor, düşünüyor, mutlu, uyu, Nöron ağı, Sesi kapat / aç, dil, tam ekran.
- **Modlar:** `bos` (kırpar, etrafa bakar), `dinliyor` (halkalar), `dusunuyor` (nöron ağı),
  `gosteriyor` (gözler yukarı, altta kart), `mutlu` (^ ^), `uyuyor` (10 dakika dokunulmazsa).
- Görevlerden ve yazışmadan yüze "👀" düğmesiyle dönülür; tablette 2 dakika dokunulmazsa kendiliğinden döner.
- Ortak listeye görev eklenince herkesin yüzünde kısa bir kart çıkar, görev bitince sevinir. Kişisel görevde bu sadece sahibinde olur.
- **Nöron ağı:** LG'nin havalı ekranının tabletteki hali (`static/gosterge.js`, veriler `GET /api/gosterge`), kişinin ekran renginde.
  Herkes kendi görevlerini ve alarmlarını görür; GitHub işleri ve harcama sadece `-github-kisi`'de. Bir kez dokununca yüze döner.
  Tablet yetişemezse kare hızını kendisi düşürür; pilde 10 dakika dokunulmazsa yüze döner, şarjdayken açık kalır.
- **Aile mesajı:** Menü → Ev → Aile mesajı. Bir kişiye ya da herkese yazılır; onun ekranında gözlerin altında kart olarak çıkar, kısa bir zil çalar,
  sonra robotu okur (sesi seçilmemiş kişide sadece zil ve yazı). Liste, panel ya da başka bir kart açıksa üstte bant olur. Dokunulana kadar durur, yollayan "görüldü"yü görür;
  ekranı kapalı olan açınca alır. Kiara'ya "Cem'e yemek hazır de" ya da "tell Cem dinner is ready" de denir. Mesajın içi günlüğe ve LG ekranına
  yazılmaz, yapay zekaya gitmez. Ses, diğer cevaplarla aynı ücret freninden geçer ve her mesaj bir kez okunur.
- **Alışkanlıklar:** su, ilaç, kitap ya da kişinin yazdığı; kaç gün üst üste yapıldığını sayar, son 7 gün sonradan da işaretlenebilir.
  Bugün daha yapılmadıysa seri bozulmaz. Sadece sahibi görür.
- **Ev işleri:** bulaşık, çöp gibi işlerin sırası her pazartesi kendiliğinden sonraki kişiye geçer; "Sıradakine geçir" sırayı elle kaydırır. Ortaktır.
- **Yemek menüsü:** haftanın yemekleri ve malzemeleri. Malzemeye dokununca ortak alışveriş listesine eklenir (zaten bekliyorsa ikinci kez eklenmez).
  Eski yemek yeniden seçilince malzemeleri de gelir. Ortaktır. (Bu dördü: `internal/core/ev.go`, `static/ev.js`.)
- **Alışveriş:** (Menü → Ev) herkesin ortak listesi; günün görevlerine ve "yeni" sayacına karışmaz.
- **Müzik:** şarkılar netbook'ta `/var/lib/kiara/muzik` içinde (mp3, m4a). Bilgisayardan menü → Müzik → "+ Şarkı ekle"
  ile yüklenir, hangi cihazda basılırsa orada çalar, Kiara konuşurken kısılır. Diskte 5 GB'tan az kalınca yükleme durur.
- **Fotoğraflar:** kutuya basınca fotoğraflar 8 saniyede bir sırayla geçer, dokununca yüz döner; kendiliğinden asla açılmaz.
  Sağ alttaki "+" albümü açar: telefondan ya da bilgisayardan eklenir, her fotoğrafı "Aile" ya da "Sadece ben" görür, sadece ekleyen
  siler. Yükleyen cihaz fotoğrafı 1024 piksele küçültür (konum bilgisi de silinir), netbook `/var/lib/kiara/foto` içinde saklar.
  Gece yedeğine girmez: asılları telefonda da kalsın.
- **Takvim:** ay görünümü (`static/takvim.js`). Resmi tatiller, bayramlar ve kandiller hazır gelir (`internal/takvim/tatil.go`; dini günler
  Diyanet'in listesinden, 2031'e kadar). Güne dokununca doğum günü, hatırlatma ya da not eklenir; hatırlatma ve notlar kişiye özeldir ve
  "hatırlatmalarım", "notlarım" ile aynı kayıtlardır. Doğum günlerini herkes görür ve silebilir.
- **Notlar ve Anımsatıcılar:** menüde iki kutu, takvime girmeden not ve hatırlatma (`static/notlar.js`). Takvimle aynı kayıtlardır; hatırlatmaya gün ve saat
  verilir. "Bütün gün" seçilirse çalmaz: o gün 7'den gece yarısına kadar gözlerin altında kart olarak durur, dokununca bir saatliğine kapanır
  (kaldırmak için listeden silinir). Aynı seçenek takvimde de vardır.
- **Zamanlı kartlar:** Takvim → Kartlar. Kişi ne görüneceğini (günün özeti, UV, hava, kendi yazısı), saat aralığını (07:15 - 08:00) ve günleri
  (her hafta ya da bir kez) seçer; kart o aralıkta gözlerin altında durur. Araya başka kart girerse sonra geri gelir, dokununca o cihazda o gün kapanır.
  Alarm seçilirse kart çıkarken zil çalar: ilk dokunuş susturur, dokunulmazsa 40 saniyede susar. Zil netbook'ta üretilir (Google'a gitmez),
  "Sesi kapat" onu susturmaz; iPad 1 çalamaz. Kartlar kişiye özeldir, yapay zeka kullanmaz (`internal/araclar/kart.go`, `static/kart.js`).
- **Sabah özeti:** sabah 5 ile 12 arasında ekrana ilk dokunuşta, kişi başı günde bir kez: selam, hava, açık görevler, son bir günde gelen
  okunmamış mail sayısı. Kart olarak çıkar, sesli de okunur (kartta görev adları da yazar, seste sadece sayılar). İstenen saatte ve alarmla
  çıksın diye zamanlı kartta "Günün özeti" seçilir: zil çalar, susunca özet okunur; o gün ilk dokunuşta bir daha çıkmaz.
  Her zaman: menü → robotun adı → Günün özeti, ya da "günaydın" (`internal/araclar/ozet.go`).
- **Pomodoro:** menü → Zamanlayıcı → Pomodoro ya da "pomodoro başlat". 25 dakika çalış, 5 dakika mola, 4 tur. Çalışırken yüz odaklanır,
  gözlerin altında geri sayım durur, Kiara uyumaz; her geçişte zil çalar ve söyler. "Durdur" bitirir. Sayaç netbook'tadır, sayfa yenilense de
  sürer; herkesinki ayrıdır (`internal/araclar/pomodoro.go`, `static/pomodoro.js`).
- **Doğum günü:** o gün saat 7'den sonra herkesin yüzünde bir kez kutlama kartı ve kişinin fotoğrafı çıkar, dokunulana kadar durur.
  Ekranı kapalı olan, o gün açınca görür. Fotoğraf aile albümünden seçilir.
- **Hesap makinesi:** tamamen cihazda çalışır (`static/hesap.js`).
- **Pil:** %20 altında "lütfen tableti şarja takın", şarjda %80'i geçince "şarjdan çıkarabilirsiniz".
  e-tab pilini okutmadığı için orada süreye göre hatırlatır: 2 saatte bir tak / çıkar, karttaki "Şarja takıldı" / "Şarjdan çıkarıldı" düğmesiyle (`yuz.js`, `SARJ_ARASI`).
- **Renkler:** herkesin iki rengi var, ikisi de menüde "İsim, renk ve süs"ten seçilir.
  Ekran rengi (`users.color`): menü, kartlar, paneller, liste, avatar, tabletteki ve netbook'taki LG ekranı (netbook'unki `-github-kisi`'nin rengi).
  Göz rengi (`gorunum.goz_rengi`): sadece gözler; seçilmezse ekranla aynı. Sayfayı boyayan tek dosya `static/tema.js`.
  Son yüz cihazda saklanır (`kiara-son-yuz`), sayfa yenilenince robot sunucuyu beklerken de kendi renklerindedir.
- **Kişiye özel görünüm:** aynı panelde robotun adı, göz şekli (yuvarlak/kare/daire/badem),
  kirpik, yanak ve takılar (toka: fiyonk/kalp/yıldız, gözlük: yuvarlak/kare/güneş, başına: parti şapkası/taç/kulaklık, boynuna: papyon),
  her takının rengi ayrı. Kişinin kaydına yazılır (`POST /api/me/gorunum`, `/api/me` içinde `gorunum`),
  aynı kişinin açık bütün ekranları anında güncellenir.
  - **Yeni takı eklemek:** `static/yuz-takilar.js`'e bir çizim fonksiyonu + `internal/core/look.go`
    içindeki `Accessories` listesine aynı ad. Ayar ekranı kendiliğinden gösterir.
- Sunucu yüzü yönetebilir: `POST /api/yuz` `{"mod":"gosteriyor","baslik":"...","satirlar":["..."],"sure":20}`
  (Go içinden `Server.SetFace`). Cevaplar, alarmlar, mail ve GitHub kartları da bu yoldan çıkar.

## Kiara'ya yazmak

Menüde robotun adı → Yaz, yazışma sayfasını açar. Kutunun altında hızlı düğmeler vardır (saat, hava, 5 dk...).
Cümle önce aşağıdaki yapay zekasız araçlara bakar; onlara ait değilse Claude Haiku 5.5'e gider. Cevap orada yazılır,
soran kişinin yüz ekranında da kart olarak çıkar.

- Yapabildikleri: görev ekle (kişisel, aile, alışveriş), bitir, listele, ekranda göster.
  **Silme:** Kiara hemen silmez, ekranda Evet/Hayır çıkar; silme sadece Evet'e basınca olur.
  Kimse başkasının kişisel görevine dokunamaz (ekrandaki kurallarla aynı).
- Konuşma tarzı: sıcak, biraz esprili, 1-3 cümle. Herkesin robotu kendi adıyla ve kişinin dilinde konuşur;
  English seçene hep İngilizce cevap verir ("translate et" deyince Türkçesini söyler).
- Kiara son 10 dakikanın konuşmasını hatırlar ama görevler için her seferinde listeye yeniden bakar
  (ekrandan yapılan değişiklikleri kaçırmasın diye). Bir hata olursa konuşma kendiliğinden sıfırlanır.
- **Frenler:** aylık bütçe (varsayılan 3 $, ay başında sıfırlanır), kişi başı günlük 20 mesaj
  (`-sinirsiz` listesindekiler hariç; liste boşsa sınır herkese). Console'daki harcama limiti en son fren.
  `kiara harcama` bu ayın harcamasını kişi kişi gösterir.
- **GitHub:** `KIARA_GITHUB_TOKEN` ve `-github-kisi` varsa o kişinin (son 14 günde push olan) depolarına 5 dakikada bir
  GitHub API'siyle bakar: açık PR'lar, kontroller geçti/kırık, son 24 saatte birleşenler.
  Yeni PR, kırılan test ve birleşmede onun yüzünde kart çıkar. Hepsi menüde robotun adı → GitHub sayfasında durur
  (açık PR'lar ve son 7 günde birleşenler); karttaki "Hepsini gör" de orayı açar. Bilgiyi sadece o görür.
  Sadece okur; GitHub Actions dakikası harcamaz.
  Anahtar: fine-grained, "All repositories", sadece Read-only: Pull requests, Actions, Commit statuses
  (Metadata kendiliğinden). "Checks" izni yoksa testleri Actions'tan, o da yoksa commit durumlarından okur.

## Yapay zekasız araçlar

Bunlar Claude'a hiç gitmez, cümleyi anlamak için bile. Kiara cümleyi kendi
kalıplarıyla anlar (Türkçe ya da İngilizce, Türkçe harfsiz yazım da olur);
eksik bir şey varsa geri sorar ("Kaç dakika kurayım?"). API anahtarı olmasa da
çalışırlar.

| Ne | Örnek |
|---|---|
| Saat, tarih | "saat kaç", "bugün günlerden ne" |
| Hesap | "12*3+4", "2,5 çarpı 4", "100 bölü 8" |
| Zamanlayıcı | "5 dakika kur", "yarım saatlik zamanlayıcı", "ne kadar kaldı", "zamanlayıcıyı iptal et" |
| Pomodoro | "pomodoro başlat", "pomodoro ne kadar kaldı", "pomodoroyu durdur" |
| Günün özeti | "günaydın", "günün özeti", "good morning" |
| Hatırlatma | "yarın sabah 9'da annemi aramayı hatırlat", "20 dakika sonra çayı hatırlat", "yarın öğleden sonra ...", "yarın 7'ye alarm kur", "hatırlatmalarım", "2. hatırlatmayı iptal et" |
| Not | "not al: süt bitti", "... diye not al", "notlarım", "2. notu sil" |
| Hava, UV | "hava nasıl", "yarın hava", "bugün UV kaç", "güneş kremi lazım mı" |

- Hava ve UV Open-Meteo'dan gelir (ücretsiz, anahtarsız). Konum: `-konum-adi Paris -enlem 48.85 -boylam 2.35`; verilmezse hava ve UV kapalıdır.
- Her gün `-uv-saat 08:30`'da herkesin yüzüne kendi dilinde UV kartı çıkar (UV 3+ krem, 6+ uyarı). Netbook o saatte kapalıysa 1 saat içinde açılırsa yine gösterir.
- Çalan hatırlatma ve zamanlayıcı sadece sahibinin ekranlarında 5 dakika görünür: önce 3 kez zil çalar, sonra ses açıksa söylenir. Netbook kapalıyken geçen hatırlatmalar açılınca "geç kaldım" diye çalar.
- Notlar ve hatırlatmalar kişiye özeldir.

## Kiara'yla konuşmak

Yüzde basılı tut (ya da çift dokun, robotun adının yazdığı kutuya bas), sonra **Konuş**'a bas.
Kiara dinler, sen susunca söylediğini yazıya çevirtir, yazılmış mesaj gibi cevaplar (önce yapay zekasız araçlar, sonra Claude), cevabı söyler ve yine dinler. Konuşmazsan ya da "tamam",
"teşekkürler" dersen biter. Dokunmak dinlerken sözü bitirir, Kiara konuşurken lafını keser. Uyandırma kelimesi
yoktur; Kiara sadece konuşma sürerken dinler. Görev silme onayına sesle "evet" ya da "hayır" denebilir.

- Mikrofon Android tabletteki eski Chrome'da çalışır. Yeni tarayıcılar `http` adreste mikrofonu açmaz, iPad 1'de
  mikrofon desteği yoktur; oralarda Konuş bunu söyler.
- Chrome `http` adreste mikrofon iznini hatırlamaz. Her sohbette sormasın diye mikrofon sohbetten sonra susturulup
  30 dakika tutulur (kayıt yapılmaz); sonra, ekran kapanınca ya da sayfadan çıkınca bırakılır ve izin yeniden sorulur.
- Yazıya çeviren Groq'tur (Whisper, `internal/kulak`). `KIARA_GROQ_KEY` yoksa Kiara dinleyemez.
  **Hesaba kart ekleme:** kartsız ücretsiz hesaptan para çekilemez.
- **Fren:** günde en çok 100 kayıt (herkes birlikte, kayıt en çok 20 saniye). Her kayıt gönderilmeden ÖNCE
  veritabanına yazılır, sınır dolunca ya da sayaç yazılamazsa hiç gönderilmez. `-dinle-gun-sinir` ile sadece düşer.
- Yavaş Wi-Fi için kayıt tabletten dörtte bire (ADPCM) küçülmüş gider.
  Yollama uzarsa yüzde yüzdesi yazar, 60 saniyede ulaşmazsa Kiara bunu söyler.
- Ses kaydı netbook'ta saklanmaz, söylenenler günlüğe yazılmaz.

Anahtarı ekleyince dene (tek kayıt gider, sonra frenin tuttuğunu gösterir):

```
sudo systemd-run --pipe --wait -p User=kiara -p EnvironmentFile=/etc/kiara/kiara.env /usr/local/bin/kiara dinle-dene
```

## Kiara'nın sesi

Kiara cevabını yazdıktan sonra e-tab'daki yüzden söyler (Google Chirp 3 HD). Yazışma sayfasında cevabın yanında
"Dinle" düğmesi çıkar (eski iPad kendiliğinden ses çalamaz). `KIARA_GOOGLE_TTS_KEY` ya da `-sesler` yoksa ses kapalıdır.

- Kimin sesi ne: `-sesler "Efe=Leda:en:jarvis,Cem=Enceladus:tr"`. Listede olmayanın sesi yoktur.
  Cevap başka dildeyse (ör. "translate et") aynı ses o dilde okur.
- Jarvis efekti netbook'ta, programın içinde uygulanır (`internal/ses/efekt.go`); ffmpeg gerekmez.
- "Sesi kapat/aç" ve geçici "Ses denemesi" menüde Durum sayfasında. Deneme Google'a gitmez, anahtarsız da çalışır;
  efektin ne kadar sürdüğü günlüğe yazılır. Sayfa açılınca ses için ekrana bir kere dokunmak gerekir.
- Söylenmiş cümleler `/var/lib/kiara/ses` içinde saklanır (en çok 300 MB), tekrar söylenince Google'a gidilmez.

**Ücret freni.** Google ayda 1.000.000 harfe kadar bedava, sonrası milyon harf başına 30 $. Kiara:

- her istekten ÖNCE harfleri veritabanına yazar (herkes birlikte, yeniden başlayınca silinmez);
- ayda 800.000 ya da günde 30.000 harfte durur, sadece yazıyla cevap verir. Bu sayılar koddadır:
  `-ses-ay-sinir` ve `-ses-gun-sinir` ile sadece düşürülebilir;
- başarısız isteği de sayar ve asla yeniden denemez; sayaç yazılamazsa ya da saat geri gitmişse hiç istek göndermez.

Sesi açmadan önce freni netbook'ta dene (gerçek Google'a `-sesler` listesindeki ilk sesle tek cümle, 21 harf gider):

```
sudo systemd-run --pipe --wait -p User=kiara -p EnvironmentFile=/etc/kiara/kiara.env /usr/local/bin/kiara ses-dene
```

`kiara harcama` sayacı da gösterir. Sayaç sadece Kiara'nın harflerini bilir: aynı Google hesabını
başka bir yerde ses için kullanma. Kiara'nın dışındaki frenler (Google bütçe uyarısı, kota) hesaptan ayarlanır.

## Mail

Menüdeki Mail kutusunda okunmamış mail sayısı, kimden geldiği ve konusu görünür; yeni mail gelince yüzde
20 saniyelik kart çıkar. Yapay zeka kullanmaz, sesli okumaz, ek masrafı yoktur.

- Gmail'e IMAP ile 2 dakikada bir bakar (`-mail-aralik`), sadece gelen kutusunun "Birincil" bölümüne:
  Tanıtımlar ve Sosyal sayılmaz.
- Sadece okur: kutuyu salt okunur açar, maillerin içini indirmez, okundu yapmaz. Başlıklar diske ve günlüğe yazılmaz.
- Herkes sadece kendi mailini görür. PIN istemediği için LG ekranında mail kartı çıkmaz.
- Uygulama şifresi veritabanında şifreli durur, anahtarı ayrı dosyadadır (`/var/lib/kiara/mail.anahtar`) ve gece
  yedeğine girmez. Netbook'ta root olan biri yine de açabilir. Uygulama şifresi bütün posta kutusunu açar: kimseyle
  paylaşma; şüphelenirsen Google hesabından sil.

Bağlamak (Google'da 2 adımlı doğrulama açık olmalı; şifre https://myaccount.google.com/apppasswords adresinden alınır):

```
ssh -t <kullanici>@<netbook-ip> 'sudo -u kiara kiara mail-ekle -ad Efe'
```

Şifreyi önce Google'da dener, çalışırsa kaydeder; yeniden başlatma gerekmez. Kaldırmak: `kiara mail-sil -ad Efe`.
Google hesap şifresi değişirse uygulama şifreleri silinir; Kiara haber verir, komut yeni şifreyle tekrarlanır.

## claude.ai'den Kiara (MCP)

Kiara, claude.ai'ye "custom connector" olarak eklenebilir: telefondaki ya da bilgisayardaki
Claude'a "Kiara'ya süt ekle", "Kiara'nın ekranında göster" denir. Bu konuşmalar claude.ai
aboneliğinden gider, Kiara'nın API bütçesine dokunmaz. İstekler `-mcp-kisi` adına yapılır; boşsa MCP kapalıdır.

Araçlar: `kiara_gorevler`, `kiara_gorev_ekle`, `kiara_gorev_bitir`, `kiara_gorev_sil` (yıkıcı diye
işaretli, claude.ai onay sorar), `kiara_ekranda_goster`, `kiara_harcama`, `kiara_github` (anahtar varsa).

Güvenlik: MCP ayrı bir kapıda (`127.0.0.1:8787`, sadece netbook'un kendisi erişebilir) ve sadece
`/mcp/<gizli>` adresinde çalışır; başka her adres 404. İnternete sadece bu kapı Tailscale Funnel ile
açılır; Kiara'nın sayfası (80) dışarı çıkmaz.

Kurulum (netbook):

```
sudo -u kiara kiara gizli-uret              # çıkan değeri kiara.env'e KIARA_MCP_SECRET= olarak ekle
sudo systemctl restart kiara
curl -fsSL https://tailscale.com/install.sh | sh
sudo tailscale up                           # çıkan bağlantıdan giriş yap
sudo tailscale funnel --bg 8787             # ilk seferde Funnel'ı açmak için bağlantı verir
```

claude.ai → Ayarlar → Connectors → Add custom connector: `https://<netbook>.<tailnet>.ts.net/mcp/<gizli>`.
Gizli değer sızarsa: yenisini üret, kiara.env'i değiştir, Kiara'yı yeniden başlat, bağlayıcıyı güncelle.

## LG'nin kendi ekranı

Netbook'un ekranında masaüstü ya da tarayıcı olmadan çalışan "havalı ekran": ayrı küçük bir program
(`kiara-ekran`) 128x37 harflik bir tuvali doğrudan ekran belleğine (`/dev/fb0`) çizer. Saniyede 20 kare,
sadece değişen kareler yazılır; netbook yetişemezse kendiliğinden yavaşlar.

- Kutular: Kiara'nın gözleri, sistem grafikleri, dönen nöron ağı, agent işleri (GitHub), bugün
  (görevler, harcama, hava, UV), düşünce akışı, ses. Hepsi gerçek veri; sadece köşedeki onaltılık sayılar süs.
- Kiara düşünürken / cevap verirken, görev eklenince ve PR birleşince ekran da tepki verir.
- 02:00-08:00 arasında 30 dakika hiçbir şey olmazsa uyku saatine geçer; bir tuş ya da bir olay uyandırır.
- LG'nin klavyesinden Kiara'ya yazılır: yazmaya başla, Enter gönderir, Esc siler. Silme sorusuna E / H.
  Yazılanlar ekranın sahibi (`-github-kisi`) adına gider, PIN sormaz (sadece LG'nin kendi klavyesinden olur).
- Ekrandaki yazılar ekranın sahibinin dil ayarına uyar (Türkçe / English), ayar değişince hemen döner.
- Görevler ve GitHub sadece `-github-kisi`'nindir; boşsa bu kutular da boş kalır. Başkasının kişisel görevinin başlığı görünmez.
- Veriler `GET /api/ekran` akışından gelir. Giriş istemez, o yüzden sadece netbook'un kendisine açıktır.

```
./scripts/ekran-deneme.sh        # hiçbir şey kurmadan 45 saniye dene, hız raporu yazar
./scripts/deploy.sh ekran        # kur ve aç (her açılışta kendisi başlar)
./scripts/deploy.sh ekran-kapat  # kapat, normal giriş ekranına dön
```

Ekran açıkken LG'nin klavyesinden giriş: Ctrl+Alt+F2, geri dönmek için Ctrl+Alt+F1.
Ayarlar `kiara-ekran` seçenekleriyle: `-fps 20 -gece 2-8 -gece-sessiz 30m`. Günlük: `journalctl -u kiara-ekran`.
Harfler `scripts/yazi-uret.py` ile üretilir (IBM Plex Mono, OFL lisansı `internal/ekran/yazi-LISANS.txt`).

## Kurulum (geliştirme bilgisayarından)

```
git clone https://github.com/ecedeliormanli/kiara-desk-assistant.git && cd kiara-desk-assistant
export KIARA_HOST=<kullanici>@<netbook-ip>   # kalıcı olsun diye ~/.bashrc'ye de yazılabilir
./scripts/deploy.sh
```

Her güncellemede de aynı komut: `git pull && ./scripts/deploy.sh`.

Kullanıcı eklemek (netbook'ta, servis bir kez çalıştıktan sonra):

```
ssh -t <kullanici>@<netbook-ip> 'sudo -u kiara kiara kullanici-ekle -ad Efe -renk "#e91e63" -pin 1234'
```

Renkler ve süs menüden (İsim, renk ve süs) değiştirilir.

Diğer komutlar: `kiara kullanicilar`, `kiara renk-degistir -ad Efe -renk "#ff70b5" -goz "#ff2d78"`, `kiara pin-degistir -ad Efe -pin 4321`,
`kiara yedekle -dosya /tmp/kiara.db`, `kiara harcama`. Hepsi: `kiara` (seçeneksiz). Günlükler: `journalctl -u kiara -f`.

### Anahtarlar ve ayarlar

Anahtarlar koda ve depoya girmez. Netbook'ta `/etc/kiara/kiara.env` içindedir (sahibi root, `chmod 600`). Hiçbiri zorunlu
değil: eksik olanın özelliği kapalı kalır, gerisi çalışır. Dosya değişince `sudo systemctl restart kiara`.

```
ANTHROPIC_API_KEY=sk-ant-...        # Kiara'nın aklı
KIARA_GITHUB_TOKEN=github_pat_...   # GitHub takibi
KIARA_GOOGLE_TTS_KEY=...            # ses
KIARA_GROQ_KEY=gsk_...              # dinleme
KIARA_MCP_SECRET=...                # claude.ai bağlayıcısı (kiara gizli-uret)
```

Eve özel ayarların depoda varsayılanı yoktur; aynı dosyadan ya da `kiara serve` seçeneğinden gelir (ikisi de varsa seçenek geçerlidir):

| Seçenek | Ortam değişkeni | Boşsa |
|---|---|---|
| `-sinirsiz` | `KIARA_SINIRSIZ` | günlük sınır herkese |
| `-ingilizce` | `KIARA_INGILIZCE` | herkes Türkçe başlar |
| `-github-kisi` | `KIARA_GITHUB_KISI` | GitHub takibi kapalı, netbook ekranında görev yok |
| `-mcp-kisi` | `KIARA_MCP_KISI` | MCP kapalı |
| `-konum-adi`, `-enlem`, `-boylam` | `KIARA_KONUM_ADI`, `KIARA_ENLEM`, `KIARA_BOYLAM` | hava ve UV kapalı |
| `-sesler` | `KIARA_SESLER` | ses kapalı |

Anahtarların ve ayarların boş listesi: `.env.example`. Öbür ayarlar sadece seçenektir, ör. `-ay-butce 3 -gunluk-sinir 20 -github-aralik 5m`.
Hepsi: `kiara serve -h`. `-ingilizce` sadece dilini henüz seçmemiş kişinin hangi dille başlayacağıdır.

## Yapı

```
cmd/kiara             komut satırı ve sunucu (serve.go her şeyi birbirine bağlar)
cmd/kiara-ekran       LG'nin ekran programı
internal/core         iş kuralları; sayfalar, Kiara ve claude.ai aynı fonksiyonları çağırır
internal/store        SQLite (modernc.org/sqlite, cgo yok, 32-bit derlenir)
internal/web          HTTP API, SSE ve gömülü sayfalar (static/)
internal/akil         Kiara'nın aklı: Claude ile konuşma, araçlar, bütçe (LLM arayüzü: sağlayıcı değişebilir)
internal/araclar      yapay zekasız araçlar: saat, hesap, zamanlayıcı, hatırlatma, not, hava
internal/ses          Kiara'nın sesi: Google TTS, ücret freni, Jarvis efekti
internal/kulak        Kiara'nın kulağı: sesten yazıya (Groq) ve kullanım freni
internal/mail         Gmail takibi (salt okunur)
internal/github       GitHub takibi (salt okunur)
internal/mcpsrv       claude.ai bağlayıcısı (MCP sunucusu)
internal/ekran        LG ekranının çizimi (veri/: sunucuyla ortak mesajlar)
internal/takvim       Türkçe ay ve gün adları, resmi tatiller, bayramlar ve kandiller
deploy/               systemd servisleri
scripts/              deploy.sh (kurulum), ekran-deneme.sh, yazi-uret.py
```

Sayfa dosyaları (`internal/web/static`, hepsi ES5): `app.js` giriş, görevler, yazışma ve canlı bağlantı; `yuz.js` yüz, menü,
ses ve konuşma; `yuz-takilar.js` takılar; `gosterge.js` tabletteki LG ekranı; `muzik.js`, `mail.js`, `github.js`, `hesap.js`, `takvim.js`, `notlar.js`, `kart.js`, `ev.js` paneller; `pomodoro.js` geri sayım;
`foto.js` fotoğraf çerçevesi ve albüm;
`kulak.js` mikrofon; `tema.js` renkler; `dil.js` İngilizce yazılar; `ortak.js` ortak yardımcılar.

## API

| Yöntem | Yol | Ne yapar |
|---|---|---|
| GET  | /api/users | avatar listesi (giriş gerekmez) |
| POST | /api/login | `{user_id, pin}` → oturum çerezi |
| POST | /api/logout | oturumu kapatır |
| GET  | /api/me | giriş yapan kişi: adı, dili, renkleri, robotu |
| POST | /api/me/gorunum | renkler ve süs (`ekran_rengi`, `goz_rengi`, `goz_sekli`, `takilar`...) |
| POST | /api/me/assistant | `{name}` robotun adı |
| POST | /api/me/dil | `{dil: "tr"\|"en"}` |
| GET  | /api/board | kişisel, aile ve alışveriş listeleri |
| POST | /api/tasks | `{list: "kisisel"\|"aile"\|"alisveris", title}` |
| POST | /api/tasks/{id}/done | `{done: true\|false}` |
| POST | /api/tasks/{id}/delete | görevi siler |
| POST | /api/seen | "yeni" sayacını sıfırla |
| GET  | /api/events | canlı güncelleme (SSE); herkes sadece kendini ilgilendireni alır |
| GET  | /api/ekran | LG ekranının SSE akışı (sadece netbook'un kendisinden) |
| POST | /api/ekran/yaz, /api/ekran/onay | LG klavyesi: `/api/kiara` ile aynı, ekranın sahibi adına (sadece netbook'un kendisinden) |
| GET  | /api/mail | kişinin okunmamış mailleri |
| GET  | /api/github | GitHub sayfası: açık PR'lar, son 7 günde birleşenler (sadece `-github-kisi`, başkasına `var: false`) |
| GET, POST | /api/muzik | şarkı listesi, şarkı yükleme (`?ad=`) |
| GET  | /api/muzik/{ad} | şarkının kendisi (listedeki anahtarla) |
| POST | /api/muzik/{ad}/sil | şarkıyı siler |
| GET, POST | /api/foto | görebildiği fotoğraflar, küçültülmüş JPEG yükleme (`?aile=1`) |
| GET  | /api/foto/{id}.jpg, {id}-kucuk.jpg | fotoğraf ve albümdeki küçüğü |
| POST | /api/foto/{id}/aile, /api/foto/{id}/sil | `{aile: true\|false}`, silme (sadece ekleyen) |
| GET, POST | /api/takvim | `?ilk=2027-03-01&son=2027-03-31`; ekleme `{tur: "dogum"\|"hatirlatma"\|"not", gun, saat, yazi, yil, foto}` |
| GET | /api/notlar | kişinin notları ve bekleyen hatırlatmaları |
| POST | /api/takvim/{tur}/{id}/sil | takvim kaydını siler |
| GET, POST | /api/kartlar | kişinin zamanlı kartları; ekleme (`id: 0`) ve değiştirme |
| POST | /api/kartlar/{id}/sil | kartı siler |
| GET  | /api/kartlar/simdi, /api/kartlar/{id}/dene | şu an durması gereken kartlar; kartı hemen görmek |
| GET  | /api/kartlar/zil | alarmın sesi (WAV) |
| POST | /api/ozet/sabah | sabahın ilk dokunuşu: özet kartı ya da `null` |
| GET  | /api/pomodoro | süren pomodoro ya da `null` |
| GET, POST | /api/ev/mesaj | son mesajlar; yollama `{kime, yazi}` (`kime: 0` herkes) |
| GET  | /api/ev/mesaj/yeni | kişinin daha görmediği mesajlar |
| POST | /api/ev/mesaj/{id}/soyle, /api/ev/mesaj/{id}/goruldu | robot okusun (bir kez); görüldü |
| GET, POST | /api/ev/aliskanlik | kişinin alışkanlıkları; ekleme `{ad}` |
| POST | /api/ev/aliskanlik/{id}/gun, /api/ev/aliskanlik/{id}/sil | `{gun, yapildi}`; silme |
| GET, POST | /api/ev/is | ev işleri ve bu hafta kimde; ekleme `{ad, sira: [kişi]}` |
| POST | /api/ev/is/{id}/devret, /api/ev/is/{id}/sil | sıradakine geçirir; siler |
| GET, POST | /api/ev/yemek | `?gun=` haftanın menüsü; `{gun, ad, malzemeler}` (boş ad siler) |
| POST | /api/ev/yemek/eksik | `{ad}` malzemeyi alışveriş listesine ekler |
| GET  | /api/gosterge | tabletteki LG ekranının verileri |
| POST | /api/yuz | yüzün modunu değiştir / kart göster |
| POST | /api/kiara | `{mesaj}` → `{cevap, onay?, ses?}` Kiara'ya yaz |
| POST | /api/kiara/onay | `{id, evet}` silme onayı |
| POST | /api/dinle | WAV kaydı → `{duydum}` (yazıya çevirir) |
| GET  | /api/ses/{id} | bir cevabın sesi (WAV, sadece sahibine) |
| GET  | /api/ses/deneme | ses denemesi, Google'a gitmez |
| GET  | /manifest.json, /simge.png | ana ekran simgesi (`?k=` kişi) |

İlk iki satır, `/api/muzik/{ad}`, `/manifest.json`, `/simge.png` ve `/api/ekran` dışında hepsi oturum çerezi ister.

## Geliştirme

```
go vet ./... && go test ./...
go run ./cmd/kiara kullanici-ekle -db build/dev.db -ad Efe -pin 1234
go run ./cmd/kiara serve -db build/dev.db -adres :8080 -yedek-klasoru build/yedek -muzik-klasoru build/muzik -foto-klasoru build/foto
```

- `static/` içindeki JavaScript ES5 kalmalı: e-tab'da Chrome 42, iPad 1'de iOS 5 var. Ok fonksiyonu, `let`, `fetch`,
  flexbox, grid ve CSS değişkeni yok.
- Kişinin renginde olacak bir şeyin rengi CSS'e değil `tema.js`'e, her yeni yazının İngilizcesi `dil.js`'e yazılır.
- Ses ve dinleme frenleri (`internal/ses`, `internal/kulak`) gevşetilmez: para çekilmesini önleyen onlardır.
- `KIARA_EKRAN_PNG=klasör go test ./internal/ekran` LG ekranının sahnelerini resim olarak yazar.
