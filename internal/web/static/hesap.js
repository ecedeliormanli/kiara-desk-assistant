/* Hesap makinesi: tamamen tablette çalışır, internete ve Kiara'nın beynine gitmez. ES5. */
window.HESAP = (function () {
  'use strict';
  var yazi = '', sonuc = false; // sonuc: ekrandaki sayı "=" ile geldi
  var TUSLAR = ['C', '(', ')', '÷', '7', '8', '9', '×', '4', '5', '6', '−', '1', '2', '3', '+', '0', ',', '⌫', '='];
  var kurulu = false;


  /* + - önce × ÷, onlardan önce parantez. Eksik kapanan parantez hoş görülür. */
  function hesapla(s) {
    var i = 0;
    function sayi() {
      var b = i, v;
      if (s.charAt(i) === '−') { i++; return -sayi(); }
      if (s.charAt(i) === '+') { i++; return sayi(); }
      if (s.charAt(i) === '(') {
        i++; v = toplam();
        if (s.charAt(i) === ')') { i++; } else if (i < s.length) { throw new Error('parantez'); }
        return v;
      }
      while (/[0-9,]/.test(s.charAt(i))) { i++; }
      var y = s.slice(b, i).replace(',', '.');
      if (!/^(\d+\.?\d*|\.\d+)$/.test(y)) { throw new Error('sayı'); }
      return parseFloat(y);
    }
    function carpim() {
      var v = sayi(), k, o;
      for (;;) {
        k = s.charAt(i);
        if (k === '×') { i++; v *= sayi(); }
        else if (k === '÷') { i++; o = sayi(); if (o === 0) { throw new Error('sıfır'); } v /= o; }
        else if (k === '(') { v *= sayi(); } // 2(3+4)
        else { return v; }
      }
    }
    function toplam() {
      var v = carpim();
      for (;;) {
        if (s.charAt(i) === '+') { i++; v += carpim(); }
        else if (s.charAt(i) === '−') { i++; v -= carpim(); }
        else { return v; }
      }
    }
    var r = toplam();
    if (i < s.length || !isFinite(r)) { throw new Error('fazla'); }
    return r;
  }
  function bicim(v) { // 0,1+0,2 = 0,3
    return String(parseFloat(v.toPrecision(12))).replace('.', ',').replace('-', '−');
  }

  function goster(not) {
    $('hesap-ekran').innerHTML = (yazi || '0').replace(/([+−×÷])/g, '<i>$1</i>');
    $('hesap-not').innerHTML = not || '';
    $('hesap-ekran').scrollLeft = 99999;
  }

  function bas(t) {
    var not = '', islem = /[+−×÷]/.test(t);
    if (t === 'C') { yazi = ''; }
    else if (t === '⌫') { yazi = sonuc ? '' : yazi.slice(0, -1); }
    else if (t === '=') {
      if (!yazi) { return; }
      try {
        not = yazi + ' =';
        yazi = bicim(hesapla(yazi));
        sonuc = true;
        goster(not);
        return;
      } catch (e) {
        goster(e.message === 'sıfır' ? DIL.T('Sıfıra bölemem 🙂') : DIL.T('Bir şey eksik kaldı'));
        return;
      }
    } else {
      if (sonuc && !islem) { yazi = ''; } // sonuçtan sonra yeni sayı: baştan başla
      if (/e/.test(yazi)) { yazi = ''; }  // çok büyük sonucun üstüne yazılmaz
      if (yazi.length >= 60) { return; }
      if (t === ',' && /[0-9]*,[0-9]*$/.test(yazi)) { return; }
      if (islem && /[+−×÷]$/.test(yazi) && !(t === '−' && /[×÷]$/.test(yazi))) { yazi = yazi.slice(0, -1); }
      if (islem && t !== '−' && (!yazi || /\($/.test(yazi))) { return; }
      yazi += t;
    }
    sonuc = false;
    goster();
  }

  function kur() {
    var html = '', i;
    for (i = 0; i < TUSLAR.length; i++) {
      html += '<div class="ht"><button data-t="' + TUSLAR[i] + '"' + (/[0-9,]/.test(TUSLAR[i]) ? '' : ' class="islem"') + '>' + TUSLAR[i] + '</button></div>';
    }
    $('hesap-tuslar').innerHTML = html;
    var ds = $('hesap-tuslar').getElementsByTagName('button');
    for (i = 0; i < ds.length; i++) { ds[i].onclick = function () { bas(this.getAttribute('data-t')); }; }
    document.addEventListener('keydown', function (e) { // bilgisayar klavyesi
      if ($('hesap').className.indexOf('gizli') !== -1 || $('yuz').className === 'gizli') { return; }
      var k = { '*': '×', x: '×', '/': '÷', '-': '−', '.': ',', Enter: '=', Backspace: '⌫', Delete: 'C', c: 'C' }[e.key] || e.key;
      if (k && TUSLAR.indexOf(k) !== -1) { e.preventDefault(); bas(k); }
    }, false);
    kurulu = true;
  }

  return {
    hesapla: hesapla,
    ac: function () { if (!kurulu) { kur(); } goster(); },
    unut: function () { yazi = ''; sonuc = false; }
  };
})();
