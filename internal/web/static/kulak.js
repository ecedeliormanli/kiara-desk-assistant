/* Kiara'nın kulağı: mikrofondan 16 kHz tek kanal ses kaydeder.
   ES5. Chrome 42'de MediaRecorder yok; ses Web Audio'dan parça parça alınır.
   Kaydın nereye gideceğini bilmez, onu yuz.js yapar. */
window.KULAK = (function () {
  'use strict';
  var PARCA = 4096, HIZ = 16000;
  var BASLAMA = 7000;    // bu kadar sürede kimse konuşmazsa vazgeç
  var SESSIZLIK = 1300;  // söz bittikten sonra bu kadar beklenir
  var EN_UZUN = 20000;
  // Chrome http adreste verilen izni hatırlamaz, mikrofon her açılışta yeniden sorar. Bu yüzden
  // sohbet bitince mikrofon susturulur ama bir süre bırakılmaz. Sonsuza kadar da tutulmaz:
  // mikrofon açıkken Android'in ses tuşları müziği değil görüşme sesini ayarlar.
  var DINLENME = 30 * 60 * 1000;
  var akim = null, kayit = null, birakici = null; // akım: açık mikrofon; kayıt: süren kayıt

  function mikrofonIste() {
    return navigator.getUserMedia || navigator.webkitGetUserMedia || navigator.mozGetUserMedia;
  }
  /* Yeni tarayıcılar http adreste mikrofonu hiç açmaz; eski Chrome 42 açar, iPad 1'de hiç yok. */
  function varMi() {
    if (window.isSecureContext === false || !(window.AudioContext || window.webkitAudioContext)) { return false; }
    return !!(navigator.mediaDevices && navigator.mediaDevices.getUserMedia) || !!mikrofonIste();
  }
  function hataAdi(e) { return String((e && (e.name || e.message)) || e || '?'); }

  function izler() { return akim && akim.getTracks ? akim.getTracks() : []; }

  /* Mikrofonu açar (izin sorusu burada çıkar). Açıksa hemen döner. */
  function ac(tamam, hata) {
    var i, t = izler();
    clearTimeout(birakici);
    for (i = 0; i < t.length; i++) {
      if (t[i].readyState === 'ended') { kapat(); break; } // tablet mikrofonu elimizden almış
      t[i].enabled = true;
    }
    if (akim) { tamam(); return; }
    function geldi(a) { akim = a; tamam(); }
    function olmadi(e) { hata(hataAdi(e)); }
    try {
      if (navigator.mediaDevices && navigator.mediaDevices.getUserMedia) {
        navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: false, noiseSuppression: true, autoGainControl: true } }).then(geldi, olmadi);
      } else {
        // Yankı giderme kapalı: açıkken Android sesi "telefon görüşmesi" haline getirip kısabiliyor.
        mikrofonIste().call(navigator, { audio: { optional: [{ echoCancellation: false }, { googNoiseSuppression: true }, { googAutoGainControl: true }] } }, geldi, olmadi);
      }
    } catch (e) { olmadi(e); }
  }

  /* Sohbet bitti: mikrofon susar (sadece sessizlik verir), bir süre kullanılmazsa kapanır. */
  function dinlen() {
    birak();
    var i, t = izler();
    for (i = 0; i < t.length; i++) { t[i].enabled = false; }
    clearTimeout(birakici);
    birakici = setTimeout(kapat, DINLENME);
  }

  /* Mikrofonu bırakır (tarayıcının mikrofon işareti söner). */
  function kapat() {
    birak();
    clearTimeout(birakici);
    if (!akim) { return; }
    var i, t = izler();
    for (i = 0; i < t.length; i++) { if (t[i].stop) { t[i].stop(); } }
    if (!t.length && akim.stop) { akim.stop(); }
    akim = null;
  }

  function sok(k) {
    try { k.kaynak.disconnect(); k.islem.disconnect(); k.sessiz.disconnect(); } catch (e) { /* zaten ayrık */ }
    k.islem.onaudioprocess = null;
    clearInterval(k.bekci);
  }
  /* Süren kaydı çöpe atar. */
  function birak() {
    if (!kayit) { return; }
    var k = kayit;
    kayit = null;
    sok(k);
  }
  /* Süren kaydı bitirir ve sonucu verir. */
  function bitir() {
    if (!kayit) { return; }
    var k = kayit;
    kayit = null;
    sok(k);
    k.bitti({ konustu: k.konustu, parcalar: k.parcalar, hiz: k.cikis, enYuksek: k.enYuksek, geldi: k.sayac });
  }

  /* ctx: açık AudioContext. sabit verilirse (ms) sessizliğe bakmadan o kadar kaydeder. */
  function kaydet(ctx, sabit, bitti) {
    birak();
    var k = { parcalar: [], konustu: false, sesli: 0, sayac: 0, seviye: 0, enYuksek: 0, taban: 0.01, bitti: bitti,
      cikis: Math.min(HIZ, ctx.sampleRate), kalan: 0, toplam: 0, adet: 0,
      basla: new Date().getTime(), sonSes: 0 };
    var adim = ctx.sampleRate / k.cikis;
    k.kaynak = ctx.createMediaStreamSource(akim);
    k.islem = ctx.createScriptProcessor(PARCA, 1, 1);
    k.sessiz = ctx.createGain();
    k.sessiz.gain.value = 0; // mikrofon hoparlörden duyulmasın; ama bağlı olmazsa hiç çalışmaz
    k.islem.onaudioprocess = function (e) {
      if (kayit !== k) { return; }
      var g = e.inputBuffer.getChannelData(0), t = new Date().getTime(), kare = 0, i, v;
      var out = new Int16Array(Math.ceil(g.length / adim) + 1), n = 0;
      for (i = 0; i < g.length; i++) {
        v = g[i];
        kare += v * v;
        // küçültme: her çıkış örneği, üstüne düşen giriş örneklerinin ortalaması
        k.toplam += v; k.adet++; k.kalan++;
        if (k.kalan >= adim) {
          k.kalan -= adim;
          v = Math.max(-1, Math.min(1, k.toplam / k.adet));
          out[n++] = Math.round(v * 32767);
          k.toplam = 0; k.adet = 0;
        }
      }
      k.sayac++;
      k.seviye = Math.sqrt(kare / g.length);
      k.enYuksek = Math.max(k.enYuksek, k.seviye);
      k.parcalar.push(out.subarray(0, n));
      if (sabit) { return; }

      // Oda gürültüsünü öğrenir: sessizlikte hızla iner, gürültüde yavaşça çıkar.
      k.taban = Math.min(0.05, k.seviye < k.taban ? k.seviye : k.taban * 1.01 + 0.00001);
      if (t - k.basla < 200) { return; } // dokunma sesi söz sanılmasın
      if (k.seviye > Math.max(0.008, k.taban * 3)) {
        k.sonSes = t;
        if (++k.sesli >= 3) { k.konustu = true; }
      } else if (!k.konustu && t - k.sonSes > 500) { k.sesli = 0; }
      if (!k.konustu && k.parcalar.length > 10) { k.parcalar.shift(); } // sözün hemen öncesi yeter
    };
    k.kaynak.connect(k.islem);
    k.islem.connect(k.sessiz);
    k.sessiz.connect(ctx.destination);
    kayit = k;
    // Süreyi ayrı sayaç tutar: mikrofon hiç ses vermese de kayıt biter.
    k.bekci = setInterval(function () {
      var t = new Date().getTime(), gecen = t - k.basla;
      if (sabit ? gecen > sabit : gecen > EN_UZUN || (k.konustu ? t - k.sonSes > SESSIZLIK : gecen > BASLAMA)) { bitir(); }
    }, 100);
  }

  /* Yavaş Wi-Fi için: kayıt 4 bitlik IMA ADPCM ile WAV'ın dörtte birine iner.
     Biçim ve çözücüsü internal/kulak/adpcm.go'da. */
  var ADIMLAR = [7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45, 50, 55, 60, 66, 73, 80, 88, 97,
    107, 118, 130, 143, 157, 173, 190, 209, 230, 253, 279, 307, 337, 371, 408, 449, 494, 544, 598, 658, 724, 796, 876, 963, 1060,
    1166, 1282, 1411, 1552, 1707, 1878, 2066, 2272, 2499, 2749, 3024, 3327, 3660, 4026, 4428, 4871, 5358, 5894, 6484, 7132, 7845,
    8630, 9493, 10442, 11487, 12635, 13899, 15289, 16818, 18500, 20350, 22385, 24623, 27086, 29794, 32767];
  var SIRALAR = [-1, -1, -1, -1, 2, 4, 6, 8];
  function paketle(s) {
    var i, j, n = 0, b, o, p = 0, deger = 0, sira = 0, adim, fark, kod, d;
    for (i = 0; i < s.parcalar.length; i++) { n += s.parcalar[i].length; }
    b = new Uint8Array(4 + Math.ceil(n / 2));
    b[0] = 75; b[1] = 65; // "KA"
    b[2] = Math.round(s.hiz) & 255; b[3] = Math.round(s.hiz) >> 8;
    for (i = 0; i < s.parcalar.length; i++) {
      for (j = 0; j < s.parcalar[i].length; j++) {
        adim = ADIMLAR[sira];
        fark = s.parcalar[i][j] - deger;
        kod = 0;
        if (fark < 0) { kod = 8; fark = -fark; }
        d = adim >> 3;
        if (fark >= adim) { kod |= 4; fark -= adim; d += adim; }
        if (fark >= adim >> 1) { kod |= 2; fark -= adim >> 1; d += adim >> 1; }
        if (fark >= adim >> 2) { kod |= 1; d += adim >> 2; }
        deger = Math.max(-32768, Math.min(32767, kod & 8 ? deger - d : deger + d));
        sira = Math.max(0, Math.min(88, sira + SIRALAR[kod & 7]));
        o = 4 + (p >> 1);
        b[o] |= p & 1 ? kod << 4 : kod;
        p++;
      }
    }
    return b.buffer;
  }

  return {
    varMi: varMi,
    ac: ac,
    dinlen: dinlen, kapat: kapat,
    kaydet: kaydet,
    bitir: bitir,
    birak: birak,
    paketle: paketle,
    seviye: function () { return kayit ? kayit.seviye : 0; }
  };
})();
