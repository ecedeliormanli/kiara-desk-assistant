/* Kiara'nın takıları (toka, gözlük, şapka...). ES5.

   YENİ TAKI EKLEMEK:
   1) Aşağıya bir kayıt ekle: ad (menüde görünen), yuva (toka | gozluk | bas | boyun),
      renk (varsayılan renk) ve ciz(c, y, renk) fonksiyonu.
   2) Sunucuda internal/core/look.go içindeki Accessories listesine aynı adı ekle.
   Ayar ekranı yeni takıyı kendiliğinden gösterir.

   ciz'e gelen y (yüzün o anki ölçüleri, piksel):
     y.sol, y.sag  : { x, y (göz merkezi), g (genişlik), h (o anki yükseklik), tamH (kırpmasız yükseklik) }
     y.temel       : göz boyu ölçeği (her şeyi buna göre büyüt/küçült)
     y.ust         : gözlerin üst kenarı (kırpmasız)
     y.orta        : iki gözün ortası (x)
     y.mutlu       : 0..1 */
(function () {
  'use strict';

  function yildiz(c, x, y, r, renk) {
    c.fillStyle = renk;
    c.beginPath();
    for (var i = 0; i < 10; i++) {
      var a = -Math.PI / 2 + i * Math.PI / 5, rr = i % 2 ? r * 0.45 : r;
      if (i === 0) { c.moveTo(x + rr * Math.cos(a), y + rr * Math.sin(a)); } else { c.lineTo(x + rr * Math.cos(a), y + rr * Math.sin(a)); }
    }
    c.closePath();
    c.fill();
  }

  function kalp(c, x, y, s, renk) {
    c.fillStyle = renk;
    c.beginPath();
    c.moveTo(x, y + s * 0.35);
    c.bezierCurveTo(x - s * 1.1, y - s * 0.35, x - s * 0.45, y - s * 1.05, x, y - s * 0.45);
    c.bezierCurveTo(x + s * 0.45, y - s * 1.05, x + s * 1.1, y - s * 0.35, x, y + s * 0.35);
    c.closePath();
    c.fill();
  }

  function yuvarlakKare(c, x, y, g, h, r) {
    r = Math.max(0, Math.min(r, g / 2, h / 2));
    c.beginPath();
    c.moveTo(x + r, y);
    c.arcTo(x + g, y, x + g, y + h, r);
    c.arcTo(x + g, y + h, x, y + h, r);
    c.arcTo(x, y + h, x, y, r);
    c.arcTo(x, y, x + g, y, r);
    c.closePath();
  }

  // Tokalar sağ gözün üst köşesine, "saçına" takılır.
  function tokaYeri(y) {
    return { x: y.sag.x + y.sag.g * 0.6, y: y.ust - y.temel * 0.45, s: y.temel * 0.32 };
  }

  function gozlukCercevesi(c, y, renk, sekil, cam) {
    var kalin = Math.max(3, y.temel * 0.07);
    var gozler = [y.sol, y.sag], i, e, rx, ry;
    c.lineWidth = kalin;
    c.strokeStyle = renk;
    for (i = 0; i < 2; i++) {
      e = gozler[i];
      rx = e.g * 0.5 + y.temel * 0.22;
      ry = e.tamH * 0.5 + y.temel * 0.18;
      if (sekil === 'daire') {
        c.beginPath();
        c.arc(e.x, e.y, Math.max(rx, ry), 0, Math.PI * 2);
      } else {
        yuvarlakKare(c, e.x - rx, e.y - ry, rx * 2, ry * 2, y.temel * 0.18);
      }
      if (cam) { c.fillStyle = cam; c.fill(); }
      c.stroke();
    }
    // köprü
    var solKenar = y.sol.x + (sekil === 'daire' ? Math.max(y.sol.g * 0.5 + y.temel * 0.22, y.sol.tamH * 0.5 + y.temel * 0.18) : y.sol.g * 0.5 + y.temel * 0.22);
    var sagKenar = y.sag.x - (solKenar - y.sol.x);
    c.beginPath();
    c.moveTo(solKenar, y.sol.y - y.temel * 0.1);
    c.quadraticCurveTo(y.orta, y.sol.y - y.temel * 0.3, sagKenar, y.sag.y - y.temel * 0.1);
    c.stroke();
  }

  window.KiaraTakilar = {
    'toka-fiyonk': {
      ad: 'Fiyonk', yuva: 'toka', renk: '#ff5c9d',
      ciz: function (c, y, renk) {
        var p = tokaYeri(y), s = p.s;
        c.fillStyle = renk;
        c.beginPath();
        c.moveTo(p.x, p.y); c.lineTo(p.x - s * 1.2, p.y - s * 0.7); c.lineTo(p.x - s * 1.2, p.y + s * 0.7); c.closePath();
        c.moveTo(p.x, p.y); c.lineTo(p.x + s * 1.2, p.y - s * 0.7); c.lineTo(p.x + s * 1.2, p.y + s * 0.7); c.closePath();
        c.fill();
        c.beginPath();
        c.arc(p.x, p.y, s * 0.32, 0, Math.PI * 2);
        c.fillStyle = '#fff';
        c.globalAlpha *= 0.85;
        c.fill();
      }
    },
    'toka-kalp': {
      ad: 'Kalp', yuva: 'toka', renk: '#ff4d6d',
      ciz: function (c, y, renk) { var p = tokaYeri(y); kalp(c, p.x, p.y, p.s * 1.1, renk); }
    },
    'toka-yildiz': {
      ad: 'Yıldız', yuva: 'toka', renk: '#ffd54f',
      ciz: function (c, y, renk) { var p = tokaYeri(y); yildiz(c, p.x, p.y, p.s * 1.1, renk); }
    },

    'gozluk-yuvarlak': {
      ad: 'Yuvarlak', yuva: 'gozluk', renk: '#d0d7de',
      ciz: function (c, y, renk) { gozlukCercevesi(c, y, renk, 'daire', null); }
    },
    'gozluk-kare': {
      ad: 'Kare', yuva: 'gozluk', renk: '#d0d7de',
      ciz: function (c, y, renk) { gozlukCercevesi(c, y, renk, 'kare', null); }
    },
    'gozluk-gunes': {
      ad: 'Güneş', yuva: 'gozluk', renk: '#30363d',
      ciz: function (c, y, renk) { gozlukCercevesi(c, y, renk, 'kare', 'rgba(0,0,0,0.6)'); }
    },

    'sapka-parti': {
      ad: 'Parti şapkası', yuva: 'bas', renk: '#b388ff',
      ciz: function (c, y, renk) {
        var t = y.temel, alt = y.ust - t * 0.25, tepe = alt - t * 0.85, x = y.orta;
        c.fillStyle = renk;
        c.beginPath();
        c.moveTo(x - t * 0.55, alt); c.lineTo(x + t * 0.55, alt); c.lineTo(x, tepe); c.closePath();
        c.fill();
        c.strokeStyle = 'rgba(255,255,255,0.7)';
        c.lineWidth = Math.max(2, t * 0.06);
        c.beginPath();
        c.moveTo(x - t * 0.36, alt - t * 0.28); c.lineTo(x + t * 0.36, alt - t * 0.28);
        c.moveTo(x - t * 0.18, alt - t * 0.56); c.lineTo(x + t * 0.18, alt - t * 0.56);
        c.stroke();
        yildiz(c, x, tepe, t * 0.16, '#fff');
      }
    },
    'tac': {
      ad: 'Taç', yuva: 'bas', renk: '#ffd54f',
      ciz: function (c, y, renk) {
        var t = y.temel, alt = y.ust - t * 0.25, x = y.orta, w = t * 0.75;
        c.fillStyle = renk;
        c.beginPath();
        c.moveTo(x - w, alt);
        c.lineTo(x - w, alt - t * 0.5);
        c.lineTo(x - w * 0.5, alt - t * 0.25);
        c.lineTo(x, alt - t * 0.7);
        c.lineTo(x + w * 0.5, alt - t * 0.25);
        c.lineTo(x + w, alt - t * 0.5);
        c.lineTo(x + w, alt);
        c.closePath();
        c.fill();
        c.fillStyle = '#ff4d6d';
        c.beginPath();
        c.arc(x, alt - t * 0.15, t * 0.08, 0, Math.PI * 2);
        c.fill();
      }
    },
    'kulaklik': {
      ad: 'Kulaklık', yuva: 'bas', renk: '#5c6bc0',
      ciz: function (c, y, renk) {
        var t = y.temel;
        var sol = y.sol.x - y.sol.g * 0.5 - t * 0.45, sag = y.sag.x + y.sag.g * 0.5 + t * 0.45;
        var r = (sag - sol) / 2;
        c.strokeStyle = renk;
        c.lineWidth = Math.max(4, t * 0.12);
        // bant: basık bir yay (ekranın üstünden taşmasın)
        c.save();
        c.translate(y.orta, y.sol.y);
        c.scale(1, 0.7);
        c.beginPath();
        c.arc(0, 0, r, Math.PI * 1.05, Math.PI * 1.95);
        c.restore();
        c.stroke();
        c.fillStyle = renk;
        yuvarlakKare(c, sol - t * 0.22, y.sol.y - t * 0.35, t * 0.44, t * 0.7, t * 0.15); c.fill();
        yuvarlakKare(c, sag - t * 0.22, y.sag.y - t * 0.35, t * 0.44, t * 0.7, t * 0.15); c.fill();
      }
    },

    'papyon': {
      ad: 'Papyon', yuva: 'boyun', renk: '#ff4d6d',
      ciz: function (c, y, renk) {
        var t = y.temel, x = y.orta, py = y.sol.y + y.sol.tamH / 2 + t * 0.5, w = t * 0.72, h = t * 0.3, i, k;
        c.fillStyle = renk;
        for (i = -1; i <= 1; i += 2) { // kanatlar: köşeleri yumuşak, dışa doğru açılır
          c.beginPath();
          c.moveTo(x, py - h * 0.3);
          c.quadraticCurveTo(x + i * w * 0.5, py - h * 0.75, x + i * w * 0.86, py - h);
          c.quadraticCurveTo(x + i * w, py - h, x + i * w, py - h * 0.8);
          c.quadraticCurveTo(x + i * w * 0.9, py, x + i * w, py + h * 0.8);
          c.quadraticCurveTo(x + i * w, py + h, x + i * w * 0.86, py + h);
          c.quadraticCurveTo(x + i * w * 0.5, py + h * 0.75, x, py + h * 0.3);
          c.closePath();
          c.fill();
        }
        // kıvrımlar ve düğüm: aynı rengin koyusu (üstüne yarı saydam siyah)
        c.strokeStyle = 'rgba(0,0,0,0.28)';
        c.lineWidth = Math.max(2, t * 0.03);
        for (i = -1; i <= 1; i += 2) {
          for (k = -1; k <= 1; k += 2) {
            c.beginPath();
            c.moveTo(x + i * w * 0.2, py + k * h * 0.12);
            c.lineTo(x + i * w * 0.55, py + k * h * 0.32);
            c.stroke();
          }
        }
        yuvarlakKare(c, x - t * 0.13, py - h * 0.52, t * 0.26, h * 1.04, t * 0.08);
        c.fill();
        c.fillStyle = 'rgba(0,0,0,0.25)';
        c.fill();
      }
    }
  };

  // Ayar ekranındaki sıra ve başlıklar.
  window.KiaraYuvalar = [
    { ad: 'toka', baslik: 'Toka' },
    { ad: 'gozluk', baslik: 'Gözlük' },
    { ad: 'bas', baslik: 'Başına' },
    { ad: 'boyun', baslik: 'Boynuna' }
  ];
})();
