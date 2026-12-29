/* Zamanlı kartlar: kişi günleri, saat aralığını ve içinde ne olacağını seçer; kart o
   aralıkta gözlerin altında durur. Burada kart paneli (Takvim → Kartlar) ve o an durması
   gereken kartlar var; ekrana yuz.js koyar. Saati netbook tutar: tabletin saati yanlış olabilir.
   Yapay zekaya gitmez. ES5: Chrome 42 ve iOS 5'te çalışır (flexbox ve grid yok). */
window.KARTLAR = (function () {
  'use strict';
  var liste = null, form = null, hata = '', silinecek = 0, sira = 0, kurulu = false;
  var aktif = [], kapatilan = {}, gosterilen = null; // gosterilen: aktiflerin ekrandaki tek kartı

  function l(tr, en) { return DIL.en() ? en : tr; }
  function iki(n) { return (n < 10 ? '0' : '') + n; }
  function simdiMs() { return new Date().getTime(); }

  /* ---- Şu an ekranda duracak kart ---- */
  function birlestir() {
    var ad = [], satir = [], anahtar = [];
    for (var i = 0; i < aktif.length; i++) {
      if (kapatilan[aktif[i].anahtar] > simdiMs() || simdiMs() >= aktif[i].bitis) { continue; }
      anahtar.push(aktif[i].anahtar);
      ad.push(aktif[i].baslik);
      satir = satir.concat(aktif[i].satirlar);
    }
    var yeni = anahtar.length ? { anahtar: anahtar, baslik: ad.join(' · '), satirlar: satir } : null;
    // aynıysa eski nesne kalsın: kart yeniden çizilmesin
    if (JSON.stringify(yeni) !== JSON.stringify(gosterilen)) { gosterilen = yeni; }
  }
  function tazele() {
    var bu = ++sira;
    KIARA.istek('GET', '/api/kartlar/simdi', null, function (c) {
      if (bu !== sira || !c) { return; }
      aktif = c;
      for (var i = 0; i < c.length; i++) { c[i].bitis = simdiMs() + c[i].kalan * 1000; }
      birlestir();
    });
  }
  setInterval(birlestir, 5000);                                         // bağlantı kopuk olsa da vakti gelince kalksın
  setInterval(function () { if (gosterilen) { tazele(); } }, 15 * 60 * 1000); // hava güncel kalsın

  /* ---- Panel ---- */
  var SIRALI = [1, 2, 3, 4, 5, 6, 0]; // hafta pazartesiyle başlar; bit 0 pazar
  function kisaGun(g) { return l('Paz Pzt Sal Çar Per Cum Cmt', 'Sun Mon Tue Wed Thu Fri Sat').split(' ')[g]; }
  function gunYaz(k) {
    if (!k.gunler) { var p = k.tarih.split('-'); return p[2] + '.' + p[1] + '.' + p[0]; }
    if (k.gunler === 127) { return DIL.T('Her gün'); }
    if (k.gunler === 62) { return DIL.T('Hafta içi'); }
    if (k.gunler === 65) { return DIL.T('Hafta sonu'); }
    var s = [];
    for (var i = 0; i < 7; i++) { if (k.gunler & 1 << SIRALI[i]) { s.push(kisaGun(SIRALI[i])); } }
    return s.join(', ');
  }
  function cip(yazi, secili, is, deger) {
    return '<span class="cip' + (secili ? ' secili' : '') + '" data-is="' + is + '" data-d="' + deger + '">' + kacis(DIL.T(yazi)) + '</span>';
  }
  function dugme(yazi, is, id, ek) {
    return '<button class="dugme ' + (ek === undefined ? 'ikincil' : ek) + '" data-is="' + is + '" data-d="' + id + '">' + DIL.T(yazi) + '</button>';
  }

  function listeHtml() {
    var html = dugme('Yeni kart', 'yeni', 0, ''), i, k, soluk;
    if (hata) { html += '<div class="tk-hata">' + kacis(hata) + '</div>'; }
    if (!liste) { return html; }
    if (!liste.length) {
      html += '<p class="tk-not">' + DIL.T('Seçtiğin gün ve saatte gözlerimin altında duran kart. Örneğin her sabah 07:15 - 08:00 arası UV ve hava.') + '</p>';
    }
    for (i = 0; i < liste.length; i++) {
      k = liste[i];
      soluk = !k.acik || k.gecti;
      html += '<div class="tk zk' + (soluk ? ' kapali' : '') + '" style="margin-top:12px">' +
        '<span class="tk-sil' + (silinecek === k.id ? ' emin' : '') + '" data-is="sil" data-d="' + k.id + '">' + (silinecek === k.id ? DIL.T('Sil?') : '✕') + '</span>' +
        '<b>' + kacis(k.gorunen) + '</b><p>' + k.basla + ' - ' + k.bitir + ' · ' + gunYaz(k) + (k.alarm ? ' · ' + DIL.T('Alarm') : '') +
        (k.gecti ? ' · ' + DIL.T('geçti') : !k.acik ? ' · ' + DIL.T('kapalı') : '') + '</p>' +
        dugme('Değiştir', 'degistir', k.id) + dugme('Şimdi göster', 'dene', k.id) +
        (k.gecti ? '' : dugme(k.acik ? l('Kapat', 'Turn off') : 'Aç', 'ackapa', k.id)) + '</div>';
    }
    return html;
  }

  function formHtml() {
    var f = form, i, html;
    html = '<div class="etiket">' + DIL.T('Ne göstereyim?') + '</div>' +
      cip('Günün özeti', f.ozet, 'ters', 'ozet') + cip('UV ve güneş kremi', f.uv, 'ters', 'uv') + cip('Hava durumu', f.hava, 'ters', 'hava') +
      '<div class="etiket">' + DIL.T('Yazın (istersen)') + '</div><input type="text" data-alan="yazi" maxlength="200" autocomplete="off" value="' + kacis(f.yazi) + '">' +
      '<div class="etiket">' + DIL.T('Başlık (istersen)') + '</div><input type="text" data-alan="ad" maxlength="40" autocomplete="off" value="' + kacis(f.ad) + '">' +
      '<div class="etiket">' + DIL.T('Saat kaçtan kaça?') + '</div>' +
      '<input class="kisa" type="time" data-alan="basla" value="' + kacis(f.basla) + '"> - <input class="kisa" type="time" data-alan="bitir" value="' + kacis(f.bitir) + '">' +
      '<div class="etiket">' + DIL.T('Tekrar') + '</div>' + cip('Her hafta', f.tekrar, 'tekrar', 1) + cip('Bir kez', !f.tekrar, 'tekrar', '') +
      '<div class="etiket">' + DIL.T(f.tekrar ? 'Hangi günler?' : 'Hangi gün?') + '</div>';
    if (f.tekrar) {
      for (i = 0; i < 7; i++) { html += cip(kisaGun(SIRALI[i]), !!(f.gunler & 1 << SIRALI[i]), 'gun', SIRALI[i]); }
      html += '<br>' + cip('Her gün', f.gunler === 127, 'gunler', 127) + cip('Hafta içi', f.gunler === 62, 'gunler', 62) + cip('Hafta sonu', f.gunler === 65, 'gunler', 65);
    } else {
      html += '<input class="tarih" type="date" data-alan="tarih" value="' + kacis(f.tarih) + '">';
    }
    return html + '<div class="etiket">' + DIL.T('Alarm') + '</div>' + cip('Kart çıkınca zil çalsın', f.alarm, 'ters', 'alarm') +
      '<div class="tk-hata">' + kacis(hata) + '</div>' + dugme('Kaydet', 'kaydet', 0, '') + dugme('Vazgeç', 'vazgec', 0);
  }

  function ciz() {
    var ic = $('kartlar-ic'), yer = ic.scrollTop;
    ic.innerHTML = form ? formHtml() : listeHtml();
    ic.scrollTop = yer;
    var gs = ic.getElementsByTagName('input');
    for (var i = 0; i < gs.length; i++) { // yeniden çizince yazılan kaybolmasın
      gs[i].oninput = gs[i].onchange = function () { form[this.getAttribute('data-alan')] = this.value; };
    }
  }
  function sorun(neden) { hata = neden; ciz(); }

  function yukle() {
    KIARA.istek('GET', '/api/kartlar', null, function (c) {
      liste = c || [];
      if (!form) { ciz(); }
    }, sorun);
  }

  function formAc(k) {
    var yarin = new Date(simdiMs() + 24 * 60 * 60 * 1000);
    form = k ? JSON.parse(JSON.stringify(k)) : { id: 0, ad: '', yazi: '', ozet: false, uv: true, hava: true, basla: '07:15', bitir: '08:00', gunler: 127, tarih: '', alarm: false };
    form.tekrar = !!form.gunler;
    if (!form.tekrar) { form.gunler = 127; }
    if (!form.tarih) { form.tarih = yarin.getFullYear() + '-' + iki(yarin.getMonth() + 1) + '-' + iki(yarin.getDate()); }
    hata = '';
    ciz();
    $('kartlar-ic').scrollTop = 0;
  }

  function yolla(k, tamam) { KIARA.istek('POST', '/api/kartlar', k, function () { hata = ''; tamam(); yukle(); }, sorun); }
  function kaydet(el) {
    var k = JSON.parse(JSON.stringify(form));
    if (k.tekrar && !k.gunler) { k.tarih = ''; }
    if (!k.tekrar) { k.gunler = 0; }
    k.acik = true;
    el.disabled = true;
    yolla(k, function () { form = null; });
  }

  function bul(id) {
    for (var i = 0; liste && i < liste.length; i++) { if (liste[i].id === id) { return liste[i]; } }
    return null;
  }

  function basildi(e) {
    var el = e.target, is = el.getAttribute('data-is'), d = el.getAttribute('data-d'), k = bul(+d);
    if (!is) { return; }
    if (is !== 'sil') { silinecek = 0; }
    switch (is) {
    case 'yeni': formAc(null); return;
    case 'degistir': if (k) { formAc(k); } return;
    case 'dene':
      KIARA.istek('GET', '/api/kartlar/' + d + '/dene', null, YUZ.kartDene, sorun);
      return;
    case 'ackapa':
      if (k) { k.acik = !k.acik; yolla(k, function () { /* liste yenilenir */ }); }
      return;
    case 'sil':
      if (silinecek !== +d) { silinecek = +d; break; } // ikinci basışta silinir
      silinecek = 0;
      KIARA.istek('POST', '/api/kartlar/' + d + '/sil', null, yukle, sorun);
      return;
    case 'kaydet': kaydet(el); return;
    case 'vazgec': form = null; hata = ''; break;
    case 'ters': form[d] = !form[d]; break;
    case 'tekrar': form.tekrar = !!d; break;
    case 'gun': form.gunler ^= 1 << +d; break;
    case 'gunler': form.gunler = +d; break;
    }
    ciz();
  }

  return {
    tazele: tazele,
    simdi: function () { return gosterilen; },
    // dokunup kapattı: bugün bu cihazda bir daha çıkmasın; bütün gün süren hatırlatma bir saat sonra geri gelsin
    kapat: function () {
      for (var i = 0; gosterilen && i < aktif.length; i++) {
        if (gosterilen.anahtar.indexOf(aktif[i].anahtar) >= 0) {
          kapatilan[aktif[i].anahtar] = aktif[i].donsun ? simdiMs() + 60 * 60 * 1000 : aktif[i].bitis;
        }
      }
      birlestir();
    },
    ac: function () {
      if (!kurulu) { kurulu = true; $('kartlar-ic').onclick = basildi; }
      form = null;
      hata = '';
      silinecek = 0;
      ciz();
      yukle();
    },
    unut: function () { sira++; aktif = []; kapatilan = {}; gosterilen = liste = form = null; hata = ''; if (kurulu) { $('kartlar-ic').innerHTML = ''; } }
  };
})();
