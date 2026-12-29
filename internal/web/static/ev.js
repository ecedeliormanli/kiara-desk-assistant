/* Ev sayfası: aile mesajı, alışkanlıklar, ev işi sırası ve yemek menüsü. Menüde Ev'in altındaki dört kutu
   aynı paneli açar, sec() hangisi olduğunu söyler. Gelen mesajları da burası tutar: yüz boştaysa yuz.js kart
   yapar; liste, panel ya da başka bir kart açıksa üstte bant çıkar; dokunulunca görüldü sayılır.
   Yapay zekaya gitmez. ES5: Chrome 42 ve iOS 5'te çalışır (flexbox ve grid yok). */
window.EV = (function () {
  'use strict';
  var benId = 0, bolum = 'mesaj', kurulu = false, sira = 0, silinecek = '', buguneKay = false;
  var veri = null, kisiler = [];
  var form = {};                 // yazılanlar: yeniden çizince kaybolmasın
  var kime = -1;                 // mesaj: -1 seçilmedi, 0 herkes
  var hafta = '', gun = '';      // yemek: görünen haftanın bir günü, düzenlenen gün
  var BASLIK = { mesaj: 'Aile mesajı', aliskanlik: 'Alışkanlıklar', is: 'Ev işleri', yemek: 'Yemek menüsü' };

  function acikMi() { return $('ev').className === 'panel'; }
  function T(s) { return DIL.T(s); }
  function l(tr, en) { return DIL.en() ? en : tr; }
  function iki(n) { return (n < 10 ? '0' : '') + n; }
  function tarih(s) { var p = s.split('-'); return new Date(+p[0], p[1] - 1, +p[2], 12); }
  function gunKisa(s) { return l('Paz Pzt Sal Çar Per Cum Cmt', 'Sun Mon Tue Wed Thu Fri Sat').split(' ')[tarih(s).getDay()]; }
  function gunAyli(s) {
    var t = tarih(s);
    return t.getDate() + ' ' + l('Oca Şub Mar Nis May Haz Tem Ağu Eyl Eki Kas Ara', 'Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec').split(' ')[t.getMonth()];
  }
  function gunEkle(s, n) {
    var t = tarih(s);
    t.setDate(t.getDate() + n);
    return t.getFullYear() + '-' + iki(t.getMonth() + 1) + '-' + iki(t.getDate());
  }

  function cip(yazi, secili, is, deger) {
    return '<span class="cip' + (secili ? ' secili' : '') + '" data-is="' + is + '" data-d="' + kacis(deger) + '">' + kacis(yazi) + '</span>';
  }
  function dugme(yazi, is, deger, ikincil) {
    return '<button class="dugme' + (ikincil ? ' ikincil' : '') + '" data-is="' + is + '" data-d="' + kacis(deger) + '">' + kacis(T(yazi)) + '</button> ';
  }
  function girdi(alan, ipucu, uzunluk) {
    return '<input type="text" autocomplete="off" data-alan="' + alan + '" maxlength="' + uzunluk + '" placeholder="' + kacis(T(ipucu)) + '" value="' + kacis(form[alan] || '') + '">';
  }
  function silHtml(id) { // ikinci basışta silinir
    var emin = silinecek === String(id);
    return '<span class="tk-sil' + (emin ? ' emin' : '') + '" data-is="sil" data-d="' + id + '">' + (emin ? T('Sil?') : '✕') + '</span>';
  }
  function not(yazi) { return '<p class="tk-not">' + T(yazi) + '</p>'; }
  function oneriler(adlar, is) {
    var html = '';
    for (var i = 0; i < adlar.length; i++) { html += cip(T(adlar[i]), false, is, T(adlar[i])); }
    return '<div style="margin-top:10px">' + html + '</div>';
  }

  /* ---- Bölümler: form() üst kısım, liste() alt kısım ---- */
  var BOLUM = {
    mesaj: {
      yol: function () { return '/api/ev/mesaj'; },
      form: function () {
        var html = '<div class="etiket">' + T('Kime?') + '</div>' + cip(T('Herkes'), kime === 0, 'kime', 0);
        for (var i = 0; i < kisiler.length; i++) {
          if (kisiler[i].id !== benId) { html += cip(kisiler[i].name, kime === kisiler[i].id, 'kime', kisiler[i].id); }
        }
        return html + '<div style="margin-top:8px">' + girdi('mesaj', 'Mesajın...', 200) + '</div>' +
          oneriler(['Yemek hazır', 'Gelir misin?', 'Geç kalacağım', 'Seni seviyorum'], 'hazir') + dugme('Yolla', 'yolla', '');
      },
      liste: function () {
        var html = '', m, benden;
        for (var i = 0; i < veri.length; i++) {
          m = veri[i];
          benden = m.kimden === benId;
          html += '<div class="tk"><b>' + kacis(benden ? '→ ' + m.kime_ad : m.kimden_ad) + '</b> <span class="ev-yan">' + kacis(m.zaman) +
            (benden ? ' · ' + T(m.goruldu ? 'görüldü' : 'daha görmedi') : '') + '</span><br>' + kacis(m.yazi) + '</div>';
        }
        return html || not('Henüz mesaj yok.');
      }
    },

    aliskanlik: {
      yol: function () { return '/api/ev/aliskanlik'; },
      form: function () {
        var hazir = ['Su', 'İlaç', 'Kitap'], kalan = [], i, j, var_mi;
        for (i = 0; veri && i < hazir.length; i++) {
          var_mi = false;
          for (j = 0; j < veri.length; j++) { if (veri[j].ad === T(hazir[i])) { var_mi = true; } }
          if (!var_mi) { kalan.push(hazir[i]); }
        }
        return '<div class="etiket"></div>' + girdi('aliskanlik', 'Yeni alışkanlık...', 40) + oneriler(kalan, 'aliskanlikyaz') + dugme('Ekle', 'aliskanlikekle', '');
      },
      liste: function () {
        var html = '', a, i, j, g;
        for (i = 0; i < veri.length; i++) {
          a = veri[i];
          html += '<div class="tk">' + silHtml(a.id) + '<span class="ev-ad">' + kacis(a.ad) + '</span> <b>' +
            (a.seri > 1 ? a.seri + ' ' + T('gün üst üste') : T(a.seri ? '1 gün' : 'Bugün başla')) + '</b><div class="ev-gunler">';
          for (j = 0; j < a.gunler.length; j++) {
            g = a.gunler[j];
            html += '<div class="ev-kutu"><span class="ev-gun' + (g.yapildi ? ' yapildi' : '') + '" data-is="gun" data-d="' + a.id + '/' + g.gun + '/' + (g.yapildi ? '' : 1) + '">' +
              (j === a.gunler.length - 1 ? T('Bugün') : gunKisa(g.gun)) + '</span></div>';
          }
          html += '</div></div>';
        }
        return html || not('Bir alışkanlık ekle, yaptığın gün kutusuna dokun. Sadece sen görürsün.');
      }
    },

    is: {
      yol: function () { return '/api/ev/is'; },
      form: function () {
        var html = '<div class="etiket"></div>' + girdi('is', 'Yeni ev işi...', 40) + oneriler(['Bulaşık', 'Çöp'], 'isyaz') +
          '<div class="etiket">' + T('Sırayla kimler yapacak? Bu hafta ilk dokunduğun kişi başlar.') + '</div>', s = form.sira || [], yer;
        for (var i = 0; i < kisiler.length; i++) {
          yer = s.indexOf(kisiler[i].id);
          html += cip((yer < 0 ? '' : (yer + 1) + '. ') + kisiler[i].name, yer >= 0, 'sirala', kisiler[i].id);
        }
        return html + '<br>' + dugme('Ekle', 'isekle', '');
      },
      liste: function () {
        var html = '', a;
        for (var i = 0; i < veri.length; i++) {
          a = veri[i];
          html += '<div class="tk">' + silHtml(a.id) + '<span class="ev-ad">' + kacis(a.ad) + '</span>' +
            '<div class="ev-kisi">' + T('Bu hafta') + ': <b>' + kacis(a.kimde) + '</b></div>' +
            (a.sira.length > 1 ? '<div class="ev-yan">' + T('Haftaya') + ': ' + kacis(a.sonraki) + ' (' + kacis(a.sira.join(', ')) + ')</div>' +
              dugme('Sıradakine geçir', 'devret', a.id, true) : '') + '</div>';
        }
        return html || not('Henüz ev işi yok. Sıra her pazartesi kendiliğinden değişir.');
      }
    },

    yemek: {
      yol: function () { return '/api/ev/yemek' + (hafta ? '?gun=' + hafta : ''); },
      form: function () {
        if (!veri) { return ''; }
        var g = veri.gunler, html, i, dolu = false;
        if (!gun) {
          return '<div class="ev-hafta"><button class="dugme ikincil sol" data-is="hafta" data-d="-7">‹</button>' +
            '<button class="dugme ikincil sag" data-is="hafta" data-d="7">›</button>' + gunAyli(g[0].gun) + ' - ' + gunAyli(g[6].gun) + '</div>';
        }
        for (i = 0; i < g.length; i++) { if (g[i].gun === gun && g[i].ad) { dolu = true; } }
        html = '<div class="tk-baslik">' + gunAyli(gun) + ' ' + gunKisa(gun) + '</div>' + girdi('yemek', 'Ne pişecek?', 80) +
          '<div class="etiket">' + T('Malzemeler (virgülle ayır)') + '</div>' + girdi('malzeme', '', 500);
        if (veri.eskiler.length) {
          html += '<div class="etiket">' + T('Daha önce yazdıkların') + '</div>';
          for (i = 0; i < veri.eskiler.length; i++) { html += cip(veri.eskiler[i].ad, false, 'eski', i); }
          html += '<br>';
        }
        return html + dugme('Kaydet', 'yemekyaz', '') + dugme('Vazgeç', 'vazgec', '', true) + (dolu ? dugme('Yemeği sil', 'yemeksil', '', true) : '');
      },
      liste: function () {
        if (gun) { return ''; }
        var html = '', i, j, g, malzemeVar = false, m;
        for (i = 0; i < 7; i++) {
          g = veri.gunler[i];
          m = '';
          for (j = 0; j < g.malzemeler.length; j++) {
            malzemeVar = true;
            m += cip((g.malzemeler[j].listede ? '✓ ' : '') + g.malzemeler[j].ad, g.malzemeler[j].listede, 'eksik', i + '/' + j);
          }
          html += '<div class="tk"' + (g.gun === veri.bugun ? ' id="ev-bugun"' : '') + '><div class="ev-yemek" data-is="yemekac" data-d="' + i + '"><em>' + (g.gun === veri.bugun ? T('Bugün') : gunKisa(g.gun)) + '</em>' +
            (g.ad ? '<span class="ev-ad">' + kacis(g.ad) + '</span>' : '<span class="ev-yan">' + T('yazmak için dokun') + '</span>') + '</div>' +
            (m ? '<div class="ev-malzeme">' + m + '</div>' : '') + '</div>';
        }
        return (malzemeVar ? not('Evde olmayan malzemeye dokun, alışveriş listesine eklensin.') : '') + html;
      }
    }
  };

  /* ---- Çizim ---- */
  function formCiz() {
    $('ev-form').innerHTML = BOLUM[bolum].form();
    var gs = $('ev-form').getElementsByTagName('input');
    for (var i = 0; i < gs.length; i++) { gs[i].oninput = gs[i].onchange = function () { form[this.getAttribute('data-alan')] = this.value; }; }
  }
  function listeCiz() { $('ev-liste').innerHTML = veri ? BOLUM[bolum].liste() : ''; }
  function sorun(neden) { $('ev-hata').innerHTML = kacis(neden || ''); }

  // sadeceListe: kişi yazarken yazdığı kutu yeniden çizilmesin
  function yukle(sadeceListe) {
    var bu = ++sira;
    KIARA.istek('GET', BOLUM[bolum].yol(), null, function (c) {
      if (bu !== sira || !acikMi() || !c) { return; }
      veri = c;
      listeCiz();
      if (sadeceListe !== true) { formCiz(); }
      if (buguneKay && $('ev-bugun')) { $('ev-ic').scrollTop = Math.max(0, $('ev-bugun').offsetTop - 10); }
      buguneKay = false;
    }, function (neden) { if (bu === sira) { sorun(neden); } });
  }
  // İş bitince listeyi yeniler. temizle: boşaltılacak form alanı.
  function yolla(yol, govde, temizle, dugmesi) {
    if (dugmesi) { dugmesi.disabled = true; }
    var bu = bolum;
    KIARA.istek('POST', '/api/ev/' + yol, govde, function () {
      if (temizle) { form[temizle] = ''; }
      if (bu !== bolum || !acikMi()) { return; }
      sorun('');
      if (temizle === 'is') { form.sira = []; }
      if (temizle === 'yemek') { gun = ''; }
      yukle();
    }, function (neden) {
      if (dugmesi) { dugmesi.disabled = false; }
      if (bu === bolum) { sorun(neden); }
    });
  }

  function basildi(e) {
    var el = e.target;
    while (el && el.id !== 'ev-ic' && !el.getAttribute('data-is')) { el = el.parentNode; }
    if (!el || el.id === 'ev-ic') { return; }
    var is = el.getAttribute('data-is'), d = el.getAttribute('data-d'), p = d.split('/'), i;
    if (is !== 'sil' && silinecek) { silinecek = ''; listeCiz(); }
    switch (is) {
    case 'kime': kime = +d; sorun(''); formCiz(); break;
    case 'hazir': form.mesaj = d; formCiz(); break;
    case 'yolla':
      if (kime < 0) { sorun(T('Kime yollayayım?')); return; }
      yolla('mesaj', { kime: kime, yazi: form.mesaj || '' }, 'mesaj', el);
      break;
    case 'aliskanlikyaz': yolla('aliskanlik', { ad: d }); break;
    case 'aliskanlikekle': yolla('aliskanlik', { ad: form.aliskanlik || '' }, 'aliskanlik', el); break;
    case 'gun': yolla('aliskanlik/' + p[0] + '/gun', { gun: p[1], yapildi: !!p[2] }); break;
    case 'isyaz': form.is = d; formCiz(); break;
    case 'sirala':
      form.sira = form.sira || [];
      i = form.sira.indexOf(+d);
      if (i < 0) { form.sira.push(+d); } else { form.sira.splice(i, 1); }
      formCiz();
      break;
    case 'isekle': yolla('is', { ad: form.is || '', sira: form.sira || [] }, 'is', el); break;
    case 'devret': yolla('is/' + d + '/devret', null, '', el); break;
    case 'sil':
      if (silinecek !== d) { silinecek = d; listeCiz(); return; }
      silinecek = '';
      yolla(bolum + '/' + d + '/sil', null);
      break;
    case 'hafta': hafta = gunEkle(veri.gunler[0].gun, +d); yukle(); break;
    case 'yemekac':
      gun = veri.gunler[+d].gun;
      form.yemek = veri.gunler[+d].ad;
      var adlar = [];
      for (i = 0; i < veri.gunler[+d].malzemeler.length; i++) { adlar.push(veri.gunler[+d].malzemeler[i].ad); }
      form.malzeme = adlar.join(', ');
      formCiz();
      listeCiz();
      $('ev-ic').scrollTop = 0;
      break;
    case 'eski': form.yemek = veri.eskiler[+d].ad; form.malzeme = veri.eskiler[+d].malzemeler.join(', '); formCiz(); break;
    case 'yemekyaz':
      if (!/\S/.test(form.yemek || '')) { sorun(T('bir şey yazmadın')); return; } // boş ad günü siler
      yolla('yemek', { gun: gun, ad: form.yemek, malzemeler: (form.malzeme || '').split(',') }, 'yemek', el);
      break;
    case 'yemeksil': yolla('yemek', { gun: gun, ad: '' }, 'yemek', el); break;
    case 'vazgec': gun = ''; sorun(''); formCiz(); listeCiz(); break;
    case 'eksik':
      i = veri.gunler[+p[0]].malzemeler[+p[1]];
      if (!i.listede) { yolla('yemek/eksik', { ad: i.ad }); }
      break;
    }
  }

  /* ---- Gelen mesajlar ---- */
  var gelen = [], gelenSira = 0, soylenen = {};

  function tazele() {
    var bu = ++gelenSira;
    KIARA.istek('GET', '/api/ev/mesaj/yeni', null, function (c) {
      if (bu !== gelenSira || !c) { return; }
      gelen = c;
      if (acikMi() && bolum === 'mesaj') { yukle(true); }
      bantaBak();
    });
  }
  // Robot mesajı bir kez okur: sunucu ikinci isteği yok sayar.
  function soyle(m) {
    if (soylenen[m.id]) { return; }
    soylenen[m.id] = 1;
    KIARA.istek('POST', '/api/ev/mesaj/' + m.id + '/soyle');
  }
  function goruldu(m) {
    gelenSira++; // yoldaki eski liste onu geri getirmesin
    for (var i = 0; i < gelen.length; i++) { if (gelen[i].id === m.id) { gelen.splice(i, 1); break; } }
    KIARA.istek('POST', '/api/ev/mesaj/' + m.id + '/goruldu', null, tazele);
    bantaBak();
  }
  function bantaBak() {
    var m = gelen[0], goster = !!m && YUZ.mesajBantta() && !KIARA.kisiSeciliyor(); // "Kim geldi?" ekranında başkası okumasın
    $('mesaj-bant').className = goster ? '' : 'gizli';
    if (!goster) { return; }
    $('mesaj-bant').innerHTML = '<b>' + kacis(m.kimden_ad) + ':</b> ' + kacis(m.yazi);
    soyle(m);
  }
  $('mesaj-bant').onclick = function () { if (gelen[0]) { goruldu(gelen[0]); } };
  setInterval(bantaBak, 1000);
  setInterval(function () { // yolladığım görüldü mü
    if (acikMi() && bolum === 'mesaj') { yukle(true); }
  }, 10000);

  return {
    sec: function (b) { bolum = b; },
    ac: function () {
      if (!kurulu) { kurulu = true; $('ev-ic').onclick = basildi; }
      veri = null;
      hafta = gun = silinecek = '';
      form = {};
      $('ev-baslik').innerHTML = T(BASLIK[bolum]);
      sorun('');
      listeCiz();
      formCiz();
      // her gün bakılan bölümlerde liste üstte, ekleme altta
      if (bolum === 'aliskanlik' || bolum === 'is') { $('ev-ic').insertBefore($('ev-liste'), $('ev-form')); } else { $('ev-ic').appendChild($('ev-liste')); }
      $('ev-ic').scrollTop = 0;
      buguneKay = bolum === 'yemek';
      yukle();
      if (bolum === 'mesaj' || bolum === 'is') {
        KIARA.istek('GET', '/api/users', null, function (c) { kisiler = c || []; if (acikMi()) { formCiz(); } });
      }
    },
    tazele: tazele,
    soyle: soyle,
    goruldu: goruldu,
    mesaj: function () { return gelen[0]; }, // görülmeyi bekleyen ilk mesaj
    ben: function (b) { benId = b.id; tazele(); },
    unut: function () {
      sira++; gelenSira++;
      veri = null;
      form = {};
      gelen = [];
      kime = -1;
      if (kurulu) { $('ev-form').innerHTML = $('ev-liste').innerHTML = ''; }
      $('mesaj-bant').className = 'gizli';
    }
  };
})();
