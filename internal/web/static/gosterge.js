/* LG'nin havalı ekranının (internal/ekran/sahne.go) tabletteki hali.
   ES5: Chrome 42 ve iOS 5'te çalışır. Yazılar HTML, sadece küre, gözler,
   grafikler ve ses dalgası tuvale çizilir; cihaz yetişemezse kendiliğinden yavaşlar.
   Yüzün içinde yaşar: yuz.js açar, kapatır ve her karede ciz() der.
   Renk kişinin ekran rengidir (tema.js). Veriler: GET /api/gosterge (sadece kendi görevleri). */
window.GOSTERGE = (function () {
  'use strict';

  var DUGUM = 95, SORMA = 5000, YAZI_SATIR = 14;
  var acik = false, kuruldu = false;
  var T = [], VURGU = '#8fe8ff';           // tonlar: 1 en sönük .. 5 tam renk, 6 beyaza yakın
  var d = null, bagli = null, saatFarki = 0, sonOlay = 0, istekte = false, sonIstek = 0;
  var hal = 'bos', enerji = 0.25, donus = 0, t = 0, adim = 0;
  var gecmis = { cpu: [], ram: [], ag: [] }, sonGrafik = 0;
  var akis = [], sira = [], sonraSatir = 0, bilgiNo = 0;
  var pt = [], q = [], bag = [], isik = [];
  var sonCizim = 0, aralik = 80, yuk = 0;  // saniyede ~12 kare
  var tuv = {}, kutuYazi = {};

  function l(tr, en) { return DIL.en() ? en : tr; }
  function iki(n) { return (n < 10 ? '0' : '') + n; }
  function simdi() { return new Date(new Date().getTime() + saatFarki); }
  function saat(z, sn) { return iki(z.getHours()) + ':' + iki(z.getMinutes()) + (sn ? ':' + iki(z.getSeconds()) : ''); }
  function yuzde(v) { var n = Math.round(v * 100); return DIL.en() ? n + '%' : '%' + n; }
  function hiz(b) { return b >= 1e6 ? (b / 1e6).toFixed(1) + ' MB/s' : Math.round(b / 1e3) + ' KB/s'; }
  function para() { return d.harcama.toFixed(2) + (d.butce > 0 ? ' / ' + Math.round(d.butce) : '') + ' $'; }
  function yaz(id, html) { if (kutuYazi[id] !== html) { kutuYazi[id] = html; $(id).innerHTML = html; } }
  function renkli(ton, s) { return '<i class="t' + ton + '">' + kacis(s) + '</i>'; }

  /* ---- Renkler: LG'deki tonların aynısı, kişinin renginden ---- */
  function hsl(hex) {
    var n = parseInt(hex.slice(1), 16), r = (n >> 16 & 255) / 255, g = (n >> 8 & 255) / 255, b = (n & 255) / 255;
    var mx = Math.max(r, g, b), mn = Math.min(r, g, b), f = mx - mn, L = (mx + mn) / 2, h = 0;
    if (f) { h = mx === r ? (g - b) / f % 6 : mx === g ? (b - r) / f + 2 : (r - g) / f + 4; }
    return { h: (h * 60 + 360) % 360, s: f ? f / (1 - Math.abs(2 * L - 1)) * 100 : 0, l: L * 100 };
  }
  function boya(hex) {
    var k = hsl(hex), L = Math.max(k.l, 45);
    function ton(s, m) { return 'hsl(' + Math.round(k.h) + ',' + Math.round(k.s * s) + '%,' + Math.round(L * m) + '%)'; }
    T = ['#000', ton(0.6, 0.25), ton(0.62, 0.45), ton(0.65, 0.7), ton(0.8, 0.88), hex, '#fff'];
    VURGU = k.s > 20 && k.h > 165 && k.h < 225 ? '#ffd98f' : '#8fe8ff'; // mavi yüzde açık mavi seçilmez
    T.push(VURGU);
    var css = '#gosterge{color:' + T[4] + '}#gosterge .gk{border-color:' + T[2] + '}#gosterge h3{color:' + T[5] + '}';
    for (var i = 1; i < T.length; i++) { css += '#gosterge .t' + i + '{color:' + T[i] + '}#gosterge .b' + i + '{background:' + T[i] + '}'; }
    $('gosterge-renk').textContent = css;
  }

  /* ---- Küre ---- */
  function kureKur() {
    var i, j, y, r, a;
    for (i = 0; i < DUGUM; i++) {
      y = 1 - 2 * (i + 0.5) / DUGUM; r = Math.sqrt(1 - y * y); a = i * 2.39996;
      pt.push([Math.cos(a) * r, y, Math.sin(a) * r]);
      q.push([0, 0, 0]);
    }
    function uzaklik(p, k) { return (p[0] - k[0]) * (p[0] - k[0]) + (p[1] - k[1]) * (p[1] - k[1]) + (p[2] - k[2]) * (p[2] - k[2]); }
    for (i = 0; i < DUGUM; i++) {
      var ns = [];
      for (j = 0; j < DUGUM; j++) { if (j !== i) { ns.push({ j: j, d: uzaklik(pt[i], pt[j]) }); } }
      ns.sort(function (x, z) { return x.d - z.d; });
      for (j = 0; j < 3; j++) { if (i < ns[j].j) { bag.push([i, ns[j].j]); } }
    }
  }

  function tuvalKur(id) {
    var el = $(id), kutu = el.parentNode, v = tuv[id] || (tuv[id] = { c: el.getContext('2d') });
    v.g = el.offsetWidth || kutu.clientWidth; v.y = el.offsetHeight || kutu.clientHeight;
    var o = Math.min(window.devicePixelRatio || 1, 2);
    el.width = Math.round(v.g * o); el.height = Math.round(v.y * o);
    v.c.setTransform(o, 0, 0, o, 0, 0);
    v.n = Math.max(3, Math.round(Math.min(window.innerWidth, window.innerHeight * 1.7) / 256)); // nokta aralığı
  }
  function temizle(v) { v.c.clearRect(0, 0, v.g, v.y); }
  function nokta(v, x, y) { // ızgaraya oturan kare nokta
    var n = v.n;
    v.c.fillRect(Math.floor(x / n) * n, Math.floor(y / n) * n, n - 1, n - 1);
  }
  function cizgi(v, a, b) {
    var dx = b[0] - a[0], dy = b[1] - a[1], n = Math.max(1, Math.ceil(Math.max(Math.abs(dx), Math.abs(dy)) / v.n));
    for (var i = 0; i <= n; i++) { nokta(v, a[0] + dx * i / n, a[1] + dy * i / n); }
  }
  function halka(v, cx, cy, r, adet, h, uz, renk) {
    v.c.fillStyle = renk;
    for (var j = 0; j < adet; j++) {
      for (var u = 0; u < uz; u += v.n / r) {
        var a = j * 2 * Math.PI / adet + t * h + u;
        nokta(v, cx + Math.cos(a) * r, cy + Math.sin(a) * r);
      }
    }
  }

  function kureCiz() {
    var v = tuv['g-kure'], c = v.c, cx = v.g / 2, cy = v.y / 2, R = Math.min(v.g, v.y) / 2 / 1.27;
    var sa = Math.sin(donus), ca = Math.cos(donus), st = Math.sin(0.42), ct = Math.cos(0.42), i, k, a, b;
    temizle(v);
    for (i = 0; i < DUGUM; i++) {
      var p = pt[i], s = R * (1 + enerji * 0.1 * Math.sin(t * 7 + i * 1.7));
      var x = p[0] * ca + p[2] * sa, z = -p[0] * sa + p[2] * ca;
      q[i][0] = cx + x * s; q[i][1] = cy + (p[1] * ct - z * st) * s; q[i][2] = p[1] * st + z * ct;
    }
    // renk değiştirmek pahalı: önce arkadakiler, sonra öndekiler
    for (k = 1; k <= 3; k++) {
      c.fillStyle = T[k === 3 && enerji > 0.6 ? 4 : k];
      for (i = 0; i < bag.length; i++) {
        a = q[bag[i][0]]; b = q[bag[i][1]];
        var o = (a[2] + b[2]) / 2;
        if ((o < -0.1 ? 1 : o < 0.5 ? 2 : 3) === k) { cizgi(v, a, b); }
      }
    }
    for (i = 0; i < DUGUM; i++) {
      a = q[i];
      if (a[2] < 0) { c.fillStyle = T[2]; nokta(v, a[0], a[1]); continue; }
      c.fillStyle = Math.sin(t * (1 + enerji * 5) + i * 2.3) > 1.2 - enerji ? T[6] : T[5];
      nokta(v, a[0], a[1]); nokta(v, a[0] + v.n, a[1]); nokta(v, a[0], a[1] + v.n); nokta(v, a[0] + v.n, a[1] + v.n);
    }
    c.fillStyle = VURGU;
    for (i = 0; i < isik.length; i++) {
      a = q[bag[isik[i].b][0]]; b = q[bag[isik[i].b][1]];
      if (a[2] > -0.2) {
        var X = a[0] + (b[0] - a[0]) * isik[i].p, Y = a[1] + (b[1] - a[1]) * isik[i].p;
        nokta(v, X, Y); nokta(v, X + v.n, Y);
      }
    }
    halka(v, cx, cy, R * 1.16, 3, 0.5, 1.2, T[3]);
    halka(v, cx, cy, R * 1.24, 24, -0.15, 0.05, T[2]);
    halka(v, cx, cy, R * 1.08, 2, -0.9, 0.5, enerji > 0.6 ? VURGU : T[2]);
  }

  function gozCiz() {
    var v = tuv['g-goz'], n = v.n, k = Math.min(v.g / 48, v.y / 28) / n, w = 8 * k, h = 11 * k; // nokta cinsinden
    var kirp = t % 4.3 < 0.14, bak = hal === 'dusunuyor' ? Math.sin(t * 2) * 5 * k : Math.sin(t * 0.6) * 2 * k;
    if (hal === 'dinliyor') { h = 13 * k; }
    temizle(v);
    v.c.fillStyle = T[5];
    for (var s = -1; s <= 1; s += 2) {
      var X = Math.round(v.g / 2 / n + s * 13 * k + bak), Y = Math.round(v.y / 2 / n);
      for (var y = -Math.round(h); y <= h; y++) {
        for (var x = -Math.floor(w); x <= w; x++) {
          var r, yan;
          if (hal === 'mutlu' || hal === 'gosteriyor') {
            r = Math.sqrt(x * x / (w * w) + (y - 3 * k) * (y - 3 * k) / (h * h * 0.81));
            yan = r < 1 && r > 0.55 && y < 2 * k;
          } else if (kirp) {
            r = Math.sqrt(x * x / (w * w) + y * y / (h * h * 0.2));
            yan = r < 1 && r > 0.5 && y > -1;
          } else {
            var a = x * x / (w * w), b = y * y / (h * h);
            yan = a * a + b * b < 1 && !(hal === 'dusunuyor' && y < -h * 0.25);
          }
          if (yan) { v.c.fillRect((X + x) * n, (Y + y) * n, n - 1, n - 1); }
        }
      }
    }
  }

  function dalgaCiz() {
    var v = tuv['g-ses'], n = v.n, adet = Math.floor(v.g / n), orta = v.y / 2;
    var guc = v.y / 2 * (hal === 'dinliyor' || hal === 'mutlu' || hal === 'gosteriyor' ? 0.8 : hal === 'dusunuyor' ? 0.35 : 0.12);
    var kat = [[0.29, 12, 0.5, 2], [0.23, 9, 0.75, 3], [0.17, 6, 1, 5]];
    temizle(v);
    for (var j = 0; j < 3; j++) {
      v.c.fillStyle = T[kat[j][3]];
      for (var i = 0; i < adet; i++) {
        var e = Math.sin(i / (adet - 1) * Math.PI) * guc * (0.6 + 0.4 * Math.sin(t * 5 + i * 0.05));
        nokta(v, i * n, orta + Math.sin(i * kat[j][0] + t * kat[j][1]) * e * kat[j][2]);
      }
    }
  }

  function grafikCiz() {
    var adlar = ['cpu', 'ram', 'ag'];
    for (var i = 0; i < 3; i++) {
      var v = tuv['g-' + adlar[i]], g = gecmis[adlar[i]], n = v.n, adet = Math.floor(v.g / n), sat = Math.floor(v.y / n);
      temizle(v);
      for (var x = 0; x < adet; x++) {
        var o = g[g.length - adet + x];
        if (o === undefined) { continue; }
        var ust = Math.max(1, Math.round(o * sat));
        for (var y = 0; y < ust; y++) {
          v.c.fillStyle = T[ust - y <= 2 ? 5 : 2];
          v.c.fillRect(x * n, (sat - 1 - y) * n, n - 1, n - 1);
        }
      }
    }
  }

  /* ---- Yazı kutuları ---- */
  function cubuk(v, adet, ton) {
    var s = '<span class="cubuk">';
    for (var i = 0; i < adet; i++) { s += '<i class="b' + (i < v * adet ? ton || 5 : 1) + '"></i>'; }
    return s + '</span>';
  }
  function kalan(sn) {
    var a = Math.max(0, Math.round(sn));
    return a >= 3600 ? Math.floor(a / 3600) + ':' + iki(Math.floor(a / 60) % 60) + ':' + iki(a % 60) : Math.floor(a / 60) + ':' + iki(a % 60);
  }

  function islerYaz() {
    var s = '', i, z = simdi();
    if (!d) { return renkli(3, l('beyne bağlanıyorum...', 'connecting to my brain...')); }
    if (d.sahibi) {
      if (!d.github) { return renkli(3, l('GitHub takibi kapalı', 'GitHub tracking is off')); }
      if (!d.bakis) { return renkli(3, l('GitHub\'a bakıyorum...', 'checking GitHub...')); }
      if (!d.isler.length) { s = renkli(3, l('açık iş yok, ortalık sakin', 'no open jobs, all quiet')); }
      for (i = 0; i < d.isler.length && i < 3; i++) {
        var j = d.isler[i], ton = j.onem ? 7 : j.canli ? 5 : 3;
        s += '<p class="tek">' + renkli(ton, '› ') + renkli(4, j.ad) + '</p><p class="tek sagda">' + renkli(ton, j.durum) + '</p>'; // dar kutu: durum alt satırda
      }
      return s;
    }
    if (!d.sayaclar.length) { return renkli(3, l('kurulu bir şey yok', 'nothing set')); }
    for (i = 0; i < d.sayaclar.length && i < 4; i++) {
      var h = d.sayaclar[i], v = new Date(h.vakit * 1000);
      var ne = h.sayac ? kalan(h.vakit - z.getTime() / 1000) :
        (v.toDateString() === z.toDateString() ? '' : v.getDate() + '.' + iki(v.getMonth() + 1) + ' ') + (h.butun_gun ? DIL.T('bütün gün') : saat(v));
      s += '<p><i class="sag t' + (h.sayac ? 7 : 5) + '">' + ne + '</i><span class="tek">' + renkli(5, '› ') + renkli(4, h.ad) + '</span></p>';
    }
    return s;
  }

  function bugunYaz() {
    if (!d) { return renkli(3, l('beyne bağlanıyorum...', 'connecting to my brain...')); }
    var s = '', g = d.gorevler, i, biten = 0, el = $('g-bugun');
    // alttaki 4-5 satırdan kalan yere kaç görev sığıyorsa
    var sigan = Math.max(3, Math.min(10, Math.floor(el.clientHeight / (parseFloat($('gosterge').style.fontSize) * 1.35)) - (d.sahibi ? 5 : 4)));
    for (i = 0; i < g.length; i++) { if (g[i].bitti) { biten++; } }
    if (!g.length) { s = '<p>' + renkli(3, l('liste boş, keyfine bak', 'nothing to do, enjoy')) + '</p>'; }
    for (i = 0; i < g.length && i < sigan; i++) {
      if (i === sigan - 1 && g.length > sigan) {
        s += '<p>' + renkli(3, '+' + (g.length - i) + l(' görev daha', ' more tasks')) + '</p>';
        break;
      }
      s += '<p>' + renkli(5, g[i].bitti ? '✓ ' : '· ') + renkli(g[i].bitti ? 2 : 4, g[i].baslik) + '</p>';
    }
    function satir(ad, html) { return '<p class="ikili"><b class="t3">' + ad + '</b>' + html + '</p>'; }
    s += '<div class="alt">' + satir(l('görevler', 'tasks'), cubuk(g.length ? biten / g.length : 0, 12));
    if (d.sahibi) { s += satir(l('bu ay', 'month'), renkli(3, para())); }
    if (d.hava) {
      var uv = Math.round(d.hava.uv);
      var hv = d.hava.derece + '° ' + d.hava.metin;
      s += hv.length > 13 ? '<p class="tek">' + renkli(4, hv) + '</p>' : satir(l('dışarısı', 'outside'), renkli(4, hv));
      s += satir('UV', cubuk(uv / 11, 6, uv > 2 ? 7 : 5) + renkli(uv < 3 ? 4 : 7, ' ' + uv + ' ' +
        (uv < 3 ? l('düşük', 'low') : uv < 6 ? l('orta', 'mid') : uv < 8 ? l('yüksek', 'high') : l('çok!', 'high!'))));
    } else {
      s += satir(l('dışarısı', 'outside'), renkli(2, l('bilinmiyor', 'unknown')));
    }
    return s + '</div>';
  }

  // Boşken akan satırlar. Hepsi gerçek ölçüm; bilinmeyen atlanır.
  function bilgi() {
    var y = d && d.sistem, i, s, acikGorev = 0;
    if (!y) { return l('bekliyorum', 'waiting'); }
    for (i = 0; i < d.gorevler.length; i++) { if (!d.gorevler[i].bitti) { acikGorev++; } }
    for (i = 0; i < 14; i++) {
      s = '';
      switch (bilgiNo++ % 12) {
      case 0: s = l('bellek: ', 'memory: ') + y.ram + ' / ' + y.ram_top + ' MB'; break;
      case 1: if (d.github && d.bakis) { s = 'github: ' + d.isler.length + l(' iş, son bakış ', ' jobs, last look ') + saat(new Date(d.bakis * 1000)); } break;
      case 2: s = l('işlemci: ', 'cpu: ') + yuzde(y.cpu); break;
      case 3: if (y.sinyal) { s = l('wi-fi sinyali: ', 'wi-fi signal: ') + y.sinyal + ' dBm'; } break;
      case 4: s = l('liste: ' + acikGorev + ' açık görev', 'list: ' + acikGorev + ' open tasks'); break;
      case 5: s = 'disk: ' + y.disk.toFixed(1) + ' / ' + Math.round(y.disk_top) + ' GB'; break;
      case 6: if (y.sicaklik) { s = l('sıcaklık: ', 'temperature: ') + y.sicaklik + '°'; } break;
      case 7: if (d.sahibi) { s = l('harcama: bu ay ', 'spent this month: ') + para(); } break;
      case 8: s = l('ağ trafiği: ', 'network traffic: ') + hiz(y.ag); break;
      case 9:
        var sa = Math.floor(y.uyanik / 3600);
        s = l('uyanık kaldığım süre: ', 'awake for: ') + (sa >= 24 ? Math.floor(sa / 24) + l(' gün ', ' d ') + sa % 24 + l(' saat', ' h') :
          sa + l(' saat ', ' h ') + Math.floor(y.uyanik / 60) % 60 + l(' dk', ' min'));
        break;
      case 10: s = l('nöron ağı: ' + DUGUM + ' düğüm, ' + isik.length + ' ışık yolda', 'neural net: ' + DUGUM + ' nodes, ' + isik.length + ' sparks in flight'); break;
      case 11: if (d.hava) { s = l('dışarısı: ', 'outside: ') + d.hava.derece + '° ' + d.hava.metin; } break;
      }
      if (s) { return s; }
    }
    return l('bekliyorum', 'waiting');
  }

  function soyle(metin, ton) { if (metin && sira.length < 30) { sira.push({ m: String(metin), r: ton }); } }

  function akisAdim() {
    var son = akis[akis.length - 1];
    if (son && son.n < son.m.length) { son.n = Math.min(son.m.length, son.n + 4); akisYaz(); return; }
    var yeni = sira.shift();
    if (yeni) { sonraSatir = t + 1.3; } else if (t > sonraSatir) {
      yeni = { m: bilgi(), r: 3 };
      sonraSatir = t + 1.5 + Math.random() * 2;
    }
    if (!yeni) { return; }
    yeni.n = 0; yeni.s = saat(simdi(), true);
    akis.push(yeni);
    if (akis.length > YAZI_SATIR) { akis.shift(); }
    akisYaz();
  }
  function akisYaz() {
    var s = '';
    for (var i = 0; i < akis.length; i++) {
      var a = akis[i], eski = akis.length - i > 7;
      s += '<p>' + renkli(2, a.s + ' ') + renkli(a.r, '› ') + renkli(eski ? 2 : a.r, a.m.slice(0, a.n)) +
        (i === akis.length - 1 ? '<i class="imlec b' + a.r + '"></i>' : '') + '</p>';
    }
    yaz('g-akis', s);
  }

  function basliklar() {
    var z = simdi(), ad = document.title.toLocaleUpperCase();
    var haller = { bos: l('BOŞTA', 'IDLE'), dinliyor: l('DİNLİYOR', 'LISTENING'), dusunuyor: l('DÜŞÜNÜYOR', 'THINKING'), uyuyor: l('BOŞTA', 'IDLE') };
    var aylar = l('Ocak Şubat Mart Nisan Mayıs Haziran Temmuz Ağustos Eylül Ekim Kasım Aralık', 'January February March April May June July August September October November December').split(' ');
    var gunler = l('Pazar Pazartesi Salı Çarşamba Perşembe Cuma Cumartesi', 'Sunday Monday Tuesday Wednesday Thursday Friday Saturday').split(' ');
    yaz('g-ust', '<span class="sag">' + '<i class="t3 tarih">' + z.getDate() + ' ' + aylar[z.getMonth()] + ' ' + gunler[z.getDay()] + '</i> ' + renkli(6, saat(z, true)) + '</span>' +
      renkli(6, ad) + '<i class="t3 anasistem"> // ' + l('ANA SİSTEM', 'MAIN SYSTEM') + '</i> ' +
      renkli(hal === 'bos' ? 4 : 7, (z.getSeconds() % 2 ? '● ' : '○ ') + (haller[hal] || l('TAMAM', 'DONE'))));
    yaz('g-b-kiara', kacis(ad));
    yaz('g-b-sistem', l('SİSTEM', 'SYSTEM'));
    yaz('g-b-isler', d && !d.sahibi ? l('ALARMLAR', 'ALARMS') : l('AGENT İŞLERİ', 'AGENT JOBS'));
    yaz('g-b-bugun', l('BUGÜN', 'TODAY'));
    yaz('g-b-akis', l('DÜŞÜNCE AKIŞI', 'STREAM OF THOUGHT'));
    yaz('g-b-ses', l('SES', 'VOICE'));
    yaz('g-kure-sol', l('NÖRON AĞI', 'NEURAL NET') + '<br>' + renkli(2, DUGUM + l(' düğüm', ' nodes')) + '<br>' + renkli(2, bag.length + l(' bağ', ' links')));
    yaz('g-kure-sag', l('etkinlik ', 'activity ') + yuzde(enerji));
    var y = d && d.sistem;
    yaz('g-cpu-y', 'CPU<br>' + renkli(6, y ? yuzde(y.cpu) : '...'));
    yaz('g-ram-y', 'RAM<br>' + renkli(6, y ? y.ram + ' MB' : '...'));
    yaz('g-ag-y', l('AĞ', 'NET') + '<br>' + renkli(6, y ? hiz(y.ag) : '...'));
    yaz('g-isler', islerYaz());
    yaz('g-bugun', bugunYaz());
  }

  /* ---- Sunucu ---- */
  function sor() {
    if (istekte) { return; }
    istekte = true;
    sonIstek = new Date().getTime();
    KIARA.istek('GET', '/api/gosterge', null, function (c) {
      istekte = false;
      if (!c) { return; }
      d = c;
      saatFarki = c.simdi - new Date().getTime();
      if (bagli === false) { soyle(l('beyne bağlandım', 'connected to my brain'), 4); }
      bagli = true;
      var ilk = !sonOlay;
      for (var i = 0; i < c.olaylar.length; i++) {
        if (c.olaylar[i].id > sonOlay) {
          sonOlay = c.olaylar[i].id;
          if (!ilk || i >= c.olaylar.length - 3) { soyle(c.olaylar[i].metin, 5); }
        }
      }
    }, function () {
      istekte = false;
      if (bagli !== false) { soyle(l('beyinle bağlantı koptu, yeniden deniyorum', 'lost my brain, trying again'), 7); }
      bagli = false;
    });
  }

  function kutu(sinif, id, ic) { return '<div class="gk ' + sinif + '"><h3 id="g-b-' + id + '"></h3>' + ic + '</div>'; }
  function kur() {
    var graf = '', a = ['cpu', 'ram', 'ag'];
    for (var i = 0; i < 3; i++) { graf += '<div class="olcu"><span id="g-' + a[i] + '-y"></span><canvas id="g-' + a[i] + '"></canvas></div>'; }
    $('gosterge').innerHTML = '<div id="g-ust"></div>' +
      kutu('k-kiara', 'kiara', '<canvas id="g-goz"></canvas>') + kutu('k-sistem', 'sistem', graf) +
      '<div class="k-kure"><canvas id="g-kure"></canvas><span id="g-kure-sol" class="t3"></span><span id="g-kure-sag" class="t3"></span></div>' +
      kutu('k-isler', 'isler', '<div id="g-isler" class="ic"></div>') + kutu('k-bugun', 'bugun', '<div id="g-bugun" class="ic"></div>') +
      kutu('k-akis', 'akis', '<div class="ic"><div id="g-akis"></div></div>') + kutu('k-ses', 'ses', '<canvas id="g-ses"></canvas>');
    kureKur();
    kuruldu = true;
  }

  function boyutla() {
    if (!acik) { return; }
    var G = window.innerWidth, Y = window.innerHeight;
    $('gosterge').className = Y > G ? 'dik' : '';
    $('gosterge').style.fontSize = Math.max(Y > G ? 11 : 9, Math.min(G, Y) / (Y > G ? 52 : 46)) + 'px';
    var hepsi = ['g-kure', 'g-goz', 'g-ses', 'g-cpu', 'g-ram', 'g-ag'];
    for (var i = 0; i < hepsi.length; i++) { tuvalKur(hepsi[i]); }
  }

  return {
    acikMi: function () { return acik; },
    boyutla: boyutla,
    boya: boya,
    ac: function () {
      acik = true;
      if (!kuruldu) { kur(); }
      $('gosterge').className = '';
      boyutla();
      basliklar();
      soyle(l('uyandım, buradayım', 'awake and here'), 5);
      sor();
    },
    kapat: function () { acik = false; $('gosterge').className = 'gizli'; },
    // kişi değişince öncekinin görevleri kalmasın
    unut: function () {
      d = null;
      sonOlay = 0;
      akis = [];
      sira = [];
      kutuYazi = {};
      if (kuruldu) { $('g-akis').innerHTML = $('g-isler').innerHTML = $('g-bugun').innerHTML = ''; }
    },
    // Sunucudan bir olay geldi: 5 saniyeyi beklemeden tazele.
    tazele: function () { if (acik) { sonIstek = 0; } },
    mod: function (m) {
      if (!acik || m === hal) { return; }
      if (m === 'dinliyor') { soyle(l('dinliyorum...', 'listening...'), 5); }
      if (m === 'dusunuyor') { soyle(l('düşünüyorum...', 'thinking...'), 5); }
      hal = m === 'uyuyor' ? 'bos' : m;
    },
    ciz: function () {
      var once = new Date().getTime(), dt = (once - sonCizim) / 1000;
      if (dt * 1000 < aralik) { return; }
      sonCizim = once;
      dt = Math.min(dt, 0.5);
      t += dt;
      if (once - sonIstek > SORMA) { sor(); }
      var cpu = d ? d.sistem.cpu : 0;
      var hedef = hal === 'dusunuyor' ? 1 : hal === 'bos' ? 0.2 + 0.35 * cpu : 0.75;
      enerji += (hedef - enerji) * Math.min(1, dt * 1.6);
      donus += dt * (0.3 + 0.5 * enerji);
      while (isik.length < 4 + Math.floor(enerji * 36)) { isik.push({ b: Math.floor(Math.random() * bag.length), p: 0, v: 0.4 + Math.random() }); }
      var kalanlar = [];
      for (var i = 0; i < isik.length; i++) {
        isik[i].p += isik[i].v * dt * (1 + enerji * 2);
        if (isik[i].p < 1) { kalanlar.push(isik[i]); }
      }
      isik = kalanlar;
      kureCiz();
      gozCiz();
      dalgaCiz();
      if (t - adim > 0.15) { adim = t; akisAdim(); }
      if (once - sonGrafik > 1000) { // ölçüm 5 saniyede bir gelir; çubuk ona yumuşakça yaklaşır
        sonGrafik = once;
        if (d) {
          var y = d.sistem, yeni = { cpu: y.cpu, ram: y.ram / Math.max(1, y.ram_top), ag: Math.log(1 + y.ag / 100) / Math.LN10 / 4.5 };
          for (var k in yeni) {
            if (yeni.hasOwnProperty(k)) {
              var g = gecmis[k], sonu = g.length ? g[g.length - 1] : yeni[k];
              g.push(Math.max(0.04, Math.min(0.98, sonu + (yeni[k] - sonu) * 0.5)));
              if (g.length > 200) { g.shift(); }
            }
          }
          grafikCiz();
        }
        basliklar();
      }
      // Cihaz yetişemiyorsa kare hızını düşür (en az saniyede 4)
      yuk += (new Date().getTime() - once - yuk) * 0.1;
      if (yuk > aralik * 0.6 && aralik < 250) { aralik *= 1.3; }
    }
  };
})();
