/* Notlar ve Anımsatıcılar: takvime girmeden not ve hatırlatma, menüde iki ayrı kutu. Takvimdekilerle ve "notlarım",
   "hatırlatmalarım" ile aynı kayıtlardır, kişiye özeldir. Yapay zekaya gitmez. ES5. */
window.NOTLAR = (function () {
  'use strict';
  var tur = 'not', veri = null, silinecek = '', sira = 0, kurulu = false;
  var butunGun = false, oneriLazim = false, boyla = null;

  function gunAdi(g) {
    if (g === veri.bugun) { return DIL.en() ? 'today' : 'bugün'; }
    if (g === veri.yarin) { return DIL.en() ? 'tomorrow' : 'yarın'; }
    var p = g.split('-');
    return p[2] + '.' + p[1] + (p[0] === veri.bugun.slice(0, 4) ? '' : '.' + p[0]);
  }

  function kayitHtml(k) {
    var anahtar = k.tur + '/' + k.id, emin = silinecek === anahtar;
    var ne = (k.gun ? gunAdi(k.gun) : '') + (k.saat ? ' ' + k.saat : k.butun_gun ? ' ' + DIL.T('bütün gün') : '');
    return '<div class="tk"><span class="tk-sil' + (emin ? ' emin' : '') + '" data-sil="' + anahtar + '">' + (emin ? DIL.T('Sil?') : '✕') + '</span>' +
      (ne ? '<em>' + ne + '</em>' : '') + kacis(k.yazi) + '</div>';
  }

  function listeCiz() {
    var html = '', i;
    if (veri && tur === 'not') {
      for (i = veri.notlar.length - 1; i >= 0; i--) { html += kayitHtml(veri.notlar[i]); } // en yeni üstte
      if (!html) { html = '<p class="tk-not">' + DIL.T('Daha not yok.') + '</p>'; }
    } else if (veri) {
      for (i = 0; i < veri.hatirlatmalar.length; i++) { html += kayitHtml(veri.hatirlatmalar[i]); }
      if (!html) { html = '<p class="tk-not">' + DIL.T('Bekleyen anımsatıcı yok.') + '</p>'; }
    }
    $('notlar-liste').innerHTML = html;
  }

  function hataYaz(neden) { $('notlar-hata').innerHTML = kacis(neden); }

  function butunYap(b) {
    butunGun = b;
    $('notlar-butun').className = 'cip' + (b ? ' secili' : '');
    $('notlar-saat').className = 'kisa' + (b ? ' gizli' : '');
    $('notlar-butun-not').className = 'tk-not' + (b ? '' : ' gizli');
  }

  // Formda sıradaki tam saat hazır gelir; netbook'un saatiyle, tabletinki yanlış olabilir.
  function vakitOner() {
    var s = +veri.saat.slice(0, 2) + 1;
    $('notlar-gun').value = s > 23 ? veri.yarin : veri.bugun;
    $('notlar-saat').value = s > 23 ? '09:00' : (s < 10 ? '0' : '') + s + ':00';
    butunYap(false);
  }

  function yukle() {
    var bu = ++sira;
    KIARA.istek('GET', '/api/notlar', null, function (c) {
      if (bu !== sira || !c) { return; }
      veri = c;
      if (oneriLazim) { oneriLazim = false; vakitOner(); }
      listeCiz();
    }, function (neden) { if (bu === sira) { hataYaz(neden); } });
  }

  function kaydet() {
    var d = $('notlar-kaydet'), bu = sira;
    if (d.disabled) { return false; }
    d.disabled = true;
    hataYaz('');
    var k = { tur: tur, yazi: $('notlar-yazi').value };
    if (tur === 'hatirlatma') {
      k.gun = $('notlar-gun').value;
      k.saat = $('notlar-saat').value.slice(0, 5);
      k.butun_gun = butunGun;
    }
    KIARA.istek('POST', '/api/takvim', k, function () {
      d.disabled = false;
      if (!veri && bu !== sira) { return; } // bu arada kişi değişti
      $('notlar-yazi').value = '';
      boyla();
      oneriLazim = true;
      yukle();
    }, function (neden) { d.disabled = false; hataYaz(neden); });
    return false;
  }

  function kur() {
    kurulu = true;
    $('notlar-form').onsubmit = kaydet;
    $('notlar-butun').onclick = function () { butunYap(!butunGun); };
    boyla = buyuyenAlan($('notlar-yazi'), kaydet);
    $('notlar-liste').onclick = function (e) {
      var s = e.target.getAttribute('data-sil');
      if (!s) { return; }
      if (silinecek !== s) { silinecek = s; listeCiz(); return; } // ikinci basışta silinir
      silinecek = '';
      KIARA.istek('POST', '/api/takvim/' + s + '/sil', null, yukle, function (neden) { hataYaz(neden); yukle(); });
    };
  }

  return {
    // t: 'not' ya da 'hatirlatma'; panel açılmadan önce çağrılır
    sec: function (t) { tur = t; },
    ac: function () {
      var not = tur === 'not';
      if (!kurulu) { kur(); }
      silinecek = '';
      $('notlar-kaydet').disabled = false;
      $('notlar-baslik').innerHTML = DIL.T(not ? 'Notlar' : 'Anımsatıcılar');
      $('notlar-vakit').className = not ? 'gizli' : '';
      $('notlar-yazi').placeholder = DIL.T(not ? 'Notun' : 'Neyi hatırlatayım?');
      $('notlar-yazi').maxLength = not ? 500 : 200;
      $('notlar-yazi').value = $('notlar-hata').innerHTML = '';
      boyla();
      oneriLazim = true;
      listeCiz();
      yukle();
    },
    unut: function () {
      sira++;
      veri = null;
      silinecek = '';
      $('notlar-yazi').value = $('notlar-liste').innerHTML = $('notlar-hata').innerHTML = '';
    }
  };
})();
