/* Renklerin tek yeri. Kişinin iki rengi var, ikisi de "İsim, renk ve süs" panelinden seçilir:
     ekran rengi  (ben.color)              menü, kartlar, paneller, liste, LG ekranı → bu dosya boyar
     göz rengi    (ben.gorunum.goz_rengi)  gözler → yuz.js; boşsa ekran rengiyle aynı
   Yeni bir öğe kişinin renginde olacaksa rengini CSS'e değil, aşağıdaki listeye yaz.
   Her zaman aynı kalan renkler (gri, kırmızı, uyarı) CSS dosyalarındadır.
   ES5: iOS 5 ve Chrome 42 için (CSS değişkeni de yok, o yüzden kurallar buradan üretilir). */
window.TEMA = (function () {
  'use strict';
  var VARSAYILAN = '#5ce1ff'; // giriş yapılmamışken
  var ZEMIN = [5, 9, 14];
  var renk = null;

  function gecerli(hex) { return /^#[0-9a-fA-F]{6}$/.test(hex || ''); }
  function parcala(hex) { var n = parseInt(hex.slice(1), 16); return [n >> 16 & 255, n >> 8 & 255, n & 255]; }

  function kurallar(hex) {
    var c = parcala(hex);
    function rgba(a) { return 'rgba(' + c.join(',') + ',' + a + ')'; }
    // koyu(0) zemin, koyu(1) rengin kendisi
    function koyu(p) {
      var s = [];
      for (var i = 0; i < 3; i++) { s.push(Math.round(ZEMIN[i] + (c[i] - ZEMIN[i]) * p)); }
      return 'rgb(' + s.join(',') + ')';
    }
    var ustYazi = 0.299 * c[0] + 0.587 * c[1] + 0.114 * c[2] > 140 ? '#10151b' : '#fff'; // dolu düğmenin yazısı okunsun
    var dolu = 'background:' + hex + ';color:' + ustYazi;
    var kutu = 'background:' + koyu(0.09), basili = 'background:' + koyu(0.4);
    return [
      // yüz: kart, menü, süsleme paneli
      ['#yazi', 'color:' + koyu(0.45)],
      ['#yazi b', 'color:' + koyu(0.8)],
      ['#kart', 'background:' + koyu(0.09) + ';border-color:' + koyu(0.4) + ';-webkit-box-shadow:0 0 30px ' + rgba(0.15) + ';box-shadow:0 0 30px ' + rgba(0.15)],
      ['#kart-baslik,#menu-ad,.kutu b,.panel-ust,.ayar-baslik', 'color:' + hex],
      ['#kart-satirlar li', 'border-bottom-color:' + koyu(0.2)],
      ['#kart-satirlar li:before,#muzik-dolu', 'background:' + hex],
      ['.kutu svg', 'stroke:' + hex],
      ['.kutu button', kutu + ';border-color:' + koyu(0.35)],
      ['.kutu button:active,.ht button:active', basili],
      ['#ayar', 'border-color:' + koyu(0.35)],
      ['#ayar .cip.secili,#kartlar .cip.secili,#ev .cip.secili,#notlar .cip.secili,#takvim .cip.secili,.ev-gun.yapildi,.ayar-dugmeler button,#kart-dugme', dolu],
      // hesap makinesi, müzik, mail, takvim, albüm
      ['.ht button,#muzik-tuslar button,.sarki,.mail,.tk,.tg div,#album-ust button', kutu],
      ['.ht button.islem', 'background:' + koyu(0.2)],
      ['.sarki.calan,#muzik-tuslar #muzik-karisik.secili', 'background:' + koyu(0.3)],
      ['#muzik-ekle b,#album-ekle b,#takvim .panel-ust #takvim-kartlar,#album-ust button.secili,.tg.bugun b', dolu],
      // takvim ve albüm
      ['.tg.tatil div', 'background:' + koyu(0.32)],
      ['.tg.secili div,.foto.secili img,#takvim-fotolar img.secili', 'border-color:' + hex],
      ['.tk-baslik,#takvim-ay,.tk em,#ev b', 'color:' + hex],
      // liste ve giriş
      ['.tus:active,.dugme,#kiara-form .dugme,#yeni-bant .dugme', dolu],
      ['.sekme.secili', 'border-bottom-color:' + hex],
      ['#yeni-bant', 'background:' + koyu(0.28)],
      ['.gorev.yeni,#kiara-cevap', 'border-left-color:' + hex],
      ['.gorev.bitti .tik', dolu + ';border-color:' + hex],
      ['.sayfa-adi', 'color:' + hex],
      ['#kiara-yazi', 'border-color:' + hex],
      ['#kiara-cevap', 'background:' + koyu(0.15)]
    ];
  }

  function ayarla(hex) {
    hex = gecerli(hex) ? hex : VARSAYILAN;
    if (hex === renk) { return; }
    renk = hex;
    var k = kurallar(hex), css = '';
    for (var i = 0; i < k.length; i++) { css += k[i][0] + '{' + k[i][1] + '}\n'; }
    document.getElementById('tema').textContent = css;
    GOSTERGE.boya(hex);
  }

  return {
    ayarla: ayarla,
    gecerli: gecerli,
    renk: function () { return renk; }
  };
})();
