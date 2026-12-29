/* Mail: kaç okunmamış mail var, kimden, konusu ne. Sadece gösterir; maili açmaz,
   okundu yapmaz. Herkes kendi mailini görür (/api/mail). ES5. */
window.MAIL = (function () {
  'use strict';
  var kisi = 0, zaman = null; // kisi: kişi değişince eski cevap yeni gelene yazılmasın

  function acikMi() { return $('mail').className.indexOf('gizli') === -1 && $('yuz').className !== 'gizli'; }
  function iki(n) { return (n < 10 ? '0' : '') + n; }

  // bugünse saat, değilse gün.ay
  function vakit(sn) {
    var t = new Date(sn * 1000);
    if (t.toDateString() === new Date().toDateString()) { return iki(t.getHours()) + ':' + iki(t.getMinutes()); }
    return iki(t.getDate()) + '.' + iki(t.getMonth() + 1);
  }
  function not(yazi, sorun) { return '<p class="mail-not' + (sorun ? ' sorun' : '') + '">' + DIL.T(yazi) + '</p>'; }

  function sayiYaz(d) {
    $('mail-kutu').innerHTML = 'Mail' + (d.okunmamis ? ' (' + d.okunmamis + ')' : '');
    $('mail-baslik').innerHTML = 'Mail' + (d.okunmamis ? ' · ' + d.okunmamis + ' ' + DIL.T('okunmamış') : '');
  }

  function ciz(d) {
    var html = '', i, m;
    if (!d.bagli) {
      html = not('Mail henüz bağlı değil.');
    } else {
      if (d.sorun === 'sifre') { html += not('Google uygulama şifresini kabul etmiyor. Yenisi gerekiyor.', true); }
      if (d.sorun === 'baglanti') { html += not('Şu an Gmail\'e ulaşamıyorum, birazdan yine bakacağım.', true); }
      for (i = 0; i < d.mailler.length; i++) {
        m = d.mailler[i];
        html += '<div class="mail"><i>' + vakit(m.vakit) + '</i><b>' + kacis(m.kimden) + '</b><span>' + kacis(m.konu || DIL.T('(konu yok)')) + '</span></div>';
      }
      if (d.okunmamis > d.mailler.length) { html += '<p class="mail-not">' + DIL.T('ve') + ' ' + (d.okunmamis - d.mailler.length) + ' ' + DIL.T('mail daha') + '</p>'; }
      if (!d.sorun && !d.okunmamis) { html = not(d.bakis ? 'Yeni mail yok ✨' : 'Maillerine bakıyorum...'); }
    }
    $('mail-liste').innerHTML = html;
  }

  function al(cizilsin) {
    var k = kisi;
    KIARA.istek('GET', '/api/mail', null, function (d) {
      if (k !== kisi || !d) { return; }
      sayiYaz(d);
      if (cizilsin) { ciz(d); }
    }, function (neden) {
      if (cizilsin && k === kisi) { $('mail-liste').innerHTML = '<p class="mail-not sorun">' + kacis(neden) + '</p>'; }
    });
  }

  return {
    // menü açılınca: kutudaki sayı
    say: function () { al(false); },
    ac: function () {
      al(true);
      if (zaman) { clearInterval(zaman); }
      zaman = setInterval(function () { // panel açık kaldıkça tazele
        if (acikMi()) { al(true); } else { clearInterval(zaman); zaman = null; }
      }, 20000);
    },
    unut: function () { kisi++; sayiYaz({}); $('mail-liste').innerHTML = ''; }
  };
})();
