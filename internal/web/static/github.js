/* GitHub: açık PR'lar ve son birleşenler. Sadece gösterir, bir şeyi değiştirmez.
   Sadece GitHub takibinin sahibinde vardır (/api/github); başkasının menüsünde kutusu çıkmaz. ES5. */
window.GITHUB = (function () {
  'use strict';
  var kisi = 0, zaman = null; // kisi: kişi değişince eski cevap yeni gelene yazılmasın

  function acikMi() { return $('github').className.indexOf('gizli') === -1 && $('yuz').className !== 'gizli'; }
  function not(yazi, sorun) { return '<p class="mail-not' + (sorun ? ' sorun' : '') + '">' + kacis(DIL.T(yazi)) + '</p>'; }
  function baslik(yazi) { return '<div class="tk-baslik">' + DIL.T(yazi) + '</div>'; }

  // Telefonda ve bilgisayarda dokununca GitHub'da açılır; tabletler GitHub'ı açamaz.
  function satir(p) {
    var ic = '<i' + (p.onem ? ' class="onem"' : '') + '>' + kacis(p.durum || p.vakit) + '</i><b>' +
      kacis(p.depo.slice(p.depo.lastIndexOf('/') + 1)) + ' #' + p.no + '</b><span>' + kacis(p.baslik) + '</span>';
    if (KIARA.tablet) { return '<div class="mail">' + ic + '</div>'; }
    return '<a class="mail" target="_blank" rel="noopener" href="https://github.com/' + kacis(p.depo) + '/pull/' + p.no + '">' + ic + '</a>';
  }
  function satirlar(l) {
    var html = '';
    for (var i = 0; i < l.length; i++) { html += satir(l[i]); }
    return html;
  }

  function sayiYaz(d) {
    var n = d.acik ? d.acik.length : 0;
    $('github-yer').className = 'kutu' + (d['var'] ? '' : ' gizli');
    $('github-kutu').innerHTML = 'GitHub' + (n ? ' (' + n + ')' : '');
    $('github-baslik').innerHTML = 'GitHub' + (n ? ' · ' + n + ' ' + DIL.T('açık') : '');
  }

  function ciz(d) {
    var html = '';
    if (!d['var']) {
      html = not('GitHub takibi kapalı');
    } else if (!d.bakis) {
      html = not('GitHub\'a bakıyorum...');
    } else {
      if (d.eski) { html += not('Şu an GitHub\'a ulaşamıyorum, bunlar son gördüklerim.', true); }
      html += baslik('Açık olanlar') + (satirlar(d.acik) || not('Açık bir şey yok ✨'));
      if (d.birlesen.length) { html += baslik('Son birleşenler') + satirlar(d.birlesen); }
      html += '<p class="mail-not">' + DIL.T('Son bakış') + ': ' + kacis(d.bakis) + '</p>';
    }
    $('github-liste').innerHTML = html;
  }

  function al(cizilsin) {
    var k = kisi;
    KIARA.istek('GET', '/api/github', null, function (d) {
      if (k !== kisi || !d) { return; }
      sayiYaz(d);
      if (cizilsin) { ciz(d); }
    }, function (neden) {
      if (cizilsin && k === kisi) { $('github-liste').innerHTML = '<p class="mail-not sorun">' + kacis(neden) + '</p>'; }
    });
  }

  return {
    // kişi gelince ve menü açılınca: kutu var mı, kaç açık PR var
    say: function () { al(false); },
    ac: function () {
      al(true);
      if (zaman) { clearInterval(zaman); }
      zaman = setInterval(function () { // panel açık kaldıkça tazele
        if (acikMi()) { al(true); } else { clearInterval(zaman); zaman = null; }
      }, 60000);
    },
    unut: function () { kisi++; sayiYaz({}); $('github-liste').innerHTML = ''; }
  };
})();
