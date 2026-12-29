/* Fotoğraflar. İki parça:
     CERCEVE  fotoğraf çerçevesi: yüzün yerine geçer, fotoğraflar sırayla değişir, dokununca yüz döner.
              Sadece menüden açılır, kendiliğinden asla açılmaz.
     ALBUM    fotoğraf ekleme, silme, "Aile / Sadece ben" (tam ekran panel).
   Fotoğraflar netbook'ta durur (/api/foto). Yükleyen cihaz küçültür, konum bilgisi de böylece silinir.
   ES5: Chrome 42 ve iOS 5'te çalışır (iOS 5 dosya seçemez, orada sadece bakılır). */
(function () {
  'use strict';
  var SURE = 8000;          // bir fotoğraf ekranda bu kadar durur
  var UZUN_KENAR = 1024;    // piksel: tabletlerin ekranı bu kadar; netbook'un Wi-Fi'ı çok yavaş, büyüğü dakikalar sürer
  var liste = [];

  function listeyiAl(tamam, hata) {
    KIARA.istek('GET', '/api/foto', null, function (l) { liste = l || []; tamam(); }, hata);
  }

  /* ---- Çerçeve ---- */
  window.CERCEVE = (function () {
    var acik = false, sira = -1, ust = 0, zaman = null, gosterildi = 0, deneme = 0, tur = 0; // tur: kapanıp açılınca eski yükleme yok sayılsın

    function sonraki() {
      clearTimeout(zaman);
      if (!acik || !liste.length) { return; }
      var bu = tur, resim = new Image();
      sira = (sira + 1) % liste.length;
      function goster() {
        if (!acik || bu !== tur) { return; }
        gosterildi = new Date().getTime();
        ust = 1 - ust;
        $('cerceve-' + ust).style.backgroundImage = 'url(' + resim.src + ')';
        $('cerceve-' + ust).className = 'gorunur';
        $('cerceve-' + (1 - ust)).className = '';
        $('cerceve-not').innerHTML = '';
        if (liste.length > 1) { sonraki(); } // sıradaki, bu ekrandayken yüklensin
      }
      resim.onload = function () {
        if (!acik || bu !== tur) { return; }
        deneme = 0;
        zaman = setTimeout(goster, Math.max(0, gosterildi + SURE - new Date().getTime()));
      };
      resim.onerror = function () { // silinmiş olabilir: atla; hiçbiri gelmiyorsa bağlantı yoktur, bekle
        if (!acik || bu !== tur) { return; }
        if (++deneme >= liste.length) { deneme = 0; $('cerceve-not').innerHTML = DIL.T('Fotoğraflara ulaşamıyorum'); zaman = setTimeout(sonraki, 10000); return; }
        sonraki();
      };
      resim.src = liste[sira].adres;
    }

    function kapat() {
      if (!acik) { return; }
      acik = false;
      tur++;
      clearTimeout(zaman);
      $('cerceve').className = 'gizli';
      $('cerceve-0').className = $('cerceve-1').className = '';
      $('cerceve-0').style.backgroundImage = $('cerceve-1').style.backgroundImage = ''; // iPad 1'in belleği boşalsın
    }

    return {
      acikMi: function () { return acik; },
      // bos: hiç fotoğraf yoksa çağrılır (albüm açılır)
      ac: function (bos) {
        var bu = ++tur;
        acik = true;
        deneme = gosterildi = 0;
        $('cerceve-not').innerHTML = '...';
        $('cerceve').className = '';
        listeyiAl(function () {
          if (!acik || bu !== tur) { return; }
          if (!liste.length) { kapat(); bos(); return; }
          sonraki();
        }, function (neden) { if (acik && bu === tur) { $('cerceve-not').innerHTML = kacis(neden); } });
      },
      kapat: kapat,
      // kişi değişti: ötekinin fotoğrafları kalmasın
      unut: function () { kapat(); liste = []; sira = -1; }
    };
  })();

  /* ---- Albüm ---- */
  window.ALBUM = (function () {
    var SAYFA = 24, gorunen = SAYFA, secili = 0, silinecek = false, kurulu = false, aileye = true, yukluyor = false;

    function not(yazi) { $('album-not').innerHTML = kacis(yazi || ''); }
    function bul(id) { for (var i = 0; i < liste.length; i++) { if (liste[i].id === id) { return liste[i]; } } return null; }

    function ciz() {
      var html = '', i, f = bul(secili);
      for (i = 0; i < liste.length && i < gorunen; i++) {
        html += '<div class="foto' + (liste[i].id === secili ? ' secili' : '') + '" data-id="' + liste[i].id + '"><img src="' + liste[i].kucuk + '" alt="">' +
          (liste[i].aile ? '' : '<i>' + DIL.T('Sadece ben') + '</i>') + '</div>';
      }
      if (liste.length > gorunen) { html += '<p><button id="album-daha" class="dugme ikincil">' + DIL.T('Daha fazla') + '</button></p>'; }
      $('album-liste').innerHTML = html || '<p class="bos-liste">' + DIL.T('Henüz fotoğraf yok. Telefondan ya da bilgisayardan bu sayfayı açıp "Fotoğraf ekle" ile yükle.') + '</p>';
      $('album-secim').className = f ? '' : 'gizli';
      if (f) {
        $('album-paylas').className = $('album-sil').className = f.benim ? '' : 'gizli';
        $('album-paylas').innerHTML = DIL.T(f.aile ? 'Sadece ben göreyim' : 'Aile görsün');
        $('album-sil').innerHTML = DIL.T(silinecek ? 'Sil?' : 'Sil');
        $('album-kimin').innerHTML = f.benim ? '' : DIL.T('Bunu başkası ekledi, sadece o silebilir.');
      }
      $('album-aile').className = aileye ? 'secili' : '';
      $('album-ben').className = aileye ? '' : 'secili';
    }
    function yenile() { listeyiAl(function () { silinecek = false; ciz(); }, not); }

    /* Dosyayı UZUN_KENAR'a küçültüp JPEG yapar. Yön bilgisini (EXIF) yeni tarayıcılar kendisi uygular. */
    function kucult(dosya, tamam, olmadi) {
      var adres = URL.createObjectURL(dosya), resim = new Image();
      resim.onload = function () {
        var o = Math.min(1, UZUN_KENAR / Math.max(resim.width, resim.height)), t = document.createElement('canvas');
        t.width = Math.max(1, Math.round(resim.width * o));
        t.height = Math.max(1, Math.round(resim.height * o));
        var c = t.getContext('2d');
        c.fillStyle = '#fff'; // saydam PNG siyah çıkmasın
        c.fillRect(0, 0, t.width, t.height);
        c.drawImage(resim, 0, 0, t.width, t.height);
        URL.revokeObjectURL(adres);
        t.toBlob(function (b) { if (b) { tamam(b); } else { olmadi(); } }, 'image/jpeg', 0.75);
      };
      resim.onerror = function () { URL.revokeObjectURL(adres); olmadi(); };
      resim.src = adres;
    }

    function yukle(dosyalar) {
      var i = 0, eklenen = 0, hatalar = [], aile = aileye;
      yukluyor = true;
      $('album-dosya').disabled = true;
      function olmadi(d, neden) { hatalar.push(d.name + ': ' + DIL.T(neden) + '.'); siradaki(); }
      function siradaki() {
        if (i >= dosyalar.length) {
          yukluyor = false;
          $('album-dosya').disabled = false;
          $('album-dosya').value = '';
          not((eklenen ? eklenen + ' ' + DIL.T('fotoğraf eklendi') + '. ' : '') + hatalar.join(' '));
          yenile();
          return;
        }
        var d = dosyalar[i++];
        not(DIL.T('Yükleniyor') + ' ' + i + '/' + dosyalar.length);
        kucult(d, function (b) {
          var x = new XMLHttpRequest();
          x.open('POST', '/api/foto?aile=' + (aile ? 1 : 0), true);
          x.onload = function () {
            var c = null;
            try { c = JSON.parse(x.responseText); } catch (e) { c = null; }
            if (x.status === 200) { eklenen++; siradaki(); } else { olmadi(d, (c && c.error) || 'Bağlantı sorunu'); }
          };
          x.onerror = function () { olmadi(d, 'Bağlantı sorunu'); };
          x.send(b);
        }, function () { olmadi(d, 'bu fotoğraf okunamadı'); });
      }
      siradaki();
    }

    function kur() {
      kurulu = true;
      var dosya = $('album-dosya'), olur = !dosya.disabled && window.File && window.URL && URL.createObjectURL && document.createElement('canvas').toBlob;
      $('album-ekle').className = $('album-kime').className = olur ? '' : 'gizli';
      dosya.onchange = function () { if (dosya.files && dosya.files.length) { yukle(Array.prototype.slice.call(dosya.files)); } };
      $('album-aile').onclick = function () { aileye = true; ciz(); };
      $('album-ben').onclick = function () { aileye = false; ciz(); };
      $('album-liste').onclick = function (e) {
        var el = e.target;
        if (el.id === 'album-daha') { gorunen += SAYFA; ciz(); return; }
        while (el && el.getAttribute && !el.getAttribute('data-id')) { el = el.parentNode; }
        if (!el || !el.getAttribute) { return; }
        var id = parseInt(el.getAttribute('data-id'), 10);
        secili = id === secili ? 0 : id;
        silinecek = false;
        ciz();
      };
      $('album-paylas').onclick = function () {
        var f = bul(secili);
        if (f) { KIARA.istek('POST', '/api/foto/' + f.id + '/aile', { aile: !f.aile }, yenile, not); }
      };
      $('album-sil').onclick = function () {
        if (!silinecek) { silinecek = true; ciz(); return; } // ikinci basışta silinir
        KIARA.istek('POST', '/api/foto/' + secili + '/sil', null, function () { secili = 0; yenile(); }, not);
      };
    }

    return {
      ac: function () {
        if (!kurulu) { kur(); }
        gorunen = SAYFA;
        secili = 0;
        if (!yukluyor) { not(''); }
        ciz();
        yenile();
      },
      unut: function () { secili = 0; aileye = true; if (kurulu) { not(''); $('album-liste').innerHTML = ''; } },
      // takvim, doğum gününe fotoğraf seçtirir: sadece aile fotoğrafları
      aileFotolari: function (tamam) {
        listeyiAl(function () {
          var a = [];
          for (var i = 0; i < liste.length; i++) { if (liste[i].aile) { a.push(liste[i]); } }
          tamam(a);
        }, function () { tamam([]); });
      }
    };
  })();
})();
