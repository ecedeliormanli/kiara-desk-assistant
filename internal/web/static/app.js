/* Kiara ekranı. ES5 ile yazıldı: iOS 5 Safari ve Android 4.2 Chrome 42'de çalışmalı.
   (ok fonksiyonu, let/const, class, fetch, Promise yok.)

   Tek adres: aynı sayfada hem yüz (yuz.js) hem liste var; her cihazda yüzle
   başlar. Eski /yuz.html simgeleri de bu sayfayı açar. */
(function () {
  'use strict';

  var durum = { ben: null, secilen: null, pin: '', liste: 'kisisel', pano: null, kaynak: null, gun: null };

  var LISTE_SURESI = 2 * 60 * 1000; // tablette listeye bu kadar dokunulmazsa yüz geri gelir

  // Android tabletler adlarında "Mobile" yazmaz; yazarsa ekran genişliği ayırır. Yeni iPad kendini Mac sanır.
  function tabletMi() {
    var ua = navigator.userAgent;
    if (/^\/yuz\.html/.test(location.pathname) || /iPad/.test(ua)) { return true; }
    if (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1) { return true; }
    return /Android/.test(ua) && (!/Mobile/.test(ua) || Math.min(screen.width, screen.height) >= 600);
  }
  var TABLET = tabletMi();
  var yuzAcik = false;
  var sonIslem = new Date().getTime();

  // id: 'yuz' ya da liste tarafındaki ekranlardan biri
  function goster(id) {
    var yuz = id === 'yuz';
    if (yuz && document.activeElement && document.activeElement.blur) { document.activeElement.blur(); } // klavye kapansın
    document.documentElement.className = yuz ? 'yuz-acik' : '';
    $('yuz').className = yuz ? '' : 'gizli';
    sonIslem = new Date().getTime();
    if (yuz !== yuzAcik) {
      yuzAcik = yuz;
      window.scrollTo(0, 0);
      if (yuz) { YUZ.ac(); } else { YUZ.kapat(); }
    }
    var ekranlar = ['giris', 'pin', 'pano', 'sohbet'];
    for (var i = 0; i < ekranlar.length; i++) {
      $(ekranlar[i]).className = 'ekran' + (ekranlar[i] === id ? '' : ' gizli');
    }
  }
  function basHarf(ad) { return ad ? ad.charAt(0).toLocaleUpperCase() : '?'; }

  function istek(yontem, yol, veri, tamam, hata) {
    var x = new XMLHttpRequest();
    x.open(yontem, yol, true);
    x.setRequestHeader('Content-Type', 'application/json');
    x.onreadystatechange = function () {
      if (x.readyState !== 4) { return; }
      var cevap = null;
      try { cevap = JSON.parse(x.responseText); } catch (e) { cevap = null; }
      if (x.status >= 200 && x.status < 300) {
        if (tamam) { tamam(cevap); }
      } else if (x.status === 401 && yol !== '/api/login') {
        cikisYapildi();
      } else if (hata) {
        hata(DIL.T((cevap && cevap.error) || 'Bağlantı sorunu'));
      }
    };
    x.send(veri ? JSON.stringify(veri) : null);
  }

  /* ---- Kim geldi? ---- */
  function kisileriGoster() {
    istek('GET', '/api/users', null, function (kisiler) {
      var html = '';
      if (!kisiler.length) {
        html = '<p class="bos-liste">Henüz kullanıcı yok. Netbook\'ta "kiara kullanici-ekle" ile ekle.</p>';
      }
      for (var i = 0; i < kisiler.length; i++) {
        var k = kisiler[i];
        html += '<div class="kisi" data-i="' + i + '"><span class="avatar" style="background:' + kacis(k.color) + '">' +
          kacis(basHarf(k.name)) + '</span><span class="ad">' + kacis(k.name) + '</span></div>';
      }
      $('kisiler').innerHTML = html;
      var kutular = $('kisiler').getElementsByTagName('div');
      for (var j = 0; j < kutular.length; j++) {
        kutular[j].onclick = (function (k) { return function () { pinSor(k); }; })(kisiler[kutular[j].getAttribute('data-i')]);
      }
      $('giris-alt').className = durum.ben ? '' : 'gizli';
      goster('giris');
    }, function () { setTimeout(function () { if (!durum.ben) { kisileriGoster(); } }, 5000); });
  }

  /* ---- PIN ---- */
  function tusTakimiKur() {
    var tuslar = ['1', '2', '3', '4', '5', '6', '7', '8', '9', '', '0', '⌫'];
    var html = '';
    for (var i = 0; i < tuslar.length; i++) {
      html += '<span class="tus' + (tuslar[i] === '' ? ' bos' : '') + '" data-t="' + tuslar[i] + '">' + tuslar[i] + '</span>';
    }
    $('tus-takimi').innerHTML = html;
    var el = $('tus-takimi').getElementsByTagName('span');
    for (var j = 0; j < el.length; j++) {
      el[j].onclick = function () { tusaBasildi(this.getAttribute('data-t')); };
    }
  }

  function pinSor(kisi) {
    durum.secilen = kisi;
    durum.pin = '';
    $('pin-kim').innerHTML = '<span class="avatar kucuk" style="background:' + kacis(kisi.color) + '">' +
      kacis(basHarf(kisi.name)) + '</span> <span class="pin-ad">' + kacis(kisi.name) + '</span>';
    $('pin-hata').innerHTML = '';
    noktalar();
    goster('pin');
  }

  function noktalar() {
    var s = '';
    for (var i = 0; i < 4; i++) { s += (i < durum.pin.length ? '●' : '○') + (i < 3 ? ' ' : ''); }
    $('pin-noktalar').innerHTML = s;
  }

  function tusaBasildi(t) {
    if (t === '') { return; }
    if (t === '⌫') { durum.pin = durum.pin.slice(0, -1); noktalar(); return; }
    if (durum.pin.length >= 4) { return; }
    durum.pin += t;
    noktalar();
    if (durum.pin.length === 4) {
      istek('POST', '/api/login', { user_id: durum.secilen.id, pin: durum.pin }, function (ben) {
        girisYapildi(ben, true);
      }, function (mesaj) {
        durum.pin = '';
        noktalar();
        $('pin-hata').innerHTML = kacis(mesaj);
      });
    }
  }

  /* ---- Pano ---- */
  // Kişinin dili, renkleri, robotunun adı ve yüzü her yerde yenilenir.
  function beniTazele(ben) {
    durum.ben = ben;
    DIL.ayarla(ben.dil);
    TEMA.ayarla(ben.color);
    kimlik();
    robotAdiniGoster();
    YUZ.ben(ben);
  }

  // Her cihazda yüz açılır; PIN'le girildiyse robot kendini de tanıtır.
  function girisYapildi(ben, pinle) {
    if (!durum.ben || durum.ben.id !== ben.id) { temizle(); }
    beniTazele(ben);
    canliBaglan();
    goster('yuz');
    if (pinle) { YUZ.selam(); }
  }

  // Sekme adı ve "Ana ekrana ekle" simgesi robotun adına ve renklerine göre (simge.go).
  function kimlik() {
    var b = durum.ben, g = b.gorunum || {};
    var adres = '?k=' + b.id + '&s=' + encodeURIComponent(b.assistant + b.color + (g.goz_rengi || ''));
    document.title = b.assistant;
    $('manifest').href = '/manifest.json' + adres;
    $('simge').href = '/simge.png' + adres + '&b=180';
    $('sekme-simge').href = '/simge.png' + adres + '&b=192';
    sonYuz(JSON.stringify({ color: b.color, gorunum: g }));
  }

  // Bu cihazdaki son yüz saklanır: sayfa yenilenince sunucu cevap verene kadar robot kendi renkleriyle beklesin.
  function sonYuz(yazi) {
    try {
      if (yazi) { window.localStorage.setItem('kiara-son-yuz', yazi); } else { window.localStorage.removeItem('kiara-son-yuz'); }
    } catch (e) { /* gizli mod */ }
  }
  function sonYuzuGiy() {
    var y = null;
    try { y = JSON.parse(window.localStorage.getItem('kiara-son-yuz')); } catch (e) { y = null; }
    TEMA.ayarla(y && y.color);
    if (y) { YUZ.giy(y.gorunum); }
  }

  // Öncekinin görevleri ve cevabı yeni gelene görünmesin.
  function temizle() {
    durum.pano = null;
    durum.liste = 'kisisel';
    bekleyenOnay = null;
    sesAdresi = null;
    if (calan) { calan.pause(); calan = null; }
    $('liste').innerHTML = '';
    $('yeni-bant').className = 'gizli';
    $('alarm').className = 'gizli';
    $('kiara-cevap').className = 'gizli';
    $('kiara-yazi').value = '';
    $('ekle-yazi').value = '';
    kiaraMesgul(false);
    if (durum.kaynak) { durum.kaynak.close(); durum.kaynak = null; }
  }

  var sonEkran = 'pano'; // yüzden geri dönülecek liste tarafı ekranı: 'pano' ya da 'sohbet'
  function sohbetiAc() {
    sonEkran = 'sohbet';
    robotAdiniGoster();
    goster('sohbet');
  }
  function geriDon() { if (sonEkran === 'sohbet') { sohbetiAc(); } else { panoyuAc(); } }

  function panoyuAc() {
    sonEkran = 'pano';
    goster('pano');
    yukle();
  }

  function yukle() {
    istek('GET', '/api/board', null, function (p) {
      durum.pano = p;
      durum.gun = p.date;
      ciz();
    });
  }

  function gorevHtml(g) {
    var bitti = !!g.done_at;
    var kim = '';
    if (g.created_by !== durum.ben.id) { kim = g.created_by_name + ' ' + DIL.T('ekledi'); }
    return '<div class="gorev' + (bitti ? ' bitti' : '') + (g.new ? ' yeni' : '') + '" data-id="' + g.id + '">' +
      '<span class="tik" data-islem="tik">' + (bitti ? '✓' : '') + '</span>' +
      '<span class="yazi">' + kacis(g.title) + '</span>' +
      '<span class="sil" data-islem="sil">✕</span>' +
      (kim ? '<span class="kim">' + kacis(kim) + '</span>' : '') + '</div>';
  }

  function bolum(baslik, gorevler) {
    if (!gorevler.length) { return ''; }
    var html = '<div class="baslik">' + DIL.T(baslik) + ' (' + gorevler.length + ')</div>';
    for (var i = 0; i < gorevler.length; i++) { html += gorevHtml(gorevler[i]); }
    return html;
  }

  function ciz() {
    var p = durum.pano;
    if (!p) { return; }
    var gorevler = durum.liste === 'aile' ? p.family : durum.liste === 'alisveris' ? p.shopping : p.personal;
    var kalan = [], bugun = [], biten = [];
    for (var i = 0; i < gorevler.length; i++) {
      var g = gorevler[i];
      if (g.done_at) { biten.push(g); } else if (g.carried) { kalan.push(g); } else { bugun.push(g); }
    }
    var alis = durum.liste === 'alisveris';
    var html = alis ? bolum('Alınacaklar', bugun) + bolum('Alınanlar', biten) :
      bolum('Dünden kalanlar', kalan) + bolum('Bugün', bugun) + bolum('Bugün bitenler', biten);
    $('ekle-yazi').placeholder = DIL.T(alis ? 'Ne alınacak?' : 'Yeni görev...');
    if (!html) { html = '<p class="bos-liste">' + DIL.T(alis ? 'Alınacak bir şey yok ✨' : 'Liste boş. Harika! ✨') + '</p>'; }
    $('liste').innerHTML = html;

    $('sekme-kisisel').className = 'sekme' + (durum.liste === 'kisisel' ? ' secili' : '');
    $('sekme-alisveris').className = 'sekme' + (alis ? ' secili' : '');
    $('sekme-aile').className = 'sekme' + (durum.liste === 'aile' ? ' secili' : '');
    if (p.new_count > 0) {
      $('yeni-yazi').innerHTML = p.new_count + ' ' + DIL.T('yeni görev eklendi');
      $('yeni-bant').className = '';
    } else {
      $('yeni-bant').className = 'gizli';
    }
  }

  function bulGorev(id) {
    var p = durum.pano, hepsi = p.personal.concat(p.family, p.shopping);
    for (var i = 0; i < hepsi.length; i++) { if (hepsi[i].id === id) { return hepsi[i]; } }
    return null;
  }

  $('liste').onclick = function (e) {
    e = e || window.event;
    var hedef = e.target || e.srcElement;
    var islem = hedef.getAttribute('data-islem');
    var kutu = hedef;
    while (kutu && kutu.className.indexOf('gorev') === -1) { kutu = kutu.parentNode; }
    if (!kutu || !islem) { return; }
    var id = parseInt(kutu.getAttribute('data-id'), 10);
    if (islem === 'tik') {
      var g = bulGorev(id);
      istek('POST', '/api/tasks/' + id + '/done', { done: !(g && g.done_at) }, yukle, alert);
    } else if (islem === 'sil') {
      if (hedef.className.indexOf('emin') === -1) {
        hedef.className = 'sil emin';
        hedef.innerHTML = DIL.T('Sil?');
        setTimeout(function () { hedef.className = 'sil'; hedef.innerHTML = '✕'; }, 3000);
      } else {
        istek('POST', '/api/tasks/' + id + '/delete', null, yukle, alert);
      }
    }
  };

  $('ekle-form').onsubmit = function () {
    var yazi = $('ekle-yazi').value;
    if (!yazi.replace(/\s+/g, '')) { return false; }
    istek('POST', '/api/tasks', { list: durum.liste, title: yazi }, function () {
      $('ekle-yazi').value = '';
      yukle();
    }, alert);
    return false;
  };

  $('sekme-kisisel').onclick = function () { durum.liste = 'kisisel'; ciz(); };
  $('sekme-alisveris').onclick = function () { durum.liste = 'alisveris'; ciz(); };
  $('sekme-aile').onclick = function () { durum.liste = 'aile'; ciz(); };
  $('gordum').onclick = function () { istek('POST', '/api/seen', null, yukle); };
  $('pin-geri').onclick = kisileriGoster;
  $('giris-vazgec').onclick = function () { goster('yuz'); };
  $('yuze-don').onclick = $('sohbet-yuz').onclick = function () { goster('yuz'); };

  /* ---- Robotun adı (yuz.js'teki "İsim, renk ve süs" panelinden değişir) ---- */
  function robotAdiniGoster() {
    var ad = durum.ben.assistant;
    $('sohbet-ad').innerHTML = kacis(ad);
    $('kiara-yazi').placeholder = DIL.yaz(ad) + (DIL.en() ? ': ask, chat, give me a task...' : ': soru sor, iş ver, sohbet et...');
  }

  /* ---- Kiara'ya yaz: cevap burada ve yüz ekranında kart olarak çıkar ---- */
  var bekleyenOnay = null;
  var sesAdresi = null, calan = null;

  function kiaraCevap(yazi, hataMi, onay, ses) {
    sesAdresi = ses || null;
    $('kiara-dinle').className = 'dugme ikincil' + (sesAdresi ? '' : ' gizli');
    $('kiara-dinle').innerHTML = DIL.T('Dinle');
    $('kiara-metin').innerHTML = kacis(yazi).replace(/\n/g, '<br>');
    $('kiara-cevap').className = hataMi ? 'hata' : '';
    bekleyenOnay = onay || null;
    $('kiara-onay').className = bekleyenOnay ? '' : 'gizli';
  }
  function kiaraMesgul(evet) {
    $('kiara-gonder').disabled = evet;
    $('kiara-gonder').innerHTML = evet ? '...' : DIL.T('Sor');
  }

  function kiarayaSor(yazi) {
    if (!yazi.replace(/\s+/g, '') || $('kiara-gonder').disabled) { return; }
    kiaraMesgul(true);
    kiaraCevap(durum.ben.assistant + (DIL.en() ? ' is thinking...' : ' düşünüyor...'), false);
    istek('POST', '/api/kiara', { mesaj: yazi }, function (c) {
      kiaraMesgul(false);
      $('kiara-yazi').value = '';
      kiaraCevap(c.cevap, false, c.onay, c.ses);
      yukle();
    }, function (hata) {
      kiaraMesgul(false);
      kiaraCevap(hata, true);
    });
  }
  $('kiara-form').onsubmit = function () {
    kiarayaSor($('kiara-yazi').value);
    return false;
  };
  // Hızlı düğmeler (Saat, Hava, 5 dk...): yazmadan sorar. Bunlar Claude'a gitmez.
  (function () {
    var ds = $('hizli').getElementsByTagName('button');
    for (var i = 0; i < ds.length; i++) {
      ds[i].onclick = function () {
        var y = this.getAttribute('data-yazi'), pn = this.getAttribute('data-panel');
        if (pn) { goster('yuz'); YUZ.panel(pn, true); return; }
        if (y.charAt(y.length - 1) === ' ') { // "Not al: " gibi: kutuya yaz, gerisini kişi tamamlar
          $('kiara-yazi').value = y;
          $('kiara-yazi').focus();
          return;
        }
        kiarayaSor(y);
      };
    }
  })();

  // Ses ancak basılınca istenir: eski iPad kendiliğinden ses çalamaz, boşuna harf de harcanmaz.
  $('kiara-dinle').onclick = function () {
    if (!sesAdresi || !window.Audio) { return; }
    YUZ.sus(); // tablette aynı cevabı yüz de söylüyor olabilir
    if (calan) { calan.pause(); }
    calan = new Audio(sesAdresi);
    calan.onerror = function () { $('kiara-dinle').innerHTML = DIL.T('Ses şu an yok'); };
    calan.play();
  };

  function onayla(evet) {
    if (!bekleyenOnay) { return; }
    var id = bekleyenOnay.id;
    $('kiara-onay').className = 'gizli';
    istek('POST', '/api/kiara/onay', { id: id, evet: evet }, function (c) {
      kiaraCevap(c.cevap, false, null, c.ses);
      yukle();
    }, function (hata) { kiaraCevap(hata, true); });
  }
  $('kiara-evet').onclick = function () { onayla(true); };
  $('kiara-hayir').onclick = function () { onayla(false); };

  function cikisYapildi() {
    durum.ben = null;
    sonYuz('');
    DIL.ayarla('tr');
    temizle();
    YUZ.ben(null);
    TEMA.ayarla();
    kisileriGoster();
  }

  // Hatırlatma ya da zamanlayıcı çaldı: liste açıksa üstte göster.
  function alarmGoster(k) {
    if (!durum.ben || k.kime !== durum.ben.id || yuzAcik) { return; } // yüzde kart olarak çıkıyor
    $('alarm').innerHTML = '<b>' + kacis(k.baslik) + '</b><br>' + kacis((k.satirlar || []).join(' '));
    $('alarm').className = '';
  }
  $('alarm').onclick = function () { YUZ.sus(); this.className = 'gizli'; };

  /* ---- Canlı güncelleme ---- */
  function canliBaglan() {
    if (!window.EventSource) { return; }
    if (durum.kaynak) {
      if (durum.kaynak.readyState !== 2) { return; } // 2: tarayıcı vazgeçti, yeniden bağlan
      durum.kaynak.close();
    }
    durum.kaynak = new EventSource('/api/events' + (TABLET ? '?tablet=1' : ''));
    durum.kaynak.onopen = function () { if (durum.ben) { KARTLAR.tazele(); EV.tazele(); } }; // bağlantı koptuysa kartın saati kaçmış olabilir
    durum.kaynak.onmessage = function (e) {
      var d;
      try { d = JSON.parse(e.data); } catch (err) { return; }
      if (!durum.ben) { return; }
      if (d.kind === 'kart' && d.cal && ($('pano').className === 'ekran' || $('sohbet').className === 'ekran')) { goster('yuz'); } // alarm yüzde çalar
      YUZ.olay(d);
      if (d.kind === 'yuz') { if (d.alarm) { alarmGoster(d); } return; } // yüz komutu, görevlerle ilgisi yok
      if (d.kind === 'ses' || d.kind === 'zil' || d.kind === 'kart' || d.kind === 'pomodoro' || d.kind === 'aile_mesaji') { return; }
      // aynı kişi yüzünü ya da dilini başka ekrandan değiştirdiyse burada da güncelle
      if ((d.kind === 'yuz_degisti' || d.kind === 'dil_degisti') && d.user_id === durum.ben.id) {
        istek('GET', '/api/me', null, function (ben) { if (durum.ben && durum.ben.id === ben.id) { beniTazele(ben); } });
        return;
      }
      if (!yuzAcik) { yukle(); }
    };
  }
  // Yedek: SSE kopsa ya da hiç yoksa da 30 saniyede bir tazele; gün dönünce de tazele.
  setInterval(function () {
    if (!durum.ben) { return; }
    canliBaglan();
    if (!yuzAcik) { yukle(); }
  }, 30000);

  /* ---- Listeden yüze kendiliğinden dönüş (sadece tablette) ---- */
  function islemOldu() { sonIslem = new Date().getTime(); }
  document.addEventListener('touchstart', islemOldu, true);
  document.addEventListener('touchmove', islemOldu, true);
  document.addEventListener('mousedown', islemOldu, true);
  document.addEventListener('keydown', islemOldu, true);
  document.addEventListener('input', islemOldu, true);
  setInterval(function () {
    if (!TABLET || yuzAcik || !durum.ben || $('kiara-gonder').disabled) { return; }
    if (new Date().getTime() - sonIslem > LISTE_SURESI) { goster('yuz'); }
  }, 5000);

  /* ---- Yüzün menüsünden çağrılanlar ---- */
  window.KIARA = {
    tablet: TABLET,
    kisiSeciliyor: function () { return $('giris').className === 'ekran' || $('pin').className === 'ekran'; },
    istek: istek,
    kimlik: kimlik,
    geriDon: geriDon,
    listeAc: function (liste) {
      durum.liste = liste;
      panoyuAc();
      if (durum.pano) { ciz(); }
    },
    sohbetAc: function () {
      sohbetiAc();
      $('kiara-yazi').focus();
    },
    kisiDegistir: kisileriGoster
  };

  /* ---- Başlangıç ---- */
  sonYuzuGiy();
  tusTakimiKur();
  goster('yuz'); // cevap gelene kadar boş ekran yerine gözler
  function basla() {
    // 401 dönerse istek() cikisYapildi() ile kişi seçimini açar; netbook henüz açılmadıysa yeniden dener.
    istek('GET', '/api/me', null, function (ben) { girisYapildi(ben); }, function () { setTimeout(basla, 5000); });
  }
  basla();
})();
