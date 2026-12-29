/* Pomodoro: gözlerin altındaki geri sayım ve odaklanmış yüz. Sayaç netbook'ta
   durur (/api/pomodoro), aşama değişince canlı bağlantıdan haber gelir. ES5. */
window.POMODORO = (function () {
  'use strict';
  var ESITLE = 60 * 1000;
  var d = null, bitis = 0, sonSoru = 0, kisi = 0, degisti = null;

  function simdi() { return new Date().getTime(); }
  function kur(yeni) { // yeni: { asama, tur, tur_sayisi, kalan, sure } ya da null
    var onceki = d && d.asama;
    d = yeni || null;
    bitis = d ? simdi() + d.kalan * 1000 : 0; // tabletin saati yanlış olabilir, kalan süre esastır
    sonSoru = simdi();
    if ((d && d.asama) !== onceki && degisti) { degisti(); }
  }
  function al() {
    var k = kisi;
    sonSoru = simdi();
    if (!k) { return; }
    KIARA.istek('GET', '/api/pomodoro', null, function (yeni) { if (k === kisi) { kur(yeni); } });
  }

  function sure(ms) {
    var s = Math.max(0, Math.ceil(ms / 1000)), sn = s % 60;
    return Math.floor(s / 60) + ':' + (sn < 10 ? '0' : '') + sn;
  }

  // haber kaçtıysa (bağlantı kopmuş olabilir) sor
  function esitle() { if (simdi() - sonSoru > (bitis - simdi() < -8000 ? 10000 : ESITLE)) { al(); } }

  /* c: yüzün tuvali, y: sayacın üst kenarı, boy: rakam yüksekliği */
  function ciz(c, orta, y, boy, renk) {
    if (!d) { return; }
    var kalan = bitis - simdi(), gen = boy * 4.2, kalinlik = Math.max(4, boy * 0.09), i;
    esitle();
    var dolu = Math.max(0, Math.min(1, 1 - kalan / (d.sure * 1000)));
    var ana = c.globalAlpha;
    c.textAlign = 'center';
    c.textBaseline = 'top';
    c.fillStyle = renk;
    c.font = '300 ' + Math.round(boy) + 'px Helvetica, Arial, sans-serif';
    c.fillText(sure(kalan), orta, y);
    c.font = Math.round(Math.max(15, boy * 0.3)) + 'px Helvetica, Arial, sans-serif';
    c.globalAlpha = ana * 0.7;
    c.fillText(DIL.T(d.asama === 'mola' ? 'mola' : 'odaklan'), orta, y + boy * 1.5);
    c.globalAlpha = ana * 0.2;
    c.fillRect(orta - gen / 2, y + boy * 1.2, gen, kalinlik);
    c.globalAlpha = ana;
    c.fillRect(orta - gen / 2, y + boy * 1.2, gen * dolu, kalinlik);
    // turlar: biten ve süren dolu, kalanlar soluk
    for (i = 1; i <= d.tur_sayisi; i++) {
      c.globalAlpha = ana * (i <= d.tur ? 1 : 0.25);
      c.beginPath();
      c.arc(orta + (i - (d.tur_sayisi + 1) / 2) * boy * 0.32, y + boy * 2.05, boy * 0.07, 0, Math.PI * 2);
      c.fill();
    }
    c.globalAlpha = ana;
    c.textAlign = 'left';
    c.textBaseline = 'alphabetic';
  }

  // Kart açıkken: sağ üst köşede sadece kalan süre.
  function kucukCiz(c, sag, y, renk) {
    if (!d) { return; }
    esitle();
    c.textAlign = 'right';
    c.textBaseline = 'top';
    c.fillStyle = renk;
    c.font = '300 30px Helvetica, Arial, sans-serif';
    c.fillText(sure(bitis - simdi()), sag, y);
    c.textAlign = 'left';
    c.textBaseline = 'alphabetic';
  }

  return {
    // f: aşama değişince çağrılır
    izle: function (f) { degisti = f; },
    kisi: function (id) { if (id !== kisi) { kisi = id; kur(null); } al(); },
    kur: kur,
    al: al,
    suruyor: function () { return !!d; },
    odakMi: function () { return !!d && d.asama === 'calis'; },
    ciz: ciz,
    kucukCiz: kucukCiz
  };
})();
