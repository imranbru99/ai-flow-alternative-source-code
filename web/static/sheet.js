(() => {
  const $ = id => document.getElementById(id);
  const make = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text !== undefined) e.textContent = text; return e; };
  const saying = $('saying');
  let sayTimer;
  const say = text => {
    if (!saying) { alert(text); return; }
    saying.textContent = text; saying.hidden = false; clearTimeout(sayTimer); sayTimer = setTimeout(() => { saying.hidden = true; }, 7000);
  };
  // ask sends a request and gives back text of a page or data. Problems come as words.
  const ask = async (url, body, type) => {
    let r;
    try { r = await fetch(url, body === undefined ? {} : { method: 'POST', body, headers: type ? { 'Content-Type': type } : {} }); } catch { throw new Error('The server cannot be reached.'); }
    const json = (r.headers.get('Content-Type') || '').includes('json');
    if (!r.ok && !json && r.status !== 422) throw new Error(r.status === 403 ? 'Your role does not allow this.' : 'This did not work. Load the page again.');
    if (r.redirected && r.url.includes('/login')) { location.href = '/login'; throw new Error('Sign in again.'); }
    if (r.status === 204) return {};
    const data = json ? await r.json() : { html: await r.text() };
    if (!r.ok && json) throw Object.assign(new Error(data.error || 'This did not work.'), { data });
    return data;
  };
  const upload = async file => { // large files travel in pieces
    if (file.size > 60 * 1048576) throw new Error('The file is larger than 60 MB.');
    const name = new URLSearchParams({ name: file.name }), { token } = await ask('/app/uploads', name);
    for (let n = 0, at = 0; at < file.size || n === 0; n++, at += 4194304) await ask(`/app/uploads/${token}/${n}`, file.slice(at, at + 4194304), 'application/octet-stream');
    return token;
  };
  const sendFile = async form => {
    const file = form.querySelector('[type=file]').files[0], data = new URLSearchParams({ part: 1 });
    for (const [k, v] of new FormData(form)) if (typeof v === 'string') data.append(k, v);
    data.set('upload', await upload(file));
    return ask(form.getAttribute('action'), data);
  };
  const board = $('board');
  if (!board) {
    document.addEventListener('submit', async e => {
      const f = e.target;
      if (e.defaultPrevented || !f.matches('[data-upload]')) return;
      e.preventDefault();
      const b = f.querySelector('button'), was = b.textContent;
      b.disabled = true; b.textContent = 'Sending…';
      try {
        const d = await sendFile(f);
        location.href = d.to || f.getAttribute('action').replace(/files$/, 'nodes/' + d.node);
      } catch (x) {
        b.disabled = false; b.textContent = was;
        let p = f.querySelector('.flash'); if (!p) { p = make('p', 'flash bad'); p.setAttribute('role', 'alert'); f.prepend(p); }
        p.textContent = x.message;
      }
    });
    return;
  }

  const id = board.dataset.id, rev = +board.dataset.rev, past = rev >= 0, can = board.dataset.edit === 'true' && !past, me = +board.dataset.me;
  const base = '/app/sheets/' + id, kinds = Object.fromEntries(JSON.parse(board.dataset.kinds).map(k => [k.key, k])), tab = Math.random().toString(36).slice(2, 10);
  const desk = board.querySelector('.desk'), world = $('world'), wires = $('wires'), box = $('nodes'), hands = $('hands'), panel = $('panel'), body = $('p-body'), adder = $('adder');
  const names = { need: 'Not made yet', out: 'Being made', doubt: 'Unclear', failed: 'Failed', bad: 'Has a problem', unset: 'Incomplete', waits: 'Waits' };
  let nodes = {}, els = {}, order = [], view = { x: 40, y: 40, z: 1 }, sel = new Set(), open = '', now = -1, making = null, drag = null, first = true, dirty = false;
  const reduce = matchMedia('(max-width:860px)').matches;

  const place = () => {
    world.style.transform = `translate(${view.x}px,${view.y}px) scale(${view.z})`;
    const g = 24 * view.z, h = 120 * view.z, p = `${view.x}px ${view.y}px`;
    desk.style.backgroundSize = `${h}px ${h}px,${h}px ${h}px,${g}px ${g}px,${g}px ${g}px`; desk.style.backgroundPosition = `${p},${p},${p},${p}`;
    for (const i of hands.children) i.style.scale = 1 / view.z;
  };
  const wide = n => n.kind === 'note' ? 220 : n.takes.length > 2 ? 480 : n.takes.length > 1 ? 380 : n.takes[0] && n.takes[0].val && n.takes[0].val.k === 'table' && n.takes[0].val.cols.length > 2 ? 300 : 240;
  const tall = n => (els[n.id] && els[n.id].offsetHeight) || 160;
  const zoom = (z, cx = desk.clientWidth / 2, cy = desk.clientHeight / 2) => {
    z = Math.min(2, Math.max(.12, z)); view.x = cx - (cx - view.x) * z / view.z; view.y = cy - (cy - view.y) * z / view.z; view.z = z; place();
  };
  const fit = () => {
    if (!order.length) { view = { x: 40, y: 40, z: 1 }; place(); return; }
    let a = 1e9, b = 1e9, c = -1e9, d = -1e9;
    for (const i of order) { const n = nodes[i]; a = Math.min(a, n.x); b = Math.min(b, n.y); c = Math.max(c, n.x + wide(n)); d = Math.max(d, n.y + tall(n)); }
    const w = desk.clientWidth, h = desk.clientHeight, z = Math.min(1.1, Math.max(reduce ? .4 : .12, Math.min((w - 60) / (c - a), (h - 60) / (d - b))));
    view = { z, x: Math.max(30, (w - (c - a) * z) / 2) - a * z, y: Math.max(30, (h - (d - b) * z) / 2) - b * z }; place();
  };
  const show = i => { // moves the view so that a node can be seen
    const n = nodes[i], x = n.x * view.z + view.x, y = n.y * view.z + view.y, w = desk.clientWidth, h = desk.clientHeight;
    if (x < 10 || x + wide(n) * view.z > w - 10) view.x += Math.max(20, (w - wide(n) * view.z) / 2) - x;
    if (y < 10 || y + 120 * view.z > h - 10) view.y += Math.max(20, h / 4) - y;
    place();
  };

  const pic = p => { const i = make('img'); i.src = `/app/pictures/${p}?small=1`; i.alt = ''; i.loading = 'lazy'; i.draggable = false; return i; };
  const value = v => {
    if (v.k === 'text') { const d = make('div', 'tx', v.t); d.dir = 'auto'; return d; }
    if (v.k === 'picture') return pic(v.p);
    const w = make('div'), t = make('table'), h = make('tr');
    v.cols.forEach(c => h.append(make('th', '', c))); t.append(h);
    v.rows.forEach(r => { const tr = make('tr'); r.forEach(c => { const td = make('td'); c.p ? td.append(pic(c.p)) : td.textContent = c.t; tr.append(td); }); t.append(tr); });
    w.append(t); if (v.n > v.rows.length) w.append(make('small', '', `${v.n} rows`));
    return w;
  };
  const chip = s => make('span', 'st s-' + s, names[s] || s);
  const draw = n => {
    const old = els[n.id], e = old || make('div'), text = JSON.stringify({ ...n, x: 0, y: 0 });
    if (old && old.dataset.is === text) { put(n); return false; }
    e.className = 'node k-' + n.kind + (sel.has(n.id) ? ' sel' : ''); e.dataset.is = text; e.dataset.id = n.id; e.tabIndex = 0; e.setAttribute('role', 'button');
    e.setAttribute('aria-label', `${n.title}, ${kinds[n.kind].label}${n.state && n.state !== 'done' ? ', ' + (names[n.state] || n.state) : ''}${n.takes.length > 1 ? `, ${n.takes.length} versions` : ''}`);
    e.style.width = wide(n) + 'px';
    const h = make('header'); h.append(make('b', '', n.title)); if (n.comments) { const c = make('span', 'talk', n.comments); c.title = 'Open comments'; h.append(c); }
    const parts = [h];
    if (n.kind === 'note') { const d = make('div', 't1 tx', n.note); d.dir = 'auto'; parts.push(d); }
    else {
      const k = make('div', 'tk');
      n.takes.forEach(t => {
        const many = n.takes.length > 1, d = make('div', 't1' + (many && !t.chosen ? ' off' : ''));
        if (many) d.append(make('small', '', t.name)); if (t.chosen) { const r = make('i', 'reg'); r.title = 'Chosen'; d.append(r); }
        if (t.state && t.state !== 'done') d.append(chip(t.state));
        if (t.kept) d.append(make('small', '', t.old ? 'Kept, inputs have changed' : 'Kept by hand'));
        if (t.count && t.done < t.count) d.append(make('small', '', `${t.done} of ${t.count} rows`));
        if (t.val) d.append(value(t.val)); else if (t.say) d.append(make('div', 'say', t.say));
        k.append(d);
      });
      parts.push(k);
      if (can) { const p = make('span', 'port'); p.title = 'Drag to another node'; parts.push(p); }
    }
    e.replaceChildren(...parts);
    if (!old) { box.append(e); els[n.id] = e; }
    put(n);
    return true;
  };
  const put = n => { if (drag && drag.kind === 'nodes' && drag.start[n.id]) return; const s = els[n.id].style; s.left = n.x + 'px'; s.top = n.y + 'px'; };
  const line = (a, b, cls) => {
    const x1 = a.x + wide(a), y1 = a.y + 20, x2 = b.x, y2 = b.y + 20, k = Math.max(40, Math.abs(x2 - x1) / 2.4), p = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    p.setAttribute('d', `M${x1} ${y1}C${x1 + k} ${y1} ${x2 - k} ${y2} ${x2} ${y2}`); if (cls) p.setAttribute('class', cls); return p;
  };
  let wireDue = 0;
  const wire = () => {
    if (wireDue) return;
    wireDue = requestAnimationFrame(() => {
      wireDue = 0;
      const out = [];
      for (const i of order) {
        const n = nodes[i], lit = s => sel.has(i) || sel.has(s) ? ' lit' : '';
        for (const s of new Set(Object.values(n.in || {}))) if (nodes[s]) out.push(line(nodes[s], n, lit(s)));
        if (n.each && nodes[n.each]) out.push(line(nodes[n.each], n, 'each' + lit(n.each)));
      }
      wires.replaceChildren(...out);
    });
  };

  let loading = false, again = false;
  const load = async () => {
    if (loading) { again = true; return; }
    loading = true;
    try {
      const s = await ask(base + '/state' + (past ? '?rev=' + rev : ''));
      now = s.rev; making = s.making;
      const next = {}; s.nodes.forEach(n => { next[n.id] = n; });
      for (const i in els) if (!next[i]) { els[i].remove(); delete els[i]; sel.delete(i); }
      const fresh = {};
      nodes = next; order = s.nodes.map(n => n.id);
      s.nodes.forEach(n => { fresh[n.id] = draw(n); });
      $('hint').hidden = order.length > 0; $('hint').textContent = can ? 'Add the first node, or drop a file here.' : 'This sheet is empty.';
      if ($('need')) { $('need').textContent = making ? ': at work' : s.need ? ` (${s.need})` : ''; }
      if (s.stuck) say(s.stuck);
      if (first) { first = false; fit(); const want = board.dataset.node; if (want && nodes[want]) { pick([want]); show(want); inspect(want); } }
      else if (open && !nodes[open] && open !== '?') close();
      else if (open && fresh[open] && !dirty) inspect(open, '', true);
      wire();
      if (past && s.nodes.some(n => n.state === 'need' && !kinds[n.kind].model)) setTimeout(load, 1500);
    } catch (x) { say(x.message); }
    loading = false;
    if (again) { again = false; load(); }
  };
  let due;
  const soon = () => { clearTimeout(due); due = setTimeout(load, 120); };

  const pick = (list, add) => {
    if (!add) sel.clear(); list.forEach(i => add && sel.has(i) ? sel.delete(i) : sel.add(i));
    for (const i in els) els[i].classList.toggle('sel', sel.has(i));
    if ($('b-part')) $('b-part').hidden = sel.size < 2;
    wire();
  };
  const ops = async list => {
    try { await ask(base + '/ops', JSON.stringify({ ops: list }), 'application/json'); return true; } catch (x) { say(x.message); load(); return false; }
  };

  // The panel shows the same page that works without a canvas.
  const fill = html => {
    body.innerHTML = html; dirty = false;
    const f = body.querySelector('.sets'); if (f) f.addEventListener('input', () => { dirty = true; });
  };
  let turn = 0;
  const inspect = async (i, more = '', quiet) => {
    const mine = ++turn, top = panel.scrollTop, act = document.activeElement;
    if (quiet && body.contains(act) && act.matches('textarea,input')) return;
    try {
      const d = await ask(`${base}/nodes/${i}?part=1${past ? '&rev=' + rev : ''}${more}`);
      if (mine !== turn) return;
      open = i; panel.hidden = false; fill(d.html); panel.scrollTop = quiet ? top : 0;
      if (!quiet && !more) { panel.tabIndex = -1; panel.focus({ preventScroll: true }); }
    } catch (x) { say(x.message); }
  };
  const close = () => { if (dirty && !confirm('Close without saving your changes?')) return false; const was = open; turn++; open = ''; dirty = false; panel.hidden = true; if (els[was]) els[was].focus({ preventScroll: true }); return true; };
  const look = i => { if (i === open) return; if (dirty && !confirm('Leave without saving your changes?')) return; dirty = false; inspect(i); };
  $('p-close').onclick = close;
  const planned = async node => { try { const d = await ask(`${base}/plan?part=1${node ? '&node=' + node : ''}`); turn++; open = '?'; panel.hidden = false; fill(d.html); panel.scrollTop = 0; panel.tabIndex = -1; panel.focus({ preventScroll: true }); } catch (x) { say(x.message); } };
  body.addEventListener('click', e => {
    const a = e.target.closest('a[data-part]'); if (!a || e.ctrlKey || e.metaKey) return;
    e.preventDefault();
    const u = new URL(a.href), m = u.pathname.match(/nodes\/(\w+)$/);
    if (u.pathname.endsWith('/plan')) planned(u.searchParams.get('node'));
    else if (m) { if (m[1] !== open) { pick([m[1]]); if (nodes[m[1]]) show(m[1]); } dirty = false; u.searchParams.delete('rev'); inspect(m[1], u.search ? '&' + u.searchParams : ''); }
  });
  document.addEventListener('submit', async e => {
    const f = e.target;
    if (e.defaultPrevented || !body.contains(f)) return;
    e.preventDefault();
    const b = e.submitter; if (b) b.disabled = true;
    try {
      if (f.matches('[data-upload]')) { await sendFile(f); dirty = false; await inspect(open, '', true); }
      else {
        const data = new URLSearchParams(new FormData(f)); data.set('part', '1');
        const top = panel.scrollTop, d = await ask(f.getAttribute('action') || base, data);
        if (d.gone) { dirty = false; close(); say('Removed. Undo brings it back.'); }
        else if (d.making) { dirty = false; close(); say('The models are at work. You can go on meanwhile.'); }
        else if (d.html) { fill(d.html); panel.scrollTop = body.querySelector('.flash') ? 0 : top; }
      }
      soon();
    } catch (x) { say(x.message); }
    if (b) b.disabled = false;
  });

  // pointers
  const at = e => { const r = desk.getBoundingClientRect(); return [e.clientX - r.left, e.clientY - r.top]; };
  const inWorld = (x, y) => [Math.round((x - view.x) / view.z), Math.round((y - view.y) / view.z)];
  const fingers = new Map();
  let pinch = 0;
  desk.addEventListener('pointerdown', e => {
    if (adder.contains(e.target)) return;
    if (!adder.hidden) hideAdder();
    fingers.set(e.pointerId, at(e));
    if (fingers.size === 2) { const [a, b] = [...fingers.values()]; pinch = Math.hypot(a[0] - b[0], a[1] - b[1]); putBack(); drag = null; return; }
    if (e.button > 1) return;
    const n = e.target.closest('.node'), [x, y] = at(e);
    if (n && e.target.closest('.port')) { drag = { kind: 'link', from: n.dataset.id, x, y }; }
    else if (n && e.button === 0) {
      const i = n.dataset.id; if (!sel.has(i) && !e.shiftKey) pick([i]);
      drag = { kind: 'nodes', id: i, x, y, shift: e.shiftKey, moved: false, start: {} };
      if (can && (sel.has(i))) sel.forEach(s => { drag.start[s] = [nodes[s].x, nodes[s].y]; });
    } else if (e.shiftKey && can) { drag = { kind: 'lasso', x, y }; }
    else drag = { kind: 'pan', x, y, vx: view.x, vy: view.y, moved: false };
    desk.classList.toggle('hold', drag.kind === 'pan'); desk.setPointerCapture(e.pointerId);
  });
  const putBack = () => { if (drag && drag.kind === 'nodes') for (const i in drag.start) { [nodes[i].x, nodes[i].y] = drag.start[i]; const s = els[i].style; s.left = nodes[i].x + 'px'; s.top = nodes[i].y + 'px'; } };
  let aim = null, told = 0;
  desk.addEventListener('pointermove', e => {
    const [x, y] = at(e);
    if (fingers.has(e.pointerId)) fingers.set(e.pointerId, [x, y]);
    if (fingers.size === 2) { const [a, b] = [...fingers.values()], d = Math.hypot(a[0] - b[0], a[1] - b[1]); zoom(view.z * d / pinch, (a[0] + b[0]) / 2, (a[1] + b[1]) / 2); pinch = d; return; }
    if (!past && Date.now() - told > 90 && document.visibilityState === 'visible') { told = Date.now(); const [wx, wy] = inWorld(x, y); fetch(base + '/at', { method: 'POST', body: new URLSearchParams({ xy: wx + ',' + wy, tab, node: open === '?' ? '' : open }) }).catch(() => {}); }
    if (!drag) return;
    const dx = x - drag.x, dy = y - drag.y;
    if (Math.hypot(dx, dy) > 4) drag.moved = true;
    if (!drag.moved) return;
    if (drag.kind === 'pan') { view.x = drag.vx + dx; view.y = drag.vy + dy; place(); }
    else if (drag.kind === 'nodes') { for (const i in drag.start) if (nodes[i]) { nodes[i].x = Math.round(drag.start[i][0] + dx / view.z); nodes[i].y = Math.round(drag.start[i][1] + dy / view.z); const s = els[i].style; s.left = nodes[i].x + 'px'; s.top = nodes[i].y + 'px'; } wire(); }
    else if (drag.kind === 'lasso') { const l = $('lasso').style; $('lasso').hidden = false; l.left = Math.min(x, drag.x) + 'px'; l.top = Math.min(y, drag.y) + 'px'; l.width = Math.abs(dx) + 'px'; l.height = Math.abs(dy) + 'px'; }
    else if (drag.kind === 'link') {
      const [wx, wy] = inWorld(x, y); if (drag.line) drag.line.remove(); drag.line = line(nodes[drag.from], { x: wx, y: wy - 20 }, 'lit'); wires.append(drag.line);
      const t = under(e); if (aim && aim !== t) aim.classList.remove('aim'); aim = t; if (t) t.classList.add('aim');
    }
  });
  const under = e => { const t = document.elementFromPoint(e.clientX, e.clientY), n = t && t.closest('.node'); return n && n.dataset.id !== (drag && drag.from) ? n : null; };
  const done = e => {
    fingers.delete(e.pointerId); desk.classList.remove('hold');
    const d = drag; drag = null; if (!d) return;
    if (e.type === 'pointercancel') { drag = d; putBack(); drag = null; wire(); $('lasso').hidden = true; return; }
    const [x, y] = at(e);
    if (d.kind === 'nodes') {
      if (!d.moved) { d.shift ? pick([d.id], true) : (pick([d.id]), look(d.id)); return; }
      const list = Object.keys(d.start).filter(i => nodes[i]).map(i => ({ do: 'move', id: i, x: Math.round(d.start[i][0] + (x - d.x) / view.z), y: Math.round(d.start[i][1] + (y - d.y) / view.z) })); // others may have moved it meanwhile; the later place stands
      list.forEach(o => { nodes[o.id].x = o.x; nodes[o.id].y = o.y; put(nodes[o.id]); });
      if (list.length) ops(list);
    } else if (d.kind === 'pan' && !d.moved) pick([]);
    else if (d.kind === 'lasso') {
      $('lasso').hidden = true; const a = inWorld(Math.min(x, d.x), Math.min(y, d.y)), b = inWorld(Math.max(x, d.x), Math.max(y, d.y));
      pick(order.filter(i => { const n = nodes[i]; return n.x < b[0] && n.x + wide(n) > a[0] && n.y < b[1] && n.y + tall(n) > a[1]; }));
    } else if (d.kind === 'link') { if (d.line) d.line.remove(); if (aim) aim.classList.remove('aim'); aim = null; const t = under(e); if (t) link(d.from, t.dataset.id, x, y); }
  };
  desk.addEventListener('pointerup', done); desk.addEventListener('pointercancel', done);
  desk.addEventListener('wheel', e => {
    if (adder.contains(e.target)) return;
    e.preventDefault();
    if (e.ctrlKey || e.metaKey) { const [x, y] = at(e); zoom(view.z * Math.exp(-e.deltaY / 300), x, y); } else { view.x -= e.shiftKey ? e.deltaY : e.deltaX; view.y -= e.shiftKey ? 0 : e.deltaY; place(); }
  }, { passive: false });
  desk.addEventListener('scroll', () => { desk.scrollLeft = desk.scrollTop = 0; });

  // linking
  const gives = i => { const k = kinds[nodes[i].kind].gives, t = nodes[i].takes.find(t => t.val); if (t) return t.val.k; return nodes[i].each ? 'table' : k; };
  const nameFor = (i, used) => { let s = nodes[i].title.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, ' ').trim().split(' ').slice(0, 2).join('_') || 'input'; s = [...s].slice(0, 30).join(''); let r = s; for (let k = 1; ['each', 'picture', 'table', 'text'].includes(r) || (used[r] && used[r] !== i); k++) r = s + '_' + k; return r; };
  const link = (a, b, x, y) => {
    const n = nodes[b], k = kinds[n.kind], g = gives(a), list = [];
    k.ports.forEach(p => { if (g === 'any' || p.takes.includes(g)) list.push([p.label + (n.in && n.in[p.key] ? ' (instead of the present one)' : ''), p.key]); });
    if (k.rows && (g === 'table' || g === 'any')) list.push(['One result for each row' + (n.each ? ' (instead of the present table)' : ''), 'each']);
    if (k.free) list.push(['As a named input', '']);
    if (!list.length) { say(`“${n.title}” cannot use this.`); return; }
    const go = async key => { hideAdder(); const was = key === 'each' ? n.each || '' : (n.in && n.in[key]) || ''; if (await ops([{ do: 'link', id: b, key, to: a, was }]) && k.free && !k.ports.some(p => p.key === key) && key !== 'each' && n.kind !== 'choose' && n.kind !== 'part') say(`Write {{${key}}} in the text of “${n.title}” to use it.`); if (open === b && !dirty) inspect(b, '', true); };
    if (list.length === 1 && list[0][1] && !(n.in && n.in[list[0][1]])) { go(list[0][1]); return; }
    adder.replaceChildren(make('h3', '', `“${nodes[a].title}” goes into “${n.title}”`));
    list.forEach(([label, key]) => {
      if (key) { const o = make('button', 'k', label); o.type = 'button'; o.onclick = () => go(key); adder.append(o); return; }
      const f = make('form', 'row'), i = make('input'), o = make('button', 'btn small', 'Use this name'); i.value = nameFor(a, n.in || {}); i.maxLength = 40; i.setAttribute('aria-label', 'Name of the input'); i.style.width = '170px';
      f.onsubmit = e => { e.preventDefault(); if (i.value.trim()) go(i.value.trim()); }; f.append(i, o); adder.append(make('h3', '', label), f);
    });
    popAdder(Math.min(x, desk.clientWidth - 350), Math.min(y, Math.max(12, desk.clientHeight - 230)));
  };
  const popAdder = (x = 12, y = 12) => { adder.style.left = Math.max(12, x) + 'px'; adder.style.top = Math.max(12, y) + 'px'; adder.hidden = false; const b = adder.querySelector('button,input'); if (b) b.focus(); };
  const hideAdder = () => { adder.hidden = true; if ($('b-add')) $('b-add').setAttribute('aria-expanded', 'false'); };

  if (can) {
    const fresh = () => 'n' + [...crypto.getRandomValues(new Uint8Array(5))].map(b => b.toString(16).padStart(2, '0')).join('');
    const add = async (kind, title, set) => {
      const i = fresh(), [x, y] = inWorld(desk.clientWidth / 2 - 120, desk.clientHeight / 3), shift = order.filter(o => Math.abs(nodes[o].x - x) < 30 && Math.abs(nodes[o].y - y) < 30).length * 34;
      hideAdder();
      if (await ops([{ do: 'add', node: { id: i, kind, title, x: x + shift, y: y + shift, set, takes: [{ id: 'a1' }], chosen: 'a1' } }])) { await load(); if (nodes[i]) { pick([i]); inspect(i); } }
    };
    $('b-add').onclick = async () => {
      if (!adder.hidden) { hideAdder(); return; }
      adder.replaceChildren();
      const f = make('label', 'btn small ghost', 'Upload a file'), up = make('input'); up.type = 'file'; up.hidden = true; up.onchange = () => { hideAdder(); drop(up.files); }; f.append(up); f.tabIndex = 0; f.onkeydown = e => { if (e.key === 'Enter' || e.key === ' ') up.click(); }; adder.append(f);
      let group = '';
      Object.values(kinds).forEach(k => {
        if (k.key === 'part') return;
        if (k.group !== group) adder.append(make('h3', '', group = k.group));
        const b = make('button', 'k', k.label); b.type = 'button'; b.append(make('small', '', k.does)); b.onclick = () => add(k.key, k.label); adder.append(b);
      });
      popAdder(); $('b-add').setAttribute('aria-expanded', 'true');
      try {
        const doc = new DOMParser().parseFromString((await ask(base + '/list')).html, 'text/html'), ps = [...doc.querySelectorAll('[name=partid] option')].filter(o => o.value);
        if (ps.length && !adder.hidden) { adder.append(make('h3', '', 'Your parts')); ps.forEach(o => { const b = make('button', 'k', o.textContent); b.type = 'button'; b.onclick = async () => { hideAdder(); const r = await fetch(base + '/nodes', { method: 'POST', body: new URLSearchParams({ kind: 'part', partid: o.value }) }), i = r.url.split('/').pop(); await load(); if (nodes[i]) { pick([i]); show(i); inspect(i); } }; adder.append(b); }); }
      } catch { /* the list of parts is only an addition */ }
    };
    $('b-make').onclick = () => { if (making) location.href = '/app/makings/' + making.id; else planned(''); };
    $('b-part').onclick = () => { location.href = '/app/parts/build?sheet=' + id + [...sel].map(i => '&n=' + i).join(''); };
    const step = async w => { try { await ask(`${base}/${w}`, new URLSearchParams()); dirty = false; await load(); if (open && open !== '?' && nodes[open]) inspect(open, '', true); say(w === 'undo' ? 'Your last step is taken back.' : 'Done again.'); } catch (x) { say(x.message); } };
    $('b-undo').onclick = () => step('undo'); $('b-redo').onclick = () => step('redo');
    const drop = async files => { for (const f of files) { say(`Sending ${f.name}…`); try { const d = await ask(base + '/files', new URLSearchParams({ part: 1, upload: await upload(f) })); await load(); say('The file is on the sheet.'); if (nodes[d.node]) { pick([d.node]); show(d.node); } } catch (x) { say(x.message); } } };
    desk.addEventListener('dragover', e => e.preventDefault()); desk.addEventListener('drop', e => { e.preventDefault(); drop(e.dataTransfer.files); });
    addEventListener('keydown', e => {
      if (e.target.closest('input,textarea,select,[contenteditable]')) return;
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'z') { e.preventDefault(); step(e.shiftKey ? 'redo' : 'undo'); }
    });
    let moveTimer, held = {};
    box.addEventListener('keydown', e => {
      const i = e.target.dataset.id; if (!i) return;
      const by = { ArrowLeft: [-24, 0], ArrowRight: [24, 0], ArrowUp: [0, -24], ArrowDown: [0, 24] }[e.key];
      if (by && e.altKey) {
        e.preventDefault(); const list = sel.has(i) ? [...sel] : [i];
        list.forEach(s => { nodes[s].x += by[0]; nodes[s].y += by[1]; put(nodes[s]); held[s] = 1; }); wire(); show(i);
        clearTimeout(moveTimer); moveTimer = setTimeout(() => { const l = Object.keys(held).filter(s => nodes[s]).map(s => ({ do: 'move', id: s, x: nodes[s].x, y: nodes[s].y })); held = {}; ops(l); }, 500);
      }
      if (e.key === 'Delete' || e.key === 'Backspace') { e.preventDefault(); const list = sel.has(i) ? [...sel] : [i]; ops(list.map(s => ({ do: 'remove', id: s }))).then(ok => { if (ok) { load(); say(`Removed ${list.length === 1 ? 'one node' : list.length + ' nodes'}. Undo brings ${list.length === 1 ? 'it' : 'them'} back.`); } }); }
    });
  }
  box.addEventListener('focusin', e => { const i = e.target.dataset.id; if (i && e.target.matches(':focus-visible')) { pick([i]); show(i); } });
  box.addEventListener('keydown', e => { if ((e.key === 'Enter' || e.key === ' ') && e.target.dataset.id) { e.preventDefault(); pick([e.target.dataset.id]); look(e.target.dataset.id); } });
  addEventListener('keydown', e => { if (e.key === 'Escape') { if (!adder.hidden) hideAdder(); else if (open) close(); } });
  addEventListener('beforeunload', e => { if (dirty) e.preventDefault(); });
  $('z-in').onclick = () => zoom(view.z * 1.25); $('z-out').onclick = () => zoom(view.z / 1.25); $('z-fit').onclick = fit;

  // the others
  if (window.live && !past) {
    let opened = false;
    live.addEventListener('open', () => { if (opened) load(); opened = true; });
    live.addEventListener('sheet', e => {
      const d = JSON.parse(e.data); if (String(d.id) !== id) return;
      if (d.only && d.rev === now + 1 && (d.moves || []).length) { now = d.rev; d.moves.forEach(m => { const n = nodes[m.id]; if (n) { n.x = m.x || 0; n.y = m.y || 0; put(n); } }); wire(); return; }
      soon();
    });
    const seen = {};
    live.addEventListener('hand', e => {
      const d = JSON.parse(e.data); if (String(d.id) !== id || d.tab === tab) return;
      const colour = ['#0b6580', '#7a3e9d', '#2f6b2f', '#a8480a', '#1f4e9c'][d.by % 5];
      let h = seen[d.tab]; if (!h) { h = seen[d.tab] = { i: make('i'), p: make('span') }; h.i.style.background = h.p.style.background = colour; hands.append(h.i); $('people').append(h.p); }
      h.i.textContent = d.name; h.p.textContent = d.name + (d.node && nodes[d.node] ? ' at ' + nodes[d.node].title : ''); h.i.style.left = d.x + 'px'; h.i.style.top = d.y + 'px'; h.i.style.scale = 1 / view.z;
      clearTimeout(h.t); h.t = setTimeout(() => { h.i.remove(); h.p.remove(); delete seen[d.tab]; }, 9000);
    });
  }
  document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible') soon(); });
  place(); load();
})();
