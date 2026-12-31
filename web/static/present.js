(() => {
  const box = document.getElementById('pages'), all = [...box.children];
  const go = d => {
    const now = all.findIndex(s => s.offsetTop - box.offsetTop >= box.scrollTop - 8), to = Math.max(0, Math.min(all.length - 1, now + d));
    box.scrollTo({ top: all[to].offsetTop - box.offsetTop });
  };
  addEventListener('keydown', e => {
    if (e.target.closest('input,textarea,select,button,a') && e.key !== 'PageDown' && e.key !== 'PageUp') return;
    if (['ArrowRight', 'ArrowDown', 'PageDown', ' '].includes(e.key)) { e.preventDefault(); go(1); }
    if (['ArrowLeft', 'ArrowUp', 'PageUp'].includes(e.key)) { e.preventDefault(); go(-1); }
  });
})();
