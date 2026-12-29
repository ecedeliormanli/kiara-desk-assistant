/* Müzik çalar. Şarkılar netbook'ta durur (/api/muzik), hangi cihazda basılırsa orada çalar.
   ES5. Panel kapansa da çalmaya devam eder; Kiara konuşurken kısılır. */
window.MUZIK = (function () {
  'use strict';
  var liste = [], sira = -1, karisik = false, kurulu = false, hataSayisi = 0, silinecek = -1;
  var ses = null; // tek Audio: eski tabletler dokunuşla açılan öğeyi sonradan da çaldırır

  function sure(s) { s = isFinite(s) ? Math.floor(s) : 0; return Math.floor(s / 60) + ':' + (s % 60 < 10 ? '0' : '') + s % 60; }
  function caliyor() { return !!ses && !ses.paused && !ses.ended && sira >= 0; }
  function not(yazi) { $('muzik-not').innerHTML = kacis(yazi || ''); }

  function cal(i) {
    if (!liste[i]) { return; }
    if (!ses) {
      ses = new Audio();
      ses.addEventListener('ended', function () { hataSayisi = 0; sonraki(1); }, false);
      ses.addEventListener('timeupdate', zaman, false);
      ses.addEventListener('play', ciz, false);
      ses.addEventListener('pause', ciz, false);
      ses.addEventListener('playing', function () { hataSayisi = 0; not(''); }, false);
      ses.addEventListener('error', function () {
        if (sira < 0) { return; }
        not(DIL.T('Bu şarkıyı çalamadım') + ': ' + liste[sira].ad);
        // bozuk dosyayı atla; hepsi bozuksa ya da bağlantı yoksa dur
        if (++hataSayisi < Math.min(3, liste.length)) { setTimeout(function () { sonraki(1); }, 1500); } else { sira = -1; ciz(); }
      }, false);
    }
    sira = i;
    ses.src = liste[i].adres;
    var p = ses.play();
    if (p && p['catch']) { p['catch'](function () { /* error olayı anlatıyor */ }); }
    ciz();
  }
  function sonraki(yon) {
    if (!liste.length) { return; }
    if (karisik && liste.length > 1) {
      var y = sira;
      while (y === sira) { y = Math.floor(Math.random() * liste.length); }
      cal(y);
      return;
    }
    cal((sira + yon + liste.length) % liste.length);
  }
  function durdur() {
    if (!ses) { return; }
    sira = -1;
    ses.pause();
    ciz();
  }

  function zaman() {
    if (!kurulu) { return; }
    var t = ses && sira >= 0 ? ses.currentTime : 0, d = ses && sira >= 0 ? ses.duration : 0;
    $('muzik-sure').innerHTML = sira >= 0 ? sure(t) + ' / ' + sure(d) : '';
    $('muzik-dolu').style.width = (d > 0 && isFinite(d) ? Math.min(100, t / d * 100) : 0) + '%';
  }

  function ciz() {
    if (!kurulu) { return; }
    var html = '', i;
    for (i = 0; i < liste.length; i++) {
      html += '<div class="sarki' + (i === sira ? ' calan' : '') + '" data-i="' + i + '">' +
        '<span class="sarki-sil' + (i === silinecek ? ' emin' : '') + '" data-sil="1">' + (i === silinecek ? DIL.T('Sil?') : '✕') + '</span>' +
        (i === sira ? '♪ ' : '') + kacis(liste[i].ad) + '</div>';
    }
    $('muzik-liste').innerHTML = html || '<p class="bos-liste">' + DIL.T('Henüz şarkı yok. Bilgisayardan bu sayfayı açıp "Şarkı ekle" ile yükle.') + '</p>';
    $('muzik-ad').innerHTML = sira >= 0 ? kacis(liste[sira].ad) : DIL.T('Bir şarkı seç');
    $('muzik-cal').innerHTML = caliyor() ? '❚❚' : '▶';
    $('muzik-karisik').className = karisik ? 'secili' : '';
    zaman();
  }

  function yenile() {
    var calan = sira >= 0 ? liste[sira].ad : null;
    KIARA.istek('GET', '/api/muzik', null, function (l) {
      liste = l || [];
      sira = -1;
      for (var i = 0; i < liste.length; i++) { if (liste[i].ad === calan) { sira = i; } }
      silinecek = -1;
      ciz();
    }, not);
  }

  function yukle(dosyalar) {
    var i = 0, eklenen = 0, hatalar = [];
    $('muzik-dosya').disabled = true;
    function bitti() {
      $('muzik-dosya').disabled = false;
      $('muzik-dosya').value = '';
      yenile();
      not((eklenen ? eklenen + ' ' + DIL.T('şarkı eklendi') + '. ' : '') + hatalar.join(' '));
    }
    function siradaki() {
      if (i >= dosyalar.length) { bitti(); return; }
      var d = dosyalar[i++], x = new XMLHttpRequest();
      x.open('POST', '/api/muzik?ad=' + encodeURIComponent(d.name), true);
      x.upload.onprogress = function (e) {
        not(DIL.T('Yükleniyor') + ' ' + i + '/' + dosyalar.length + ': ' + d.name + (e.total ? ' %' + Math.round(e.loaded / e.total * 100) : ''));
      };
      x.onload = function () {
        var c = null;
        try { c = JSON.parse(x.responseText); } catch (e) { c = null; }
        if (x.status === 200) { eklenen++; } else { hatalar.push(d.name + ': ' + DIL.T((c && c.error) || 'Bağlantı sorunu') + '.'); }
        siradaki();
      };
      x.onerror = function () { hatalar.push(d.name + ': ' + DIL.T('Bağlantı sorunu') + '.'); siradaki(); };
      x.send(d);
    }
    siradaki();
  }

  function kur() {
    kurulu = true;
    $('muzik-cal').onclick = function () {
      if (sira < 0) { if (karisik) { sonraki(1); } else { cal(0); } return; }
      if (ses.paused) { ses.play(); } else { ses.pause(); }
    };
    $('muzik-ileri').onclick = function () { sonraki(1); };
    $('muzik-geri').onclick = function () { sonraki(-1); };
    $('muzik-karisik').onclick = function () { karisik = !karisik; ciz(); };
    $('muzik-cizgi').onclick = function (e) {
      if (sira < 0 || !isFinite(ses.duration)) { return; }
      var k = this.getBoundingClientRect();
      ses.currentTime = Math.max(0, Math.min(1, (e.clientX - k.left) / k.width)) * ses.duration;
    };
    $('muzik-liste').onclick = function (e) {
      var el = e.target, sil = el.getAttribute('data-sil');
      while (el && el.getAttribute && el.getAttribute('data-i') === null) { el = el.parentNode; }
      if (!el || !el.getAttribute) { return; }
      var i = parseInt(el.getAttribute('data-i'), 10);
      if (!sil) { cal(i); return; }
      if (silinecek !== i) { silinecek = i; ciz(); return; } // ikinci basışta silinir
      if (i === sira) { durdur(); }
      KIARA.istek('POST', liste[i].adres.split('?')[0] + '/sil', null, yenile, not);
    };
    var dosya = $('muzik-dosya');
    // iOS 5 dosya seçemez: orada düğme hiç çıkmaz
    $('muzik-ekle').className = dosya.disabled || !window.File || !('upload' in new XMLHttpRequest()) ? 'gizli' : '';
    dosya.onchange = function () { if (dosya.files && dosya.files.length) { yukle(Array.prototype.slice.call(dosya.files)); } };
  }

  return {
    ac: function () { if (!kurulu) { kur(); } not(''); ciz(); if (!$('muzik-dosya').disabled) { yenile(); } },
    caliyor: caliyor,
    durdur: durdur,
    kis: function (evet) { if (ses) { ses.volume = evet ? 0.25 : 1; } } // iPad'de ses düzeyi değişmez, zararsız
  };
})();
