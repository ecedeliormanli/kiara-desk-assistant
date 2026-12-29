/* Kiara'nın yüzü. e-tab 4 (Android 4.2, Chrome 42) için ES5 ile yazıldı:
   ok fonksiyonu, let/const, class, fetch, Promise yok.

   Modlar: bos, dinliyor, dusunuyor, gosteriyor, mutlu, uyuyor.
   Dokunma: tek dokun = sev (mutlu olur; konuşurken: susturur, dinlerken: sözü bitirir), çift dokun = menü,
   basılı tut = menünün Kiara sayfası (Yaz / Konuş). 10 dk dokunulmazsa uyur.
   Liste ile aynı sayfada yaşar: giriş, canlı bağlantı ve hangisinin göründüğü
   app.js'in işi (window.KIARA); o da yüzü window.YUZ üzerinden yönetir.
   Sunucu POST /api/yuz ile modu değiştirebilir (SSE ile gelir).
   Görünüm (göz rengi/şekli, kirpik, yanak, takılar) kişiye özeldir: /api/me'deki
   "gorunum" alanından okunur, menüdeki "İsim, renk ve süs" ile değiştirilir.
   Takıların çizimi yuz-takilar.js'te. */
(function () {
  'use strict';

  function simdi() { return new Date().getTime(); }
  function rastgele(a, b) { return a + Math.random() * (b - a); }
  function yaklas(a, b, k) { return a + (b - a) * k; }

  var RENK = '#5ce1ff', RGB = '92,225,255'; // göz rengi; ekranın rengi tema.js'te
  function rgba(a) { return 'rgba(' + RGB + ',' + a + ')'; }
  var TAKILAR = window.KiaraTakilar || {};
  var gorunum = {};       // kayıtlı görünüm
  var taslak = null;      // ayar ekranı açıkken denenen görünüm

  function gorunumAl() { return taslak || gorunum; }
  function renkAyarla(hex) {
    RENK = TEMA.gecerli(hex) ? hex : TEMA.renk(); // seçilmediyse ekranla aynı
    var n = parseInt(RENK.slice(1), 16);
    RGB = ((n >> 16) & 255) + ',' + ((n >> 8) & 255) + ',' + (n & 255);
  }
  var UYKU_SURESI = 10 * 60 * 1000, MENU_SURESI = 60 * 1000, PANEL_SURESI = 5 * 60 * 1000;
  var YAZILAR = { bos: '', dinliyor: 'dinliyor...', dusunuyor: 'düşünüyor...', gosteriyor: '', mutlu: '', uyuyor: '' };

  var tuval = $('tuval');
  var c = tuval.getContext('2d');
  var gorunur = false, calisiyor = false; // liste açıkken çizim durur
  var G = 0, Y = 0, oran = 1; // genişlik, yükseklik (CSS piksel)

  var durum = {
    mod: 'bos',
    oncekiMod: 'bos',   // "mutlu" bitince dönülecek mod
    modBitis: 0,        // geçici modlar için bitiş zamanı
    sonDokunma: simdi(),
    ben: null
  };

  /* Göz: o an çizilen değerler (su) ve gitmek istediği değerler (hedef). */
  var goz = {
    su:    { gen: 1, yuk: 1, bakX: 0, bakY: 0, olcek: 1, merkezX: 0.5, merkezY: 0.5, mutlu: 0, parlak: 1 },
    hedef: { gen: 1, yuk: 1, bakX: 0, bakY: 0, olcek: 1, merkezX: 0.5, merkezY: 0.5, mutlu: 0, parlak: 1 },
    kirp: 0,            // 0 açık, 1 kapalı
    kirpBasla: 0,
    sonrakiKirp: simdi() + 2000,
    sonrakiBakis: simdi() + 3000
  };

  /* ---- Boyut ---- */
  function boyutla() {
    G = window.innerWidth;
    Y = window.innerHeight;
    oran = Math.min(window.devicePixelRatio || 1, 2);
    tuval.width = Math.round(G * oran);
    tuval.height = Math.round(Y * oran);
    tuval.style.width = G + 'px';
    tuval.style.height = Y + 'px';
    noronlariKur();
    modHedefleri();
    GOSTERGE.boyutla();
  }
  function boyutDegisti() { if (gorunur) { boyutla(); } }
  window.addEventListener('resize', boyutDegisti);
  window.addEventListener('orientationchange', function () { setTimeout(boyutDegisti, 300); });

  /* ---- Nöronlar (düşünürken) ---- */
  var noron = { dugum: [], darbe: [], gorunurluk: 0, sonDarbe: 0 };

  function noronlariKur() {
    var n = 30, i, j;
    noron.dugum = [];
    noron.darbe = [];
    for (i = 0; i < n; i++) {
      noron.dugum.push({ x: rastgele(0.04, 0.96) * G, y: rastgele(0.05, 0.95) * Y,
        vx: rastgele(-6, 6), vy: rastgele(-6, 6), isik: 0, komsu: [] });
    }
    // her düğümü en yakın 3 komşusuna bağla
    for (i = 0; i < n; i++) {
      var uzak = [];
      for (j = 0; j < n; j++) {
        if (i === j) { continue; }
        var dx = noron.dugum[i].x - noron.dugum[j].x, dy = noron.dugum[i].y - noron.dugum[j].y;
        uzak.push({ j: j, d: dx * dx + dy * dy });
      }
      uzak.sort(function (a, b) { return a.d - b.d; });
      for (j = 0; j < 3; j++) {
        if (noron.dugum[i].komsu.indexOf(uzak[j].j) === -1) { noron.dugum[i].komsu.push(uzak[j].j); }
        if (noron.dugum[uzak[j].j].komsu.indexOf(i) === -1) { noron.dugum[uzak[j].j].komsu.push(i); }
      }
    }
  }

  function darbeAt(a) {
    var d = noron.dugum[a];
    if (!d || noron.darbe.length > 45) { return; }
    var b = d.komsu[Math.floor(Math.random() * d.komsu.length)];
    noron.darbe.push({ a: a, b: b, t: 0, hiz: rastgele(1.2, 2.2) });
  }

  function noronCiz(dt) {
    var hedef = durum.mod === 'dusunuyor' ? 1 : 0;
    noron.gorunurluk = yaklas(noron.gorunurluk, hedef, Math.min(1, dt * 3));
    var g = noron.gorunurluk;
    if (g < 0.01) { return; }
    var i, j, d, k;

    if (hedef && simdi() - noron.sonDarbe > 110) {
      noron.sonDarbe = simdi();
      darbeAt(Math.floor(Math.random() * noron.dugum.length));
    }

    // düğümler yavaşça kayar
    for (i = 0; i < noron.dugum.length; i++) {
      d = noron.dugum[i];
      d.x += d.vx * dt; d.y += d.vy * dt;
      if (d.x < 0 || d.x > G) { d.vx = -d.vx; }
      if (d.y < 0 || d.y > Y) { d.vy = -d.vy; }
      d.isik = Math.max(0, d.isik - dt * 1.5);
    }

    // bağlar
    c.strokeStyle = rgba(0.13 * g);
    c.lineWidth = 1;
    c.beginPath();
    for (i = 0; i < noron.dugum.length; i++) {
      d = noron.dugum[i];
      for (j = 0; j < d.komsu.length; j++) {
        if (d.komsu[j] < i) { continue; }
        k = noron.dugum[d.komsu[j]];
        c.moveTo(d.x, d.y);
        c.lineTo(k.x, k.y);
      }
    }
    c.stroke();

    // darbeler: bağ boyunca giden ışık; varınca o düğüm yanar ve yenisini atar
    var kalan = [];
    c.fillStyle = 'rgba(255,255,255,' + (0.85 * g) + ')';
    for (i = 0; i < noron.darbe.length; i++) {
      var p = noron.darbe[i];
      p.t += dt * p.hiz;
      var a = noron.dugum[p.a], b = noron.dugum[p.b];
      if (p.t >= 1) {
        b.isik = 1;
        if (hedef && Math.random() < 0.65) { darbeAt(p.b); }
        continue;
      }
      kalan.push(p);
      c.beginPath();
      c.arc(yaklas(a.x, b.x, p.t), yaklas(a.y, b.y, p.t), 3, 0, Math.PI * 2);
      c.fill();
    }
    noron.darbe = kalan;

    // düğümler
    for (i = 0; i < noron.dugum.length; i++) {
      d = noron.dugum[i];
      c.fillStyle = rgba((0.25 + 0.75 * d.isik) * g);
      c.beginPath();
      c.arc(d.x, d.y, 2.5 + d.isik * 4, 0, Math.PI * 2);
      c.fill();
    }
  }

  /* ---- Dinlerken halkalar ---- */
  var halkalar = [], sonHalka = 0;
  function halkaCiz(dt, merkezY) {
    if (durum.mod === 'dinliyor' && simdi() - sonHalka > 650) {
      sonHalka = simdi();
      halkalar.push({ r: 0 });
    }
    var kalan = [];
    c.lineWidth = 3;
    for (var i = 0; i < halkalar.length; i++) {
      var h = halkalar[i];
      h.r += dt * Math.min(G, Y) * 0.35;
      var alfa = 0.45 * (1 - h.r / (Math.min(G, Y) * 0.75));
      if (alfa <= 0) { continue; }
      kalan.push(h);
      c.strokeStyle = rgba(alfa);
      c.beginPath();
      c.arc(G / 2, merkezY, Math.min(G, Y) * 0.25 + h.r, 0, Math.PI * 2);
      c.stroke();
    }
    halkalar = kalan;
  }

  /* ---- Uykuda z z z ---- */
  var zler = [], sonZ = 0;
  function zCiz(dt, x, y) {
    if (durum.mod === 'uyuyor' && simdi() - sonZ > 1400) {
      sonZ = simdi();
      zler.push({ t: 0 });
    }
    var kalan = [];
    for (var i = 0; i < zler.length; i++) {
      var z = zler[i];
      z.t += dt / 4;
      if (z.t >= 1) { continue; }
      kalan.push(z);
      c.fillStyle = rgba(0.6 * (1 - z.t));
      c.font = Math.round(20 + 30 * z.t) + 'px Helvetica, Arial, sans-serif';
      c.fillText('z', x + z.t * 60, y - z.t * Y * 0.3);
    }
    zler = kalan;
  }

  /* ---- Gözler ---- */
  function yuvarlakKare(x, y, g, y2, r) {
    r = Math.max(0, Math.min(r, g / 2, y2 / 2));
    c.beginPath();
    c.moveTo(x + r, y);
    c.arcTo(x + g, y, x + g, y + y2, r);
    c.arcTo(x + g, y + y2, x, y + y2, r);
    c.arcTo(x, y + y2, x, y, r);
    c.arcTo(x, y, x + g, y, r);
    c.closePath();
  }

  /* Göz şekli: temel genişlik/yükseklik çarpanları ve köşe yuvarlaklığı. */
  var SEKILLER = {
    yuvarlak: { g: 1, h: 1, kose: 0.3 },
    kare: { g: 1, h: 0.95, kose: 0.1 },
    daire: { g: 1.15, h: 0.9, kose: 1 },
    badem: { g: 1.25, h: 0.62, kose: 1 }
  };

  /* Bir gözün ölçüleri: x, y merkez; g genişlik; h o anki yükseklik (kırpma dahil). */
  function gozOlcu(cx, cy, g, y2, yukCarpan) {
    var sk = SEKILLER[gorunumAl().goz_sekli] || SEKILLER.yuvarlak;
    var gg = g * sk.g, tamH = y2 * sk.h;
    if (gorunumAl().goz_sekli === 'daire') { gg = Math.min(gg, tamH); tamH = gg; }
    tamH *= yukCarpan;
    return { x: cx, y: cy, g: gg, tamH: tamH, h: Math.max(g * 0.06, tamH * (1 - goz.kirp)), kose: sk.kose };
  }

  function gozCiz(e, mutlu) {
    var anaAlfa = c.globalAlpha;
    c.fillStyle = RENK;
    c.strokeStyle = RENK;
    c.shadowColor = RENK;
    c.shadowBlur = 25 * oran;
    if (mutlu < 0.98) {
      c.globalAlpha = anaAlfa * (1 - mutlu);
      yuvarlakKare(e.x - e.g / 2, e.y - e.h / 2, e.g, e.h, Math.min(e.g, e.h) * e.kose);
      c.fill();
    }
    if (mutlu > 0.02) {
      // mutlu göz: kalın bir "^" yayı
      c.globalAlpha = anaAlfa * mutlu;
      c.lineWidth = e.g * 0.26;
      c.lineCap = 'round';
      c.beginPath();
      c.arc(e.x, e.y + e.g * 0.25, e.g * 0.42, Math.PI * 1.15, Math.PI * 1.85);
      c.stroke();
    }
    c.shadowBlur = 0;
    c.globalAlpha = anaAlfa;
  }

  /* Kirpik: her gözün dış üst köşesinde üç kısa çizgi. yon: -1 sol göz, 1 sağ göz. */
  function kirpikCiz(e, yon, mutlu) {
    var anaAlfa = c.globalAlpha;
    c.globalAlpha = anaAlfa * (1 - mutlu);
    c.strokeStyle = RENK;
    c.lineWidth = Math.max(2, e.g * 0.07);
    c.lineCap = 'round';
    var kose = Math.min(1, e.kose * 2); // köşesi yuvarlak gözde kirpik kenarı izlesin
    c.beginPath();
    for (var i = 0; i < 3; i++) {
      var oran2 = 0.3 + i * 0.25, x = e.x + yon * e.g * 0.5 * oran2;
      var y = e.y - e.h / 2 * (1 - kose + kose * Math.sqrt(1 - oran2 * oran2));
      c.moveTo(x, y);
      c.lineTo(x + yon * e.g * 0.12, y - e.g * (0.2 - i * 0.03));
    }
    c.stroke();
    c.globalAlpha = anaAlfa;
  }

  function yanakCiz(e, yon) {
    c.save();
    c.fillStyle = 'rgba(255,105,150,0.5)';
    c.translate(e.x + yon * e.g * 0.3, e.y + e.tamH / 2 + e.g * 0.28);
    c.scale(1, 0.5);
    c.beginPath();
    c.arc(0, 0, e.g * 0.32, 0, Math.PI * 2);
    c.fill();
    c.restore();
  }

  /* Pomodoro'da odaklanmış kaş: neredeyse düz kısa çizgi (eğik olunca kızgın duruyor). */
  var odak = 0;
  function kasCiz(e, yon) {
    var anaAlfa = c.globalAlpha, y = e.y - e.tamH / 2 - e.g * 0.22;
    c.globalAlpha = anaAlfa * odak;
    c.strokeStyle = RENK;
    c.lineWidth = e.g * 0.1;
    c.lineCap = 'round';
    c.beginPath();
    c.moveTo(e.x - yon * e.g * 0.28, y);
    c.lineTo(e.x + yon * e.g * 0.28, y + e.g * 0.03);
    c.stroke();
    c.globalAlpha = anaAlfa;
  }

  function takilariCiz(geo) {
    var t = gorunumAl().takilar || [];
    for (var i = 0; i < t.length; i++) {
      var tk = TAKILAR[t[i].tur];
      if (!tk) { continue; }
      c.save();
      try { tk.ciz(c, geo, t[i].renk || tk.renk); } catch (hata) { /* bozuk takı yüzü bozmasın */ }
      c.restore();
    }
  }

  function boyunTakisiVar() {
    var t = gorunumAl().takilar || [];
    for (var i = 0; i < t.length; i++) { if (TAKILAR[t[i].tur] && TAKILAR[t[i].tur].yuva === 'boyun') { return true; } }
    return false;
  }

  function modHedefleri() {
    var h = goz.hedef;
    var dik = Y > G;
    h.gen = 1; h.yuk = 1; h.olcek = durum.duzenliyor ? 0.7 : 1; h.merkezY = 0.5; h.merkezX = 0.5;
    if (durum.duzenliyor) {
      // süsleme paneli yatayda sağda, dikte altta; yüz boş kalan yere geçer
      if (dik) { h.merkezY = 0.22; } else { h.merkezX = 0.24; }
    }
    h.mutlu = 0; h.parlak = 1;
    if (POMODORO.suruyor() && !durum.duzenliyor && (durum.mod === 'bos' || durum.mod === 'mutlu')) {
      h.merkezY = dik ? 0.36 : 0.32; h.olcek = 0.85; // altına geri sayım sığsın
      if (POMODORO.odakMi()) { h.yuk = 0.62; h.bakX = 0; h.bakY = 0.12; }
    }
    switch (durum.mod) {
    case 'dinliyor':
      h.gen = 1.05; h.yuk = 1.15; h.bakX = 0; h.bakY = 0;
      break;
    case 'dusunuyor':
      h.yuk = 0.75; h.bakX = 0.35; h.bakY = -0.3;
      break;
    case 'gosteriyor':
      h.olcek = 0.5; h.merkezY = 0.2; h.bakX = 0; h.bakY = 0.2;
      if (boyunTakisiVar()) { h.olcek = 0.4; h.merkezY = 0.17; } // papyon kartın arkasında kalmasın
      break;
    case 'mutlu':
      h.mutlu = 1; h.bakX = 0; h.bakY = 0;
      break;
    case 'uyuyor':
      h.yuk = 0.07; h.parlak = 0.35; h.bakX = 0; h.bakY = 0.2;
      break;
    }
  }

  function gozleriGuncelle(dt) {
    var t = simdi();
    // kırpma (uykuda kırpmaz)
    if (durum.mod !== 'uyuyor' && t > goz.sonrakiKirp) {
      goz.kirpBasla = t;
      goz.sonrakiKirp = t + rastgele(2500, 6500);
      if (Math.random() < 0.2) { goz.sonrakiKirp = t + 320; } // bazen çift kırpar
    }
    var k = (t - goz.kirpBasla) / 180;
    goz.kirp = k < 0 || k > 1 ? 0 : Math.sin(k * Math.PI);

    if (durum.mod === 'bos' && POMODORO.odakMi()) { // odaklanmışken etrafa bakmaz, satır okur gibi gidip gelir
      goz.hedef.bakX = 0.16 * Math.sin(t / 1400);
    } else if (durum.mod === 'bos' && !durum.duzenliyor && t > goz.sonrakiBakis) {
      goz.sonrakiBakis = t + rastgele(2500, 7000);
      if (Math.random() < 0.35) { goz.hedef.bakX = 0; goz.hedef.bakY = 0; } else {
        goz.hedef.bakX = rastgele(-0.5, 0.5);
        goz.hedef.bakY = rastgele(-0.25, 0.25);
      }
    }
    var hiz = Math.min(1, dt * 8);
    for (var a in goz.hedef) {
      if (goz.hedef.hasOwnProperty(a)) { goz.su[a] = yaklas(goz.su[a], goz.hedef[a], hiz); }
    }
  }

  /* ---- Çizim döngüsü ---- */
  var sonKare = simdi();
  function kare() {
    if (!gorunur) { calisiyor = false; return; }
    var t = simdi();
    var dt = Math.min(0.1, (t - sonKare) / 1000);
    sonKare = t;

    // geçici mod süresi dolduysa geri dön
    if (durum.modBitis && t > durum.modBitis && !ses.konusuyor) {
      durum.modBitis = 0;
      modDegistir(durum.mod === 'mutlu' ? durum.oncekiMod : 'bos');
    }
    // uzun süre kimse dokunmazsa uyu
    if (durum.mod === 'bos' && !durum.duzenliyor && !GOSTERGE.acikMi() && !CERCEVE.acikMi() && !MUZIK.caliyor() && !POMODORO.suruyor() && t - durum.sonDokunma > UYKU_SURESI) {
      modDegistir('uyuyor');
    }

    // açık unutulan menü yüzü kapatmasın
    if (menuAcikMi() && t - menuZamani > MENU_SURESI) { menuKapat(); }
    if (panel && t - durum.sonDokunma > PANEL_SURESI) { panelKapat(); }

    siradakiKart();

    if (GOSTERGE.acikMi() || CERCEVE.acikMi()) { // yüz yerine LG ekranı ya da fotoğraflar
      // pille çalışan tablet boşuna bitmesin: 10 dakika sonra yüze (oradan uykuya) dön
      if (pilYuzde >= 0 && !pilSarjda && t - durum.sonDokunma > UYKU_SURESI) { GOSTERGE.kapat(); CERCEVE.kapat(); }
      if (GOSTERGE.acikMi() && !menuAcikMi() && !panel) { GOSTERGE.ciz(); }
      istekKare(kare);
      return;
    }

    gozleriGuncelle(dt);

    c.setTransform(oran, 0, 0, oran, 0, 0);
    c.fillStyle = '#000';
    c.fillRect(0, 0, G, Y);

    var s = goz.su;
    var temel = Math.min(G * 0.2, Y * 0.25) * s.olcek; // dik tutulunca da sığsın
    var g = temel * s.gen, y2 = temel * 1.3;
    var cy = Y * s.merkezY + s.bakY * temel;
    var ara = temel * 0.75;
    var cx = G * s.merkezX + s.bakX * temel + (MUZIK.caliyor() ? Math.sin(t / 320) * temel * 0.12 : 0); // müzikte sallanır
    // hafif nefes alma
    cy += Math.sin(t / 900) * temel * 0.03;

    noronCiz(dt);
    halkaCiz(dt, Y * 0.5);

    var gr = gorunumAl();
    var yuk = ses.konusuyor ? s.yuk * (1 + 0.07 * Math.sin(t / 85)) : // konuşurken gözler hafifçe oynar
      s.yuk * (1 + Math.min(0.25, KULAK.seviye() * 2)); // dinlerken duyduğu sesle büyür
    var sol = gozOlcu(cx - ara / 2 - g / 2, cy, g, y2, yuk), sag = gozOlcu(cx + ara / 2 + g / 2, cy, g, y2, yuk);
    var geo = { sol: sol, sag: sag, temel: temel, orta: cx, ust: cy - sol.tamH / 2, mutlu: s.mutlu };

    c.globalAlpha = s.parlak;
    if (gr.yanak) { yanakCiz(sol, -1); yanakCiz(sag, 1); }
    gozCiz(sol, s.mutlu);
    gozCiz(sag, s.mutlu);
    if (gr.kirpik) { kirpikCiz(sol, -1, s.mutlu); kirpikCiz(sag, 1, s.mutlu); }
    odak = yaklas(odak, durum.mod === 'bos' && !durum.duzenliyor && POMODORO.odakMi() ? 1 : 0, Math.min(1, dt * 6));
    if (odak > 0.02) { kasCiz(sol, -1); kasCiz(sag, 1); }
    takilariCiz(geo);
    c.globalAlpha = 1;
    if ((durum.mod === 'bos' || durum.mod === 'mutlu') && !durum.duzenliyor) { POMODORO.ciz(c, G / 2, Y * (Y > G ? 0.55 : 0.6), Math.min(Y * 0.15, G * 0.16), RENK); }
    if (durum.mod === 'gosteriyor') { POMODORO.kucukCiz(c, G - 24, 20, RENK); } // kart açıkken köşede

    zCiz(dt, cx + ara / 2 + g, cy - y2 * s.yuk);

    istekKare(kare);
  }
  var istekKare = window.requestAnimationFrame || window.webkitRequestAnimationFrame ||
    function (f) { return setTimeout(f, 33); };

  /* ---- Modlar ---- */
  var mesaj = null;   // ekrandaki aile mesajı (ev.js)
  var zamanli = null; // ekranda duran zamanlı kart (kart.js)
  var kutlama = null, kartSirasi = []; // ekrandaki doğum günü kartı ve sırasını bekleyen kartlar

  function robotAdi() { return (durum.ben && durum.ben.assistant) || 'Kiara'; }

  function modDegistir(mod, sure) {
    if (mod === 'mutlu' && durum.mod !== 'mutlu') { durum.oncekiMod = durum.mod === 'uyuyor' || durum.mod === 'gosteriyor' ? 'bos' : durum.mod; }
    durum.mod = mod;
    GOSTERGE.mod(mod);
    durum.modBitis = sure ? simdi() + sure * 1000 : 0;
    if (mod === 'mutlu' && !sure) { durum.modBitis = simdi() + 2000; }
    if (mod !== 'gosteriyor') { kartiKapat(true); }
    if (mod === 'dinliyor' || mod === 'dusunuyor') { CERCEVE.kapat(); } // gözler görünsün
    // konuşurken ne duyduğu görünsün: yanlış duyduysa kişi anlasın
    $('yazi').innerHTML = konus.duyulan && (mod === 'dusunuyor' || mod === 'gosteriyor') ? '<b>' + kacis('"' + konus.duyulan + '"') + '</b>' :
      YAZILAR[mod] ? kacis(robotAdi()) + ' ' + DIL.T(YAZILAR[mod]) : ''; // "Robin dinliyor..."
    modHedefleri();
  }

  // dugme: { yazi, is } verilirse kartın altında düğme çıkar
  // foto: kartın yanında görünecek fotoğrafın adresi
  function kartGoster(baslik, satirlar, sure, dugme, foto) {
    var html = '';
    for (var i = 0; i < satirlar.length; i++) { html += '<li>' + kacis(satirlar[i]) + '</li>'; }
    $('kart-baslik').innerHTML = kacis(baslik || '');
    $('kart-satirlar').innerHTML = html;
    $('kart-dugme').className = dugme ? '' : 'gizli';
    $('kart-dugme').innerHTML = dugme ? kacis(dugme.yazi) : '';
    $('kart-dugme').onclick = dugme ? dugme.is : null;
    $('kart').className = foto ? 'fotolu' : '';
    $('kart-foto').className = foto ? '' : 'gizli';
    if (foto) { $('kart-foto').src = foto; }
    kutlama = zamanli = mesaj = null;
    kartiSigdir();
    modDegistir('gosteriyor', sure || 0);
  }

  // Yazının hepsi görünsün: sığmıyorsa küçülür, yine sığmıyorsa parmakla kayar.
  function kartKayarMi() { return $('kart').scrollHeight > $('kart').clientHeight + 1; }
  function kartiSigdir() {
    $('kart').scrollTop = 0;
    if (kartKayarMi()) { $('kart').className += ' sik'; }
  }

  function kartiKapat(modaDokunma) {
    kutlama = zamanli = mesaj = null;
    $('kart').className = 'gizli';
    if (!modaDokunma && durum.mod === 'gosteriyor') { modDegistir('bos'); }
  }

  /* ---- Ses ----
     Cevabı Audio öğesi çalar, o olmazsa Web Audio. Eski Android sayfaya bir kere dokunulmadan ses
     çıkarmaz; ilk dokunuş sesi açar, bekleyen cevap varsa o zaman söylenir.
     Ses kapalıyken ya da açılmamışken hiç istenmez, böylece harf harcanmaz. */
  var ses = { ctx: null, kaynak: null, sira: 0, bekleyen: null, bekleyenZaman: 0, konusuyor: false };

  function sesKapaliMi() {
    try { return window.localStorage.getItem('kiara-ses') === 'kapali'; } catch (e) { return false; }
  }
  function sesAyarla(kapali) {
    try { window.localStorage.setItem('kiara-ses', kapali ? 'kapali' : 'acik'); } catch (e) { /* gizli mod */ }
    if (kapali) { sesDur(); }
  }
  // Kiara tabletten konuşur; bilgisayar ve telefonda sadece yüz açıkken.
  function sesliMi() { return gorunur || KIARA.tablet; }
  function sesHazirMi() {
    return !!ses.ctx && (ses.ctx.state === undefined || ses.ctx.state === 'running');
  }
  /* Dokunuşun içinden çağrılır: ses çıkışını açar. */
  function sesAc() {
    var AC = window.AudioContext || window.webkitAudioContext;
    if (!AC || !sesliMi()) { return; }
    if (!ses.ctx) { ses.ctx = new AC(); }
    if (sesHazirMi() && ses.acildi) { return; }
    var k = ses.ctx.createBufferSource();
    k.buffer = ses.ctx.createBuffer(1, 1, 22050);
    k.connect(ses.ctx.destination);
    k.start(0);
    if (ses.ctx.resume) { ses.ctx.resume(); }
    if (!ses.oge && window.Audio) { // dokunuşla bir kez çalan öğe sonra kendiliğinden de çalar
      ses.oge = new Audio('data:audio/wav;base64,UklGRiYAAABXQVZFZm10IBAAAAABAAEAwF0AAIC7AAACABAAZGF0YQIAAAAAAA==');
      var soz = ses.oge.play();
      if (soz && soz['catch']) { soz['catch'](function () { /* olmazsa Web Audio çalar */ }); }
    }
    ses.acildi = true;
    setTimeout(function () {
      var adres = ses.bekleyen;
      ses.bekleyen = null;
      if (adres && sesHazirMi() && simdi() - ses.bekleyenZaman < 60000) { soyle(adres); }
    }, 150);
  }
  function sesDur() {
    ses.sira++;
    ses.yukleniyor = false;
    ses.bekleyen = null;
    ses.konusuyor = false;
    MUZIK.kis(false);
    clearTimeout(ses.bekci);
    if (ses.oge) { ses.oge.onplaying = ses.oge.onended = ses.oge.onerror = null; try { ses.oge.pause(); } catch (e) { /* çalmıyordu */ } }
    if (ses.kaynak) { try { ses.kaynak.stop(0); } catch (e) { /* zaten bitti */ } ses.kaynak = null; }
  }
  function soyle(adres, hata) {
    if (sesKapaliMi() && adres !== ZIL || !sesliMi()) { zil = 0; return; }
    if (adres !== ZIL) { zil = 0; } // Kiara konuşacaksa zil susar
    if (!(window.AudioContext || window.webkitAudioContext)) { zil = 0; return; } // iPad 1: sadece listedeki "Dinle"
    sesDur();
    ses.adres = adres;
    konusSesGeldi();
    if (!ses.acildi || !sesHazirMi()) {
      ses.bekleyen = adres;
      ses.bekleyenZaman = simdi();
      $('yazi').innerHTML = DIL.T('sesimi duymak için bana dokun');
      return;
    }
    ses.yukleniyor = true;
    if (ses.oge) { ogeyleSoyle(adres, hata); } else { webAudioSoyle(adres, hata); }
  }
  function sozBasladi() {
    clearTimeout(ses.bekci);
    ses.yukleniyor = false;
    ses.konusuyor = true;
    MUZIK.kis(true);
    durum.sonDokunma = simdi();
  }
  function sozBitti(sira) {
    if (sira !== ses.sira) { return; }
    clearTimeout(ses.bekci);
    ses.konusuyor = false;
    ses.kaynak = null;
    MUZIK.kis(false);
    if (durum.modBitis) { durum.modBitis = Math.max(durum.modBitis, simdi() + 3000); } // kart sözden sonra biraz daha dursun
    zilTekrar();
  }
  /* Asıl yol. Chrome 42, mikrofon açılınca Web Audio çıkışını susturabiliyor ve
     mikrofon kapansa da susuk bırakıyor (AudioManagerAndroid.nativeSetMute).
     Audio öğesi Android'in kendi çalarıyla çalar, bundan etkilenmez. */
  function ogeyleSoyle(adres, hata) {
    var sira = ses.sira, o = ses.oge, dustu = false;
    function olmadi() { // öğe çalamadı: Web Audio dene, hata yazısını da o verir
      if (dustu || sira !== ses.sira) { return; }
      dustu = true;
      clearTimeout(ses.bekci);
      o.onplaying = o.onended = o.onerror = null;
      ses.konusuyor = false;
      ses.yukleniyor = true;
      webAudioSoyle(adres, hata);
    }
    o.onplaying = function () {
      if (sira !== ses.sira) { return; }
      sozBasladi();
      // "bitti" haberi gelmezse takılı kalmasın
      ses.bekci = setTimeout(function () { sozBitti(sira); }, isFinite(o.duration) && o.duration > 0 ? o.duration * 1000 + 4000 : 60000);
    };
    o.onended = function () { sozBitti(sira); };
    o.onerror = olmadi;
    ses.bekci = setTimeout(olmadi, 45000);
    o.src = adres;
    var soz = o.play();
    if (soz && soz['catch']) { soz['catch'](olmadi); }
  }
  function webAudioSoyle(adres, hata) {
    var sira = ses.sira, x = new XMLHttpRequest();
    function olmadi(neden) {
      if (sira !== ses.sira) { return; }
      ses.yukleniyor = false;
      if (hata) { hata(neden); }
    }
    x.open('GET', adres, true);
    x.responseType = 'arraybuffer';
    x.onload = function () {
      if (sira !== ses.sira) { return; } // bu arada susturuldu ya da yeni cevap geldi
      if (x.status !== 200) { olmadi((DIL.en() ? 'server said ' : 'sunucu ') + x.status + (DIL.en() ? '' : ' dedi')); return; }
      ses.ctx.decodeAudioData(x.response, function (veri) {
        if (sira !== ses.sira) { return; }
        var k = ses.ctx.createBufferSource();
        k.buffer = veri;
        k.connect(ses.ctx.destination);
        k.onended = function () { sozBitti(sira); };
        k.start(0);
        ses.kaynak = k;
        sozBasladi();
      }, function () { olmadi(DIL.T('tablet bu sesi çözemedi')); });
    };
    x.onerror = function () { olmadi(DIL.T('bağlantı yok')); };
    x.send();
  }
  function sesDene() {
    sesAyarla(false);
    kartGoster(DIL.T('Ses denemesi'), [DIL.en() ? 'Leda should be speaking now.' : 'Şimdi Leda konuşuyor olmalı.'], 15);
    soyle('/api/ses/deneme', function (neden) { kartGoster(DIL.T('Ses denemesi'), [(DIL.en() ? 'Didn\'t work: ' : 'Olmadı: ') + neden], 30); });
  }

  /* ---- Konuş ----
     Menüden başlar: dinler, duyduğunu yazıya çevirtir, yazılmış mesaj gibi sorar,
     cevabı söyler ve yine dinler. Ses gelmezse ya da "tamam" denirse biter.
     hal: '' (kapalı), 'aciliyor', 'dinliyor', 'dusunuyor', 'cevap'.
     sira: her adımda artar; geç gelen eski cevaplar böylece yok sayılır. */
  var konus = { hal: '', sira: 0, onay: null, bosluk: 0, duyulan: '', bekleyen: null };
  var VEDA = /^(tamam|tamamdır|tamam kiara|bu kadar|kapat|dur|yeter|görüşürüz|hoşça kal|sağ ol|sağol|teşekkürler|teşekkür ederim|tamam teşekkürler|tamam sağ ol|ok|okay|stop|bye|goodbye|thanks|thank you|ok thanks|okay thanks|that's all|that's it)$/;
  // Silme onayı için cümlenin tamamı bu olmalı; "evet ama..." gibi sözler silmez.
  var EVET = /^(evet|evet sil|evet lütfen|sil|yes|yes please|yes delete it|delete it|yeah|yep)$/;
  var HAYIR = /^(hayır|hayır silme|silme|vazgeç|vazgeçtim|no|no thanks|nope|don't|don't delete it|cancel)$/;

  function sade(yazi) {
    return yazi.replace(/İ/g, 'i').toLowerCase().replace(/’/g, "'").replace(/[.,!?…]/g, '').replace(/\s+/g, ' ').replace(/^ | $/g, '');
  }

  function mikrofonYok() {
    kartGoster(DIL.T('Burada duyamıyorum'), [DIL.T('Bu tarayıcı mikrofonu açmıyor.'), DIL.T('Android tabletten konuş ya da bana yaz.')], 15);
  }
  function mikrofonHatasi(ad) {
    var izin = /denied|notallowed|security/i.test(ad), bulunmadi = /notfound/i.test(ad);
    kartGoster(DIL.T('Mikrofon açılmadı'), [izin ? DIL.T('İzin verilmedi. Tekrar bas ve "İzin ver" de.') :
      bulunmadi ? DIL.T('Mikrofon bulunamadı.') : ad], 20);
  }

  /* Dokunuşun içinden çağrılır. */
  function konusHazirla(tamam) {
    if (!durum.ben) { return; }
    konusBitir();
    if (!KULAK.varMi()) { mikrofonYok(); return; }
    sesDur();
    sesAc();
    konus.hal = 'aciliyor';
    konus.onay = null;
    konus.bosluk = 0;
    var sira = ++konus.sira;
    $('yazi').innerHTML = DIL.T('mikrofon için izin ver');
    KULAK.ac(function () {
      if (sira !== konus.sira) { if (!konus.hal) { KULAK.dinlen(); } return; } // bu arada vazgeçildi
      tamam();
    }, function (neden) {
      if (sira !== konus.sira) { return; }
      konusBitir();
      mikrofonHatasi(neden);
    });
  }
  function konusBasla() { konusHazirla(konusDinle); }

  function konusBitir(mod) {
    if (!konus.hal) { return; }
    konus.hal = '';
    konus.duyulan = '';
    konus.sira++;
    konus.onay = null;
    clearTimeout(konus.bekleyen);
    KULAK.dinlen();
    MUZIK.kis(false);
    if (mod) { modDegistir(mod); } else if (durum.mod === 'dinliyor' || durum.mod === 'dusunuyor') { modDegistir('bos'); }
    if (durum.mod === 'bos') { $('yazi').innerHTML = ''; }
  }

  // Ekran kapandı ya da başka uygulamaya geçildi: mikrofon arkada açık kalmasın.
  document.addEventListener('visibilitychange', function () {
    if (document.hidden) { konusBitir(); KULAK.kapat(); }
  }, false);

  function konusDinle() {
    sesDur();
    konus.hal = 'dinliyor';
    konus.duyulan = '';
    var sira = ++konus.sira;
    durum.sonDokunma = simdi();
    MUZIK.kis(true);
    modDegistir('dinliyor');
    try {
      KULAK.kaydet(ses.ctx, 0, function (k) {
        if (sira !== konus.sira) { return; }
        durum.sonDokunma = simdi();
        if (!k.konustu) {
          konusBitir('bos');
          if (!k.enYuksek) { kartGoster(DIL.T('Hiç ses gelmedi'), [DIL.T('Mikrofon açıldı ama ses gelmedi.')], 15); }
          return;
        }
        konusYolla(KULAK.paketle(k));
      });
    } catch (e) { konusBitir('bos'); mikrofonHatasi(String(e && e.message || e)); }
  }

  function konusYolla(kayit) {
    konus.hal = 'dusunuyor';
    var sira = ++konus.sira, x = new XMLHttpRequest();
    modDegistir('dusunuyor');
    x.open('POST', '/api/dinle', true);
    x.setRequestHeader('Content-Type', 'application/octet-stream');
    // Yavaş Wi-Fi'da donmuş gibi durmasın, sonsuza kadar da beklemesin.
    x.upload.onprogress = function (e) {
      if (sira === konus.sira && e.total && e.loaded < e.total) { $('yazi').innerHTML = DIL.T('sesin gidiyor') + ' %' + Math.round(e.loaded / e.total * 100); }
    };
    x.upload.onload = function () { if (sira === konus.sira) { modDegistir('dusunuyor'); } };
    x.timeout = 60000;
    x.ontimeout = function () { if (sira === konus.sira) { konusHata(DIL.T('Wi-Fi çok yavaş, sesin bana ulaşmadı')); } };
    x.onload = function () {
      if (sira !== konus.sira) { return; }
      var c = null;
      try { c = JSON.parse(x.responseText); } catch (e) { c = null; }
      if (x.status !== 200 || !c) { konusHata(DIL.T((c && c.error) || 'Bağlantı sorunu')); return; }
      konusDuydu(c.duydum || '');
    };
    x.onerror = function () { if (sira === konus.sira) { konusHata(DIL.T('Bağlantı sorunu')); } };
    x.send(kayit);
  }
  function konusHata(neden) {
    konusBitir('bos');
    kartGoster(DIL.T('Olmadı'), [neden], 10);
  }

  function konusDuydu(yazi) {
    var s = sade(yazi), sira = konus.sira;
    if (!s) { // gürültüydü: bir kez daha dinle, yine olmazsa bırak
      if (konus.bosluk++) { konusBitir('bos'); } else { konusDinle(); }
      return;
    }
    konus.bosluk = 0;
    konus.duyulan = yazi;
    modDegistir('dusunuyor');
    function geldi(cvp) {
      if (sira !== konus.sira) { return; }
      konus.onay = cvp.onay || null;
      konus.hal = 'cevap';
      // Kartı da sesi de sunucu canlı bağlantıdan yollar; gelmediyse kendimiz yaparız.
      konus.bekleyen = setTimeout(function () {
        if (sira !== konus.sira) { return; }
        if (durum.mod !== 'gosteriyor' && durum.mod !== 'mutlu') { kartGoster(robotAdi(), cvp.cevap.split('\n'), 60); }
        if (cvp.ses && cvp.ses !== ses.adres) { soyle(cvp.ses); }
        // Sesi yoksa okunacak kadar bekle.
        konusCevabiBekle(cvp.ses && !sesKapaliMi() ? 0 : simdi() + Math.min(12000, 3000 + cvp.cevap.length * 60));
      }, 700);
    }
    function olmadi(neden) { if (sira === konus.sira) { konusHata(neden); } }
    var onay = konus.onay;
    konus.onay = null;
    if (onay && (EVET.test(s) || HAYIR.test(s))) {
      istek('POST', '/api/kiara/onay', { id: onay.id, evet: EVET.test(s) }, geldi, olmadi);
    } else if (VEDA.test(s)) {
      konusBitir('mutlu');
    } else {
      istek('POST', '/api/kiara', { mesaj: yazi.replace(/\.$/, '') }, geldi, olmadi);
    }
  }

  /* Kiara susunca (ya da yazı okununca) yeniden dinler. */
  function konusCevabiBekle(okumaBitis) {
    var sira = konus.sira;
    clearTimeout(konus.bekleyen);
    (function bak() {
      if (sira !== konus.sira) { return; }
      durum.sonDokunma = simdi();
      if (ses.yukleniyor || ses.konusuyor || simdi() < okumaBitis) { konus.bekleyen = setTimeout(bak, 200); return; }
      konus.bekleyen = setTimeout(function () { if (sira === konus.sira) { konusDinle(); } }, 300); // hoparlörün son sesi kayda girmesin
    })();
  }

  /* Dinlerken Kiara'nın kendi sesi başlarsa (ör. zamanlayıcı çaldı) kendini
     dinlemesin; söyleyip bitirince yine dinler. */
  function konusSesGeldi() {
    if (konus.hal !== 'dinliyor') { return; }
    KULAK.birak();
    konus.hal = 'cevap';
    konus.sira++;
    konus.bekleyen = setTimeout(function () { konusCevabiBekle(0); }, 50);
  }

  function konusDokunuldu() {
    if (konus.hal === 'dinliyor') { KULAK.bitir(); return; } // söz bitti (konuşulmadıysa sohbet biter)
    if (konus.hal === 'cevap') { sesDur(); konusDinle(); return; } // lafını kes
    konusBitir('bos');
  }

  // Kart bir sayfanın haberiyse (GitHub) altındaki düğme o sayfayı açar.
  function panelDugmesi(k) {
    if (!k.panel || !PANELLER.hasOwnProperty(k.panel)) { return null; }
    return { yazi: DIL.T('Hepsini gör'), is: function () { kartiKapat(); panelAc(k.panel); } };
  }

  /* Sunucudan ya da menüden gelen komut. */
  function komut(k) {
    // başka birine gönderilen komut (ör. Cem'in Kiara'ya sorusu) bu yüzde görünmesin
    if (k.kime && (!durum.ben || k.kime !== durum.ben.id)) { return; }
    if (k.mod === 'gosteriyor') {
      if (k.kutlama || kutlama && !k.alarm) { kartSirasi.push(k); return; } // kutlama kimsenin sözünü kesmez, dokunulana kadar da durur
      if (kutlama) { kartSirasi.unshift(kutlama); } // alarm bekleyemez; kutlama ondan sonra geri gelir
      kartGoster(k.baslik, k.satirlar || [], k.sure, panelDugmesi(k));
    } else if (YAZILAR.hasOwnProperty(k.mod)) {
      modDegistir(k.mod, k.sure);
    }
  }

  // Zamanlı kart saatlerce durabilir: ekranda o varken Kiara boşta sayılır, her kart onun önüne geçer.
  function bostaMi() { return durum.mod === 'bos' || durum.mod === 'uyuyor' || !!zamanli; }

  // Kart yüzde görünemiyor: liste, menü ya da bir panel açık.
  function yuzKapaliMi() { return !gorunur || !!panel || menuAcikMi() || !!durum.duzenliyor; }

  function siradakiKart() {
    if (yuzKapaliMi() || konus.hal || !bostaMi()) { return; }
    if (EV.mesaj() && (!zil || !ses.acildi)) { mesajKarti(EV.mesaj()); return; }
    if (!kartSirasi.length) { zamanliKart(); return; }
    var k = kartSirasi.shift();
    durum.sonDokunma = simdi();
    kartGoster(k.baslik, k.satirlar || [], k.sure, panelDugmesi(k), k.foto);
    if (k.kutlama) { kutlama = k; }
    if (k.ses) { soyle(k.ses); }
  }

  /* Sabah ilk dokunuşta günün özeti. Sabah mı, bugün gösterildi mi: netbook bilir. */
  var ozetSorulan = 0;
  function sabahSor() {
    if (!durum.ben || !gorunur || simdi() - ozetSorulan < 10 * 60 * 1000) { return; }
    ozetSorulan = simdi();
    var kisi = durum.ben.id;
    istek('POST', '/api/ozet/sabah', null, function (k) {
      if (k && durum.ben && durum.ben.id === kisi) { kartSirasi.push(k); } // menü ya da başka kart açıksa bekler
    }, function () { ozetSorulan = 0; });
  }

  // Aile mesajı dokunulana kadar durur. Araya başka kart girerse görülmemiş sayılır, sonra geri gelir.
  function mesajKarti(m) {
    durum.sonDokunma = simdi();
    kartGoster(m.kimden_ad, [m.yazi], 0, { yazi: DIL.T('Tamam'), is: function () { EV.goruldu(m); sus(); modDegistir('mutlu'); } });
    $('kart').className = 'mesaj';
    kartiSigdir();
    mesaj = m;
    EV.soyle(m);
  }

  // Vakti gelen kartı gözlerin altına koyar, bitince kaldırır.
  function zamanliKart() {
    var k = GOSTERGE.acikMi() || CERCEVE.acikMi() ? null : KARTLAR.simdi();
    if (k === zamanli) { return; }
    if (!k) { kartiKapat(); return; }
    durum.sonDokunma = simdi();
    kartGoster(k.baslik, k.satirlar, 0);
    zamanli = k;
  }

  /* Kart alarmı: zil, dokunulana kadar (en çok 12 kez, 40 saniye) çalar. İlk dokunuş sadece susturur.
     Ses netbook'tan gelir, Google'a gitmez; "Sesi kapat" alarmı susturmaz.
     soz: zil bitince okunacak ses; dokununcaDa: dokunup susturunca da okunsun (sabah özeti). */
  var ZIL = '/api/kartlar/zil', zil = 0, zilSustu = 0, zilSozu = null;
  function zilCal(kac, soz, dokununcaDa) {
    konusBitir('bos');
    zil = kac;
    soyle(ZIL);
    zilSozu = soz && zil ? { adres: soz, dokununcaDa: !!dokununcaDa } : null;
  }
  function zilSozunuSoyle() {
    var z = zilSozu;
    zilSozu = null;
    if (z) { soyle(z.adres); }
  }
  function zilSustur() {
    zil = 0;
    sesDur();
    zilSustu = simdi();
    if (zilSozu && zilSozu.dokununcaDa) { zilSozunuSoyle(); }
    zilSozu = null;
  }
  function sus() { zil = 0; zilSozu = null; sesDur(); }
  function zilTekrar() {
    if (!zil) { return; }
    if (!--zil) { zilSozunuSoyle(); return; }
    setTimeout(function () { if (zil && ses.adres === ZIL && !ses.konusuyor) { soyle(ZIL); } }, 800);
  }

  /* ---- Sunucu ---- */
  function istek(yontem, yol, veri, tamam, hata) { KIARA.istek(yontem, yol, veri, tamam, hata); }

  // Hazır soru (hava, notlar, zamanlayıcı...): Claude'a gitmez, cevabı kart olarak çıkar.
  function aracaSor(yazi) {
    if (!durum.ben) { return; }
    modDegistir('dusunuyor');
    istek('POST', '/api/kiara', { mesaj: yazi }, function (cvp) {
      // kartı sunucu canlı bağlantıdan yollar; gelmediyse cevabı kendimiz gösteririz
      setTimeout(function () {
        if (durum.mod === 'dusunuyor') { kartGoster(robotAdi(), cvp.cevap.split('\n'), 20); }
      }, 700);
    }, function (neden) { kartGoster(DIL.T('Olmadı'), [neden], 10); });
  }

  /* app.js çağırır: giren kişi (ya da çıkışta null). */
  function giy(g) {
    gorunum = g || {};
    if (!taslak) { renkAyarla(gorunum.goz_rengi); }
  }
  function benGeldi(ben) {
    if (!ben || !durum.ben || ben.id !== durum.ben.id) { // öncekinin kartı, sesi, süsleme taslağı kalmasın
      konusBitir();
      sesDur();
      if (durum.duzenliyor) { ayariKapat(); }
      menuKapat();
      panelKapat();
      MUZIK.durdur();
      HESAP.unut();
      MAIL.unut();
      GITHUB.unut();
      TAKVIM.unut();
      NOTLAR.unut();
      KARTLAR.unut();
      EV.unut();
      zil = 0;
      ALBUM.unut();
      CERCEVE.unut();
      kartSirasi = [];
      ozetSorulan = 0;
      GOSTERGE.kapat();
      GOSTERGE.unut();
      modDegistir('bos');
    }
    durum.ben = ben;
    giy(ben && ben.gorunum);
    POMODORO.kisi(ben ? ben.id : 0);
    if (ben) { KARTLAR.tazele(); EV.ben(ben); GITHUB.say(); }
  }
  POMODORO.izle(modHedefleri);

  /* app.js canlı bağlantıdan gelen her olayı buraya da verir. */
  function olay(d) {
    GOSTERGE.tazele();
    if (d.kind === 'yuz') { komut(d); return; }
    if (d.kind === 'pomodoro') {
      if (durum.ben && d.kime === durum.ben.id) {
        if (d.pomodoro && durum.mod === 'uyuyor') { modDegistir('bos'); }
        POMODORO.kur(d.pomodoro);
      }
      return;
    }
    if (d.kind === 'zil') { // zamanlayıcı, hatırlatma, pomodoro: kısa zil, sonra söz
      if (!durum.ben || d.kime !== durum.ben.id) { return; }
      if (konus.hal) { if (d.ses) { soyle(d.ses); } } else { zilCal(d.kac, d.ses); }
      return;
    }
    if (d.kind === 'kart') {
      if (!durum.ben || d.kime !== durum.ben.id) { return; }
      KARTLAR.tazele();
      if (d.cal) {
        if (!durum.duzenliyor) { panelKapat(); menuKapat(); GOSTERGE.kapat(); CERCEVE.kapat(); }
        setTimeout(function () { if (durum.ben && durum.ben.id === d.kime) { zilCal(12, d.ses, true); } }, 700); // önce kart görünsün
      } else if (d.ses) {
        soyle(d.ses);
      }
      return;
    }
    if (d.kind === 'aile_mesaji') {
      if (durum.ben && d.kime === durum.ben.id) { EV.tazele(); }
      return;
    }
    if (d.kind === 'ses') {
      if (durum.ben && d.kime === durum.ben.id && d.adres !== ses.adres) { soyle(d.adres); }
      return;
    }
    // biri görev ekledi ya da bitirdi: Kiara sevinsin, kısa bir kart göstersin
    if (d.kind === 'gorev_eklendi' || d.kind === 'gorev_bitti') {
      if (bostaMi()) {
        durum.sonDokunma = simdi();
        if (d.kind === 'gorev_bitti') { modDegistir('mutlu'); } else { kartGoster(DIL.T('Yeni'), [DIL.en() ? d.detail_en : d.detail], 8); }
      }
    }
  }

  /* ---- Pil (Chrome 38+): %20 altı "şarja takın", %80 üstü "çıkarabilirsiniz" ----
     Uyarı kartı kapatılsa ya da başka bir kart üstüne gelse bile, şarj azken
     5 dakikada bir yeniden gösterilir. */
  var pilYuzde = -1, pilSarjda = false;
  function pilIzle() {
    if (!navigator.getBattery) { return; }
    navigator.getBattery().then(function (pil) {
      var dolduUyarisi = false, dolmaktaydi = false, sonAzUyari = 0;
      function bak() {
        var yuzde = Math.round(pil.level * 100);
        pilYuzde = yuzde;
        pilSarjda = pil.charging;
        if (pil.charging && yuzde < 80) { dolmaktaydi = true; }
        if (yuzde < 20 && !pil.charging) {
          if (simdi() - sonAzUyari > 5 * 60 * 1000 && (durum.mod !== 'gosteriyor' || zamanli)) {
            sonAzUyari = simdi();
            durum.sonDokunma = simdi(); // uyuyorsa uyansın
            kartGoster(DIL.T('Pil düzeyi düşük'), [DIL.T('Pil düzeyi') + ' %' + yuzde + '. ' + DIL.T('Lütfen tableti şarja takın.')], 0);
          }
        } else if (pil.charging && sonAzUyari) {
          sonAzUyari = 0;
          if ($('kart-baslik').innerHTML === DIL.T('Pil düzeyi düşük')) { kartiKapat(); }
          modDegistir('mutlu');
        }
        if (!pil.charging) { dolduUyarisi = false; }
        // "Yeterli" sadece şarj olurken %80'i geçtiğini gördüysek (açılışta zaten doluysa söylemez)
        if (yuzde >= 80 && pil.charging && dolmaktaydi && !dolduUyarisi) {
          dolduUyarisi = true;
          dolmaktaydi = false;
          kartGoster(DIL.T('Pil düzeyi yeterli'), [DIL.T('Pil düzeyi') + ' %' + yuzde + '. ' + DIL.T('Tableti şarjdan çıkarabilirsiniz.')], 60);
        }
      }
      pil.addEventListener('levelchange', bak);
      pil.addEventListener('chargingchange', bak);
      setInterval(bak, 60 * 1000);
      bak();
      setTimeout(function () { sureliPil(pil); }, 3000); // app.js de yüklenmiş olsun
    }, function () { /* pil bilgisi yok: uyarı da yok */ });
  }

  /* e-tab (Android 4) pilini okutmuyor: Chrome fişte olmasa da hep "%100, şarjda" der.
     Orada süreye göre hatırlatır: SARJ_ARASI takısız, SARJ_ARASI takılı. Düğmeye basılana
     kadar 5 dakikada bir yeniden sorar. Pil bir kez bile gerçek değer verirse susar. */
  var SARJ_ARASI = 2 * 60 * 60 * 1000;
  function sureliPil(pil) {
    if (!KIARA.tablet || !/Android 4/.test(navigator.userAgent)) { return; }
    var d = null, sonSoru = 0;
    try { d = JSON.parse(window.localStorage.getItem('kiara-sarj')); } catch (e) { d = null; }
    function yaz(takili) {
      d = { takili: takili, zaman: simdi() };
      try { window.localStorage.setItem('kiara-sarj', JSON.stringify(d)); } catch (e) { /* gizli mod */ }
    }
    if (!d || !d.zaman || d.zaman > simdi()) { yaz(false); }
    var saat = setInterval(function () {
      if (pil.level < 1 || !pil.charging) { clearInterval(saat); return; }
      if (simdi() - d.zaman < SARJ_ARASI || simdi() - sonSoru < 5 * 60 * 1000) { return; }
      if (!gorunur || panel || menuAcikMi() || durum.duzenliyor || konus.hal || !bostaMi()) { return; }
      sonSoru = durum.sonDokunma = simdi();
      var takili = d.takili;
      kartGoster(DIL.T(takili ? 'Şarj süresi doldu' : 'Pil düzeyini kontrol edin'), [DIL.T(takili ? 'Tableti şarjdan çıkarabilirsiniz.' : 'Lütfen tableti şarja takın.')], 0,
        { yazi: DIL.T(takili ? 'Şarjdan çıkarıldı' : 'Şarja takıldı'), is: function () { yaz(!takili); sonSoru = 0; modDegistir('mutlu'); } });
    }, 10 * 1000);
  }

  /* ---- Dokunma ---- */
  var basmaZamani = 0, basiliZamanlayici = null, tekZamanlayici = null, sonTek = 0, menuAcildi = false, menuZamani = 0;

  function menuAcikMi() { return $('menu').className.indexOf('gizli') === -1; }
  function menuKapat() { $('menu').className = 'gizli'; }
  // Tam ekran panel, PANELLER'den biri. Listeden açıldıysa kapanınca listeye döner.
  var PANELLER = { hesap: HESAP, muzik: MUZIK, mail: MAIL, github: GITHUB, takvim: TAKVIM, notlar: NOTLAR, kartlar: KARTLAR, ev: EV, album: ALBUM };
  var panel = null, panelListeden = false;
  function panelAc(ad, listeden) {
    if (!durum.ben) { return; }
    konusBitir();
    if (panel) { $(panel).className = 'panel gizli'; }
    panel = ad;
    panelListeden = !!listeden;
    durum.sonDokunma = simdi();
    $(ad).className = 'panel';
    PANELLER[ad].ac();
  }
  function panelKapat() {
    if (!panel) { return; }
    $(panel).className = 'panel gizli';
    panel = null;
  }
  function sayfaAc(id) {
    var s = $('menu').querySelectorAll('.sayfa');
    for (var i = 0; i < s.length; i++) { s[i].className = 'sayfa' + (s[i].id === id ? '' : ' gizli'); }
    menuZamani = simdi();
  }
  function menuAc(sayfa) {
    if (!durum.ben) { return; }
    var ad = robotAdi();
    menuZamani = simdi();
    konusBitir();
    if (durum.mod === 'uyuyor') { modDegistir('bos'); }
    $('menu-ad').innerHTML = kacis(ad);
    $('kiara-kutu').innerHTML = kacis(ad);
    $('dil-dugme').innerHTML = DIL.oteki();
    MAIL.say();
    GITHUB.say();
    $('ses-kutu').innerHTML = DIL.T(sesKapaliMi() ? 'Sesi aç' : 'Sesi kapat');
    sayfaAc(sayfa);
    $('menu').className = '';
  }

  function icinde(el, id) {
    while (el) { if (el.id === id) { return true; } el = el.parentNode; }
    return false;
  }

  function basildi(e) {
    if (zil && ses.acildi) { zilSustur(); }
    if (simdi() - zilSustu < 700) { basmaZamani = 0; return; } // aynı dokunuşun fare olayı da kartı kapatmasın
    if (panel) { durum.sonDokunma = simdi(); return; }
    if (menuAcikMi() || durum.duzenliyor || icinde(e.target, 'kart-dugme') || icinde(e.target, 'cerceve-album')) { return; }
    basmaZamani = simdi();
    menuAcildi = false;
    basiliZamanlayici = setTimeout(function () {
      menuAcildi = true;
      menuAc('sayfa-kiara');
    }, 800);
  }

  function birakildi(e) {
    if (basiliZamanlayici) { clearTimeout(basiliZamanlayici); basiliZamanlayici = null; }
    if (!basmaZamani) { return; }
    if (menuAcildi) { basmaZamani = 0; if (e && e.cancelable) { e.preventDefault(); } return; }
    basmaZamani = 0;
    if (e && e.cancelable) { e.preventDefault(); } // aynı dokunuş için fare olayı da gelmesin
    durum.sonDokunma = simdi();

    var t = simdi();
    if (t - sonTek < 350) { // çift dokunma
      clearTimeout(tekZamanlayici);
      sonTek = 0;
      menuAc('sayfa-ana');
      return;
    }
    sonTek = t;
    tekZamanlayici = setTimeout(function () {
      if (zil) { return; } // sayfaya ilk dokunuş: sesi yeni açtı, zil şimdi çalacak
      if (konus.hal) { konusDokunuldu(); return; }
      if (ses.konusuyor) { sesDur(); } // dokununca susar
      if (mesaj) { EV.goruldu(mesaj); sus(); }
      if (zamanli) { KARTLAR.kapat(); } // bugün bu cihazda bir daha çıkmaz
      if (durum.mod === 'gosteriyor') { kartiKapat(); return; }
      if (GOSTERGE.acikMi()) { GOSTERGE.kapat(); return; } // yüze dön
      if (CERCEVE.acikMi()) { CERCEVE.kapat(); return; }
      modDegistir('mutlu'); // sevildi
    }, 350);
  }

  $('yuz').addEventListener('touchstart', basildi, false);
  $('yuz').addEventListener('touchend', birakildi, false);
  var KAYANLAR = ['ayar', 'menu', 'muzik-liste', 'mail-liste', 'github-liste', 'album-liste', 'takvim-yan', 'kartlar-ic', 'ev-ic', 'notlar-ic'];
  $('yuz').addEventListener('touchmove', function (e) {
    for (var i = 0; i < KAYANLAR.length; i++) { if (icinde(e.target, KAYANLAR[i])) { return; } }
    if (icinde(e.target, 'kart') && kartKayarMi()) { // uzun kart kayıyor: dokunma sayılmasın
      clearTimeout(basiliZamanlayici);
      basmaZamani = 0;
      return;
    }
    e.preventDefault(); // sayfanın kendisi kaymasın
  }, false);
  $('yuz').addEventListener('mousedown', basildi, false);
  $('yuz').addEventListener('mouseup', birakildi, false);
  document.addEventListener('touchend', sesAc, true);
  document.addEventListener('click', sesAc, true);
  document.addEventListener('touchend', sabahSor, true);
  document.addEventListener('click', sabahSor, true);

  function tamEkran() {
    var el = document.documentElement;
    var f = el.requestFullscreen || el.webkitRequestFullscreen || el.webkitRequestFullScreen;
    if (f) { f.call(el); }
  }

  function menuSecildi() {
    var m = this.getAttribute('data-mod');
    if (m === 'panel-kapat') {
      var listeye = panelListeden;
      panelKapat();
      if (listeye) { KIARA.geriDon(); }
      return;
    }
    if (simdi() - menuZamani < 500) { return; } // hızlı hızlı severken üçüncü dokunuş düğmeye denk gelmesin
    if (m === 'ana' || m.indexOf('sayfa-') === 0) { sayfaAc(m === 'ana' ? 'sayfa-ana' : m); return; }
    menuKapat();
    durum.sonDokunma = simdi();
    switch (m) {
    case 'kapat': break;
    case 'gorevler': KIARA.listeAc('kisisel'); break;
    case 'alisveris': KIARA.listeAc('alisveris'); break;
    case 'muzik': case 'hesap': case 'mail': case 'github': case 'takvim': case 'kartlar': panelAc(m); break;
    case 'notlar': case 'animsatici': NOTLAR.sec(m === 'notlar' ? 'not' : 'hatirlatma'); panelAc('notlar'); break;
    case 'ev-mesaj': case 'ev-aliskanlik': case 'ev-is': case 'ev-yemek': EV.sec(m.slice(3)); panelAc('ev'); break;
    case 'cerceve': if (durum.ben) { GOSTERGE.kapat(); modDegistir('bos'); CERCEVE.ac(function () { panelAc('album'); }); } break;
    case 'album': CERCEVE.kapat(); panelAc('album'); break;
    case 'yaz': KIARA.sohbetAc(); break;
    case 'hava': aracaSor('hava nasıl'); break;
    case 'sor': aracaSor(this.getAttribute('data-yazi')); break;
    case 'konus': konusBasla(); break;
    case 'gosterge': if (durum.ben) { CERCEVE.kapat(); GOSTERGE.ac(); } break;
    case 'susle': ayariAc(); break;
    case 'uyuyor': GOSTERGE.kapat(); CERCEVE.kapat(); modDegistir(m); break;
    case 'dil': diliDegistir(); break;
    case 'kisi': KIARA.kisiDegistir(); break;
    case 'tamekran': tamEkran(); break;
    case 'ses': sesAyarla(!sesKapaliMi()); break;
    case 'sesdene': sesDene(); break;
    default: modDegistir(m);
    }
  }
  var dugmeler = $('yuz').querySelectorAll('button[data-mod]');
  for (var i = 0; i < dugmeler.length; i++) { dugmeler[i].onclick = menuSecildi; }

  // Dil: Türkçe / English. Kartlar, araçlar ve Kiara'nın cevapları da değişir.
  function diliDegistir() {
    if (!durum.ben) { return; }
    istek('POST', '/api/me/dil', { dil: DIL.otekiKod() }, function (c) {
      durum.ben.dil = c.dil;
      DIL.ayarla(c.dil);
      modDegistir('mutlu');
    });
  }

  /* ---- İsim, renk ve süs (kişiye özel görünüm) ----
     taslak: gorunum'un kopyası + ekran_rengi. Seçtikçe her yer canlı boyanır, Vazgeç geri alır. */
  var RENKLER = ['#ff70b5', '#ff2d78', '#b388ff', '#35c8ff', '#5ce1ff', '#00c234', '#69f0ae', '#ffc93d', '#ff8a65', '#ffffff'];
  var TAKI_RENKLERI = ['#ff5c9d', '#ff2d78', '#ff4d6d', '#ff8a65', '#ffd54f', '#00c234', '#69f0ae', '#35c8ff', '#5c6bc0', '#b388ff', '#ffffff', '#d0d7de', '#30363d'];
  var SEKIL_ADLARI = { yuvarlak: 'Yuvarlak', kare: 'Kare', daire: 'Daire', badem: 'Badem' };

  function kopya(o) { return JSON.parse(JSON.stringify(o || {})); }

  function yuvadakiTaki(yuva) {
    var t = taslak.takilar || [];
    for (var i = 0; i < t.length; i++) { if (TAKILAR[t[i].tur] && TAKILAR[t[i].tur].yuva === yuva) { return t[i]; } }
    return null;
  }

  function takiSec(yuva, tur) {
    var eski = yuvadakiTaki(yuva), t = [], i;
    for (i = 0; i < (taslak.takilar || []).length; i++) { if (taslak.takilar[i] !== eski) { t.push(taslak.takilar[i]); } }
    if (tur) { t.push({ tur: tur, renk: eski && eski.renk ? eski.renk : TAKILAR[tur].renk }); }
    taslak.takilar = t;
  }

  function cip(etiket, secili, veri) {
    return '<span class="cip' + (secili ? ' secili' : '') + '" ' + veri + '>' + kacis(etiket) + '</span>';
  }
  function renkler(liste, secili, veri) {
    var html = '';
    for (var i = 0; i < liste.length; i++) {
      html += '<span class="renk' + (liste[i] === secili ? ' secili' : '') + '" style="background:' + liste[i] + '" ' +
        veri + ' data-renk="' + liste[i] + '"></span>';
    }
    return html;
  }

  function ayariCiz() {
    var html = '<div class="ayar-baslik">' + kacis(robotAdi()) + ': ' + DIL.T('İsim, renk ve süs') + '</div>', a, i;
    var liste = RENKLER.slice(), ozel = [durum.ben.color, gorunum.goz_rengi];
    for (i = 0; i < ozel.length; i++) { if (ozel[i] && liste.indexOf(ozel[i]) === -1) { liste.push(ozel[i]); } }

    html += '<div class="satir"><div class="etiket">' + DIL.T('Robotun adı') + '</div>' +
      '<input id="ayar-ad" type="text" maxlength="20" autocomplete="off" value="' + kacis(taslakAd) + '"></div>';
    html += '<div class="satir"><div class="etiket">' + DIL.T('Ekran rengi (menü, kartlar, liste, LG)') + '</div>' +
      renkler(liste, taslak.ekran_rengi, 'data-is="ekranrengi"') + '</div>';
    html += '<div class="satir"><div class="etiket">' + DIL.T('Göz rengi') + '</div>' +
      renkler(liste, taslak.goz_rengi, 'data-is="gozrengi"') +
      '<div class="renkler">' + cip(DIL.T('Ekranla aynı'), !taslak.goz_rengi, 'data-is="gozrengi" data-renk=""') + '</div></div>';
    html += '<div class="satir"><div class="etiket">' + DIL.T('Göz şekli') + '</div>';
    for (a in SEKIL_ADLARI) {
      if (SEKIL_ADLARI.hasOwnProperty(a)) { html += cip(DIL.T(SEKIL_ADLARI[a]), (taslak.goz_sekli || 'yuvarlak') === a, 'data-is="sekil" data-d="' + a + '"'); }
    }
    html += '</div>';
    html += '<div class="satir"><div class="etiket">' + DIL.T('Süs') + '</div>' +
      cip(DIL.T('Kirpik'), !!taslak.kirpik, 'data-is="kirpik"') + cip(DIL.T('Yanak'), !!taslak.yanak, 'data-is="yanak"') + '</div>';

    var yuvalar = window.KiaraYuvalar || [];
    for (i = 0; i < yuvalar.length; i++) {
      var y = yuvalar[i], takili = yuvadakiTaki(y.ad);
      html += '<div class="satir"><div class="etiket">' + kacis(DIL.T(y.baslik)) + '</div>' +
        cip(DIL.T('Yok'), !takili, 'data-is="taki" data-yuva="' + y.ad + '" data-d=""');
      for (a in TAKILAR) {
        if (TAKILAR.hasOwnProperty(a) && TAKILAR[a].yuva === y.ad) {
          html += cip(DIL.T(TAKILAR[a].ad), takili && takili.tur === a, 'data-is="taki" data-yuva="' + y.ad + '" data-d="' + a + '"');
        }
      }
      if (takili) {
        html += '<div class="renkler">' + renkler(TAKI_RENKLERI, takili.renk, 'data-is="takirengi" data-yuva="' + y.ad + '"') + '</div>';
      }
      html += '</div>';
    }
    html += '<div id="ayar-hata"></div><div class="ayar-dugmeler">' +
      '<button data-is="kaydet">' + DIL.T('Kaydet') + '</button><button data-is="vazgec" class="ikincil">' + DIL.T('Vazgeç') + '</button></div>';
    $('ayar').innerHTML = html;
    $('ayar-ad').oninput = function () { taslakAd = this.value; durum.sonDokunma = simdi(); }; // renk seçince yazılan kaybolmasın
    TEMA.ayarla(taslak.ekran_rengi);
    renkAyarla(taslak.goz_rengi);
  }

  var taslakAd = '';
  function ayariAc() {
    if (!durum.ben) { return; }
    GOSTERGE.kapat();
    CERCEVE.kapat();
    panelKapat();
    taslak = kopya(gorunum);
    taslak.ekran_rengi = durum.ben.color;
    taslakAd = robotAdi();
    durum.duzenliyor = true;
    modDegistir('bos');
    goz.hedef.bakX = 0.3; goz.hedef.bakY = 0; // panele bakar
    ayariCiz();
    $('ayar').className = '';
  }

  function ayariKapat() {
    taslak = null;
    durum.duzenliyor = false;
    $('ayar').className = 'gizli';
    TEMA.ayarla(durum.ben && durum.ben.color);
    renkAyarla(gorunum.goz_rengi);
    modHedefleri();
  }

  // Önce isim (değiştiyse), sonra görünüm: görünüm olayı kişinin öteki ekranlarına ikisini de duyurur.
  function ayariKaydet(hata) {
    function gorunumuKaydet() {
      istek('POST', '/api/me/gorunum', taslak, function (kayitli) {
        durum.ben.color = kayitli.ekran_rengi;
        delete kayitli.ekran_rengi;
        durum.ben.gorunum = gorunum = kayitli;
        KIARA.kimlik();
        ayariKapat();
        modDegistir('mutlu');
      }, hata);
    }
    if (taslakAd === robotAdi()) { gorunumuKaydet(); return; }
    istek('POST', '/api/me/assistant', { name: taslakAd }, function (c) {
      durum.ben.assistant = taslakAd = c.assistant;
      gorunumuKaydet();
    }, hata);
  }

  $('ayar').onclick = function (e) {
    var el = e.target, is = el.getAttribute('data-is');
    if (!is) { return; }
    durum.sonDokunma = simdi();
    if (is === 'ekranrengi') { taslak.ekran_rengi = el.getAttribute('data-renk'); }
    else if (is === 'gozrengi') { taslak.goz_rengi = el.getAttribute('data-renk'); }
    else if (is === 'sekil') { taslak.goz_sekli = el.getAttribute('data-d'); }
    else if (is === 'kirpik') { taslak.kirpik = !taslak.kirpik; }
    else if (is === 'yanak') { taslak.yanak = !taslak.yanak; }
    else if (is === 'taki') { takiSec(el.getAttribute('data-yuva'), el.getAttribute('data-d')); }
    else if (is === 'takirengi') {
      var t = yuvadakiTaki(el.getAttribute('data-yuva'));
      if (t) { t.renk = el.getAttribute('data-renk'); }
    } else if (is === 'vazgec') { ayariKapat(); return; }
    else if (is === 'kaydet') {
      el.disabled = true;
      ayariKaydet(function (neden) {
        el.disabled = false;
        $('ayar-hata').innerHTML = kacis(neden);
      });
      return;
    }
    var kaydirma = $('ayar').scrollTop;
    ayariCiz();
    $('ayar').scrollTop = kaydirma;
  };

  /* ---- app.js'e açılan kapı ---- */
  window.YUZ = {
    ben: benGeldi,
    giy: giy,
    olay: olay,
    sus: sus,
    panel: panelAc,
    mesajBantta: function () { // mesaj kart olamıyor: yüz kapalı ya da başka bir kart duruyor
      return yuzKapaliMi() || durum.mod === 'gosteriyor' && !mesaj && !zamanli && !konus.hal;
    },
    kartDene: function (k) { // kart panelindeki "Şimdi göster"
      panelKapat();
      kartGoster(k.baslik, k.satirlar, 20);
      if (k.alarm) { zilCal(1); }
    },
    selam: function () { // PIN'le girince robot kendini tanıtır
      kartGoster((DIL.en() ? 'Hi ' : 'Merhaba ') + durum.ben.name + '!', [(DIL.en() ? 'I\'m ' : 'Ben ') + robotAdi() + '.'], 6);
    },
    ac: function () {
      gorunur = true;
      durum.sonDokunma = simdi();
      if (durum.mod === 'uyuyor') { modDegistir('bos'); }
      POMODORO.al();
      boyutla();
      setTimeout(boyutDegisti, 500); // klavye kapanınca ekran büyür; iOS 5 haber vermez
      if (!calisiyor) { calisiyor = true; sonKare = simdi(); istekKare(kare); }
    },
    kapat: function () {
      gorunur = false;
      konusBitir();
      CERCEVE.kapat();
      menuKapat();
      panelKapat();
      if (durum.duzenliyor) { ayariKapat(); }
    }
  };
  pilIzle();
})();
