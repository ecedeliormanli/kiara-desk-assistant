/* Takvim: ay görünümü. Tatiller ve bayramlar hazır gelir; güne dokununca doğum günü,
   hatırlatma ya da not eklenir. Doğum günlerini herkes görür, hatırlatma ve notlar kişiye özeldir.
   Yapay zekaya gitmez. ES5: Chrome 42 ve iOS 5'te çalışır (flexbox ve grid yok). */
window.TAKVIM = (function () {
  'use strict';
  var yil = 0, ay = 0;               // görünen ay (ay: 0-11)
  var bugun = '', veri = null, secili = '';
  var form = '', silinecek = '', hata = '', sira = 0, kurulu = false;
  var fotolar = null, foto = 0;      // doğum günü için
  var taslak = { yazi: '', saat: '09:00', butun: false, yil: '' }; // yeniden çizince yazılan kaybolmasın

  function l(tr, en) { return DIL.en() ? en : tr; }
  function iki(n) { return (n < 10 ? '0' : '') + n; }
  function yazili(t) { return t.getFullYear() + '-' + iki(t.getMonth() + 1) + '-' + iki(t.getDate()); }
  function tarih(s) { var p = s.split('-'); return new Date(+p[0], p[1] - 1, +p[2], 12); }
  function aylar() {
    return l('Ocak Şubat Mart Nisan Mayıs Haziran Temmuz Ağustos Eylül Ekim Kasım Aralık',
      'January February March April May June July August September October November December').split(' ');
  }
  function gunler() { return l('Pazar Pazartesi Salı Çarşamba Perşembe Cuma Cumartesi', 'Sunday Monday Tuesday Wednesday Thursday Friday Saturday').split(' '); }
  function ilkKutu() { // ızgara pazartesiyle başlar
    var t = new Date(yil, ay, 1, 12);
    t.setDate(1 - (t.getDay() + 6) % 7);
    return t;
  }

  var SIMGE = { tatil: '🎉', dini: '🌙', dogum: '🎂', hatirlatma: '⏰', not: '📝' };

  function gununKayitlari(g) {
    var out = [];
    for (var i = 0; veri && i < veri.kayitlar.length; i++) { if (veri.kayitlar[i].gun === g) { out.push(veri.kayitlar[i]); } }
    return out;
  }

  function izgaraCiz() {
    var t = ilkKutu(), ad = l('Pzt Sal Çar Per Cum Cmt Paz', 'Mon Tue Wed Thu Fri Sat Sun').split(' '), html = '', i, j;
    $('takvim-ay').innerHTML = aylar()[ay] + ' ' + yil;
    for (i = 0; i < 7; i++) { html += '<div class="tg-ad">' + ad[i] + '</div>'; }
    for (i = 0; i < 42; i++) {
      var g = yazili(t), ks = gununKayitlari(g), isaret = '', goruldu = {}, tatil = false;
      for (j = 0; j < ks.length; j++) {
        if (ks[j].tur === 'tatil') { tatil = true; continue; }
        if (!goruldu[ks[j].tur]) { goruldu[ks[j].tur] = 1; isaret += '<i class="n-' + ks[j].tur + '"></i>'; }
      }
      html += '<div class="tg' + (t.getMonth() === ay ? '' : ' soluk') + (tatil ? ' tatil' : '') + (g === bugun ? ' bugun' : '') +
        (g === secili ? ' secili' : '') + '" data-gun="' + g + '"><div><b>' + t.getDate() + '</b><span>' + isaret + '</span></div></div>';
      t.setDate(t.getDate() + 1);
    }
    $('takvim-izgara').innerHTML = html;
  }

  function kayitHtml(k, gunuyle) {
    var anahtar = k.tur + '/' + k.id, yan = k.saat || (k.butun_gun ? DIL.T('bütün gün') : '');
    if (gunuyle) { var t = tarih(k.gun); yan = t.getDate() + ' ' + aylar()[t.getMonth()].slice(0, 3) + (yan ? ' ' + yan : ''); }
    return '<div class="tk">' +
      (k.id ? '<span class="tk-sil' + (silinecek === anahtar ? ' emin' : '') + '" data-sil="' + anahtar + '">' + (silinecek === anahtar ? DIL.T('Sil?') : '✕') + '</span>' : '') +
      (yan ? '<em>' + yan + '</em>' : '') + SIMGE[k.tur] + ' ' + kacis(k.yazi) +
      (k.tur === 'dogum' ? (k.yas ? ' · ' + k.yas + l(' yaş', '') : '') : '') + '</div>';
  }

  function formHtml() {
    var html = '<div class="etiket">' + SIMGE[form] + ' ' + DIL.T(form === 'dogum' ? 'Kimin doğum günü?' : form === 'hatirlatma' ? 'Neyi hatırlatayım?' : 'Notun') + '</div>' +
      '<textarea id="takvim-yazi" rows="1" autocomplete="off" maxlength="' + (form === 'dogum' ? 40 : form === 'not' ? 500 : 200) + '">' + kacis(taslak.yazi) + '</textarea>';
    if (form === 'hatirlatma') {
      html += '<div class="etiket">' + DIL.T('Saat') + '</div>' +
        (taslak.butun ? '' : '<input id="takvim-saat" class="kisa" type="time" value="' + kacis(taslak.saat) + '"> ') +
        '<span class="cip' + (taslak.butun ? ' secili' : '') + '" data-is="butun">' + DIL.T('Bütün gün') + '</span>' +
        (taslak.butun ? '<p class="tk-not">' + DIL.T('Çalmaz; o gün sabah 7\'den gece yarısına kadar gözlerimin altında durur.') + '</p>' : '');
    }
    if (form === 'dogum') {
      html += '<div class="etiket">' + DIL.T('Doğum yılı (istersen)') + '</div><input id="takvim-yil" class="kisa" type="tel" maxlength="4" value="' + kacis(taslak.yil) + '">';
      html += '<div class="etiket">' + DIL.T('Fotoğrafı') + '</div>';
      if (!fotolar) { html += '<p class="tk-not">...</p>'; }
      else if (!fotolar.length) { html += '<p class="tk-not">' + DIL.T('Önce Fotoğraflar\'a bir aile fotoğrafı ekle.') + '</p>'; }
      else {
        html += '<div id="takvim-fotolar">';
        for (var i = 0; i < fotolar.length; i++) { html += '<img src="' + fotolar[i].kucuk + '" data-foto="' + fotolar[i].id + '"' + (fotolar[i].id === foto ? ' class="secili"' : '') + ' alt="">'; }
        html += '</div>';
      }
    }
    return html + '<div class="tk-hata">' + kacis(hata) + '</div><button id="takvim-kaydet" data-is="kaydet" class="dugme">' + DIL.T('Kaydet') + '</button> ' +
      '<button data-is="vazgec" class="dugme ikincil">' + DIL.T('Vazgeç') + '</button>';
  }

  function yanCiz() {
    var html = '', i, ks;
    if (secili) {
      var t = tarih(secili);
      html = '<div class="tk-baslik">' + t.getDate() + ' ' + aylar()[t.getMonth()] + ' ' + gunler()[t.getDay()] + '</div>';
    }
    if (form) { $('takvim-yan').innerHTML = html + formHtml(); formBagla(); return; }
    if (secili) {
      ks = gununKayitlari(secili);
      for (i = 0; i < ks.length; i++) { html += kayitHtml(ks[i]); }
      if (!ks.length) { html += '<p class="tk-not">' + DIL.T('Bu gün boş.') + '</p>'; }
      if (secili >= bugun) { html += '<button data-is="hatirlatma" class="dugme ikincil">⏰ + ' + DIL.T('Hatırlatma') + '</button> '; }
      html += '<button data-is="dogum" class="dugme ikincil">🎂 + ' + DIL.T('Doğum günü') + '</button> ' +
        '<button data-is="not" class="dugme ikincil">📝 + ' + DIL.T('Not') + '</button>';
    } else if (veri) {
      // gün seçilmediyse: bu ayda sıradakiler ve günsüz notlar
      var ayBasi = yil + '-' + iki(ay + 1), say = 0;
      html += '<div class="tk-baslik">' + DIL.T('Sıradakiler') + '</div>';
      for (i = 0; i < veri.kayitlar.length; i++) {
        var k = veri.kayitlar[i];
        if (k.gun >= bugun && k.gun.slice(0, 7) >= ayBasi) { html += kayitHtml(k, true); say++; }
      }
      if (!say) { html += '<p class="tk-not">' + DIL.T('Bir şey yok. Eklemek için bir güne dokun.') + '</p>'; }
      if (yil > veri.dini_son_yil) { html += '<p class="tk-not">' + DIL.T('Bu yılın bayram tarihlerini daha bilmiyorum.') + '</p>'; }
      html += '<div class="tk-baslik">' + DIL.T('Notlarım') + '</div>';
      for (i = 0; i < veri.notlar.length; i++) { html += kayitHtml(veri.notlar[i]); }
      html += '<button data-is="not" class="dugme ikincil">📝 + ' + DIL.T('Not') + '</button>';
    }
    if (hata) { html += '<div class="tk-hata">' + kacis(hata) + '</div>'; }
    $('takvim-yan').innerHTML = html;
  }

  function formBagla() {
    function bagla(id, alan) { if ($(id)) { $(id).oninput = $(id).onchange = function () { taslak[alan] = this.value; }; } }
    bagla('takvim-yazi', 'yazi');
    bagla('takvim-saat', 'saat');
    bagla('takvim-yil', 'yil');
    buyuyenAlan($('takvim-yazi'), function () { kaydet($('takvim-kaydet')); });
  }
  function ciz() { izgaraCiz(); yanCiz(); }

  // basta: tabletin saati yanlışsa sunucunun ayına geçilir
  function yukle(basta) {
    var bu = ++sira, ilk = ilkKutu(), son = ilkKutu();
    son.setDate(son.getDate() + 41);
    KIARA.istek('GET', '/api/takvim?ilk=' + yazili(ilk) + '&son=' + yazili(son), null, function (c) {
      if (bu !== sira || !c) { return; }
      veri = c;
      bugun = c.bugun;
      if (basta === true && !secili && !form && bugun.slice(0, 7) !== yil + '-' + iki(ay + 1)) { bugunuAc(); return; }
      if (!form) { ciz(); } else { izgaraCiz(); }
    }, function (neden) { if (bu === sira) { hata = neden; yanCiz(); } });
  }

  function ayaGit(fark, basta) {
    var t = new Date(yil, ay + fark, 1, 12);
    yil = t.getFullYear(); ay = t.getMonth();
    veri = null;
    secili = form = hata = silinecek = '';
    ciz();
    yukle(basta);
  }

  function bugunuAc(basta) {
    var t = bugun ? tarih(bugun) : new Date();
    yil = t.getFullYear(); ay = t.getMonth();
    ayaGit(0, basta);
  }

  function formAc(tur) {
    form = tur;
    hata = '';
    foto = 0;
    taslak = { yazi: '', saat: '09:00', butun: false, yil: '' };
    if (tur === 'dogum') {
      fotolar = null;
      ALBUM.aileFotolari(function (a) { fotolar = a; if (form === 'dogum') { yanCiz(); } });
    }
    yanCiz();
    $('takvim-yazi').focus();
  }

  function kaydet(dugme) {
    if (dugme.disabled) { return; }
    dugme.disabled = true;
    KIARA.istek('POST', '/api/takvim', {
      tur: form, gun: secili, saat: taslak.saat.slice(0, 5), butun_gun: taslak.butun, yazi: taslak.yazi, yil: parseInt(taslak.yil, 10) || 0, foto: foto
    }, function () { form = hata = ''; yanCiz(); yukle(); }, function (neden) { hata = neden; yanCiz(); });
  }

  function yanaBasildi(e) {
    var el = e.target, is = el.getAttribute('data-is'), s = el.getAttribute('data-sil'), f = el.getAttribute('data-foto');
    if (s) {
      if (silinecek !== s) { silinecek = s; yanCiz(); return; } // ikinci basışta silinir
      silinecek = hata = '';
      KIARA.istek('POST', '/api/takvim/' + s + '/sil', null, yukle, function (neden) { hata = neden; yanCiz(); });
    } else if (f) {
      foto = foto === +f ? 0 : +f;
      yanCiz();
    } else if (is === 'kaydet') { kaydet(el); }
    else if (is === 'butun') { taslak.butun = !taslak.butun; yanCiz(); }
    else if (is === 'vazgec') { form = hata = ''; yanCiz(); }
    else if (is) { formAc(is); }
  }

  function kur() {
    kurulu = true;
    $('takvim-once').onclick = function () { ayaGit(-1); };
    $('takvim-sonra').onclick = function () { ayaGit(1); };
    $('takvim-izgara').onclick = function (e) {
      var el = e.target;
      while (el && el.getAttribute && !el.getAttribute('data-gun')) { el = el.parentNode; }
      if (!el || !el.getAttribute) { return; }
      var g = el.getAttribute('data-gun');
      secili = g === secili ? '' : g; // aynı güne yine dokununca listeye dön
      form = hata = silinecek = '';
      ciz();
    };
    $('takvim-yan').onclick = yanaBasildi;
  }

  return {
    ac: function () {
      if (!kurulu) { kur(); }
      bugunuAc(true);
    },
    unut: function () { sira++; veri = null; secili = form = hata = ''; if (kurulu) { $('takvim-yan').innerHTML = $('takvim-izgara').innerHTML = ''; } }
  };
})();
