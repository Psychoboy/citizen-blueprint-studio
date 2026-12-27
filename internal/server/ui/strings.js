const el = (tag, props = {}, ...children) => {
  const node = Object.assign(document.createElement(tag), props);
  node.append(...children);
  return node;
};
const toScreen = (text) => text.replaceAll('\\n', '\n');
const toGame = (text) => text.replaceAll('\n', '\\n');
const plural = (n, word) => `${n.toLocaleString()} ${word}${n === 1 ? '' : 's'}`;

let channel = '';
let searchRun = 0;
let shown = 0;
let backups = [];
const unsaved = new Map();

const call = (method, path, body) => api(method, `/api/channels/${encodeURIComponent(channel)}/${path}`, body);

function pickChannel() {
  const list = current?.channels ?? [];
  if (!list.some((c) => c.id === channel)) channel = list[0]?.id ?? '';
  $('channelPick').replaceChildren(...list.map((c) => new Option(c.name, c.id, false, c.id === channel)));
  if (!channel) say($('pending'), 'Add your game on the Config page first.');
  return channel;
}

function showState(s) {
  backups = s.backups;
  let text = s.pending ? `${plural(s.pending, 'change')} ready to apply` : 'The game is up to date';
  if (s.unknown) text += `. ${plural(s.unknown, 'change')} for text this version of the game no longer has`;
  if (s.problem) text += `. ${s.problem}`;
  say($('pending'), text, !!s.problem);
  showExamples(s.examples);
  $('applyNow').disabled = !s.pending;
  $('otherBox').hidden = !s.other;
  $('oldFile').hidden = !s.missing;
  $('uninstall').disabled = s.file === 'none';
}

async function refresh() {
  try {
    showState(await call('GET', 'editor'));
  } catch (e) {
    say($('pending'), e.message, true);
  }
}

async function search(more = false) {
  const mine = ++searchRun;
  await flush();
  if (mine !== searchRun) return;
  if (!more) shown = 0;
  if (!shown && !$('rows').children.length) say($('found'), 'Reading game text...');
  const params = new URLSearchParams({ q: $('search').value, filter: $('filter').value, offset: shown });
  try {
    const page = await call('GET', `strings?${params}`);
    if (mine !== searchRun) return;
    if (!more) $('rows').replaceChildren();
    $('rows').append(...page.rows.map(drawRow));
    shown += page.rows.length;
    say($('found'), page.total ? plural(page.total, 'string') : 'Nothing matches');
    $('more').hidden = shown >= page.total;
  } catch (e) {
    if (mine === searchRun) say($('found'), e.message, true);
  }
}

// flush saves everything typed so far and reports whether it all worked.
async function flush() {
  const results = await Promise.all([...unsaved.values()].map((save) => save()));
  return await flushInfo() !== false && results.every(Boolean);
}

function drawRow(row) {
  const input = el('textarea', { rows: 1, spellcheck: false, disabled: !row.exists });
  input.setAttribute('aria-label', `Text for ${row.key}`);
  const undo = el('button', { type: 'button', textContent: 'Undo', title: 'Remove my change' });
  const status = el('div', { className: 'status' });
  status.setAttribute('role', 'status');
  const was = el('div', { className: 'was' });
  const box = el('div', { className: 'row' }, el('code', { textContent: row.key }), input, undo, status, was);
  const base = toScreen(row.base);
  let saved = toScreen(row.edit ?? row.base);
  let timer;
  let queue = Promise.resolve(true);

  const show = (edited) => {
    box.classList.toggle('edited', edited);
    was.textContent = `Before: ${base}`;
  };
  const fit = () => {
    input.style.height = '';
    if (document.activeElement === input) input.style.height = `${Math.min(input.scrollHeight + 2, innerHeight / 2)}px`;
  };
  const save = () => {
    clearTimeout(timer);
    queue = queue.then(async () => {
      const text = input.value;
      if (text === saved) { unsaved.delete(box); return true; }
      try {
        const r = await call('PUT', 'strings', { key: row.key, value: text === '' ? null : toGame(text) });
        saved = text;
        if (input.value === text) unsaved.delete(box);
        show(r.row.edit !== null);
        say(status, r.warnings?.join(' ') ?? '', true);
        refresh();
        return true;
      } catch (e) {
        say(status, `Not saved: ${e.message}`, true);
        return false;
      }
    });
    return queue;
  };
  input.value = saved;
  input.oninput = () => {
    unsaved.set(box, save);
    clearTimeout(timer);
    timer = setTimeout(save, 500);
    fit();
  };
  input.onfocus = fit;
  input.onblur = async () => {
    fit();
    input.scrollTop = 0;
    if (unsaved.has(box)) await save();
    if (input.value === '' && document.activeElement !== input) input.value = saved = base;
  };
  undo.onclick = async () => {
    if (row.exists) {
      input.value = base;
      if (await save()) say(status, '');
    } else {
      try {
        await call('PUT', 'strings', { key: row.key, value: null });
        box.remove();
        refresh();
      } catch (e) {
        say(status, e.message, true);
      }
    }
  };
  show(row.edit !== null);
  if (!row.exists) say(status, 'This version of the game no longer has this text.');
  return box;
}

let typing;
$('search').oninput = () => { clearTimeout(typing); typing = setTimeout(() => search(), 120); };
$('filter').onchange = () => search();
$('channelPick').onchange = async () => {
  if (!await flush()) { $('channelPick').value = channel; return; }
  channel = $('channelPick').value;
  $('rows').replaceChildren();
  say($('bpNote'), '');
  pages[page]();
  refresh();
};
$('more').onclick = () => search(true);
addEventListener('beforeunload', (e) => { if (unsaved.size) { flush(); e.preventDefault(); } });

let token = '';
function showPreview(p) {
  token = p.token;
  say($('reviewText'), p.total ? `${plural(p.total, 'string')} will change in the game.` : 'Nothing to apply. The game already has exactly this text.');
  $('removed').hidden = !p.removed;
  $('removed').textContent = `Warning: ${plural(p.removed, 'string')} will lose what other programs added, such as item tags and blueprint lists. You can get it back from Backups.`;
  $('apply').textContent = p.removed ? 'Remove other text and apply' : 'Apply to game';
  $('changes').replaceChildren(...p.rows.map((c) => el('div', { className: 'change' },
    el('code', { textContent: c.key }), el('del', { textContent: toScreen(c.from) }), el('ins', { textContent: toScreen(c.to) }))));
  if (p.total > p.rows.length) $('changes').append(el('p', { className: 'hint', textContent: `and ${(p.total - p.rows.length).toLocaleString()} more` }));
  $('apply').disabled = !p.total;
}

async function attempt(errorBox, buttons, work) {
  say(errorBox, '');
  buttons.forEach((b) => { b.disabled = true; });
  try {
    await work();
    return true;
  } catch (e) {
    say(errorBox, e.message, true);
    return false;
  } finally {
    buttons.forEach((b) => { b.disabled = false; });
  }
}

async function preview(work) {
  $('apply').disabled = true;
  try {
    showPreview(await work());
    say($('reviewError'), '');
  } catch (e) {
    say($('reviewError'), e.message, true);
  }
}
const radios = [...document.querySelectorAll('[name=drop]')];
$('review').onclick = async () => {
  if (!await flush()) return say($('pending'), 'Something could not be saved. Look for the red note on this page.', true);
  radios[0].checked = true;
  $('removed').hidden = true;
  $('changes').replaceChildren();
  say($('reviewText'), 'Comparing...');
  $('reviewBox').showModal();
  preview(() => call('PUT', 'drop', { drop: false }));
};
for (const radio of radios) radio.onchange = () => preview(() => call('PUT', 'drop', { drop: radio.value === 'true' }));
let applied = false;
$('reviewBox').onclose = () => {
  if (!applied) call('PUT', 'drop', { drop: false }).then(refresh, () => {});
  applied = false;
};

async function applyChanges(using) {
  showState(await call('POST', 'apply', { token: using }));
  if (page === 'strings') search();
  return 'Applied. Restart the game if it is running.';
}
$('apply').onclick = async () => {
  let done;
  if (await attempt($('reviewError'), [$('apply')], async () => { done = await applyChanges(token); })) {
    applied = true;
    $('reviewBox').close();
    say($('pending'), done);
  }
};
$('applyNow').onclick = async () => {
  $('applyNow').disabled = true;
  if (!await flush()) return say($('pending'), 'Something could not be saved. Look for the red note on this page.', true);
  say($('pending'), 'Applying...');
  try {
    const p = await call('PUT', 'drop', { drop: false });
    say($('pending'), p.total ? await applyChanges(p.token) : 'The game is up to date');
  } catch (e) {
    say($('pending'), e.message, true);
    $('applyNow').disabled = false;
  }
};

function drawBackups() {
  $('backupList').replaceChildren(...backups.map((b, i) => {
    const button = el('button', { type: 'button', textContent: 'Restore' });
    button.onclick = () => change([button], 'restore', { name: b.name });
    const note = i === backups.length - 1 ? ' (oldest, always kept)' : '';
    return el('div', { className: 'bar backup' }, el('span', { textContent: `${new Date(b.time).toLocaleString()}, ${(b.size / 1e6).toFixed(1)} MB${note}` }), button);
  }));
  if (!backups.length) $('backupList').textContent = 'No backups yet. One is made each time the game file changes.';
}
async function change(buttons, path, body) {
  if (await attempt($('backupError'), buttons, async () => showState(await call('POST', path, body)))) {
    drawBackups();
    search();
  }
}
$('backups').onclick = () => { say($('backupError'), ''); drawBackups(); $('backupBox').showModal(); };
$('uninstall').onclick = () => {
  if (confirm("Remove the game's language file? It is backed up first, and your own changes stay saved in this app.")) change([$('uninstall')], 'uninstall', {});
};
for (const b of document.querySelectorAll('dialog .close')) b.onclick = () => b.closest('dialog').close();
