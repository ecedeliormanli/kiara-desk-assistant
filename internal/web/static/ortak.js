/* Bütün sayfa parçalarının kullandığı iki küçük yardımcı. İlk bu yüklenir. ES5. */
function $(id) { return document.getElementById(id); }

// Metni HTML içine güvenle koyar: başkasının yazdığı görev ya da mail başlığı kod olamasın.
function kacis(s) {
  return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

// Yazı alanı yazdıkça aşağı doğru büyür, yazılanın hepsi görünür. enter: Enter'a basılınca (yeni satır açılmaz).
function buyuyenAlan(el, enter) {
  function boyla() {
    el.style.height = 'auto';
    el.style.height = (el.scrollHeight + el.offsetHeight - el.clientHeight) + 'px';
  }
  el.addEventListener('input', boyla, false);
  el.onkeydown = function (e) { if (e.keyCode === 13) { e.preventDefault(); enter(); } };
  boyla();
  return boyla;
}
