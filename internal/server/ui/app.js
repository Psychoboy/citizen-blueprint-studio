const $ = (id) => document.getElementById(id);
const form = $('settings');
let languages = new Set();

async function api(method, path, body) {
  let res;
  try {
    res = await fetch(path, { method, body: body && JSON.stringify(body) });
  } catch {
    throw new Error('The app is not running. Start it, then reload this page.');
  }
  const data = await res.json();
  if (!res.ok) throw new Error(data.error);
  return data;
}

function say(el, text, bad = false) {
  el.textContent = text;
  el.classList.toggle('bad', bad);
}

function setDirty(dirty) {
  $('save').disabled = !dirty;
  $('detect').disabled = dirty;
  for (const b of document.querySelectorAll('[name=check]')) b.disabled = dirty;
}

function showLanguages(selected) {
  languages.add(selected);
  $('language').replaceChildren(...[...languages].sort().map((l) => new Option(l.replaceAll('_', ' '), l, false, l === selected)));
}

function addChannel(c) {
  const box = $('channel').content.cloneNode(true).firstElementChild;
  const field = (name) => box.querySelector(`[name=${name}]`);
  const status = box.querySelector('.status');
  box.dataset.id = c.id;
  field('name').value = c.name;
  field('path').value = c.path;
  field('separate').checked = !c.live;
  say(status, c.problem || (c.build ? `${c.build.branch}, build ${c.build.id}` : ''), !!c.problem);
  field('remove').onclick = () => { box.remove(); setDirty(true); };
  field('check').onclick = async () => {
    field('check').disabled = true;
    say(status, 'Reading game text...');
    try {
      const r = await api('POST', `/api/channels/${encodeURIComponent(c.id)}/check`);
      r.languages.forEach((l) => languages.add(l));
      showLanguages($('language').value);
      say(status, `Build ${c.build?.id}: ${r.strings.toLocaleString()} strings and ${r.missions.toLocaleString()} missions, read in ${(r.millis / 1000).toFixed(1)} s${r.problem && `. ${r.problem}`}`, !!r.problem);
    } catch (e) {
      say(status, e.message, true);
    }
    field('check').disabled = !$('save').disabled;
  };
  $('channels').append(box);
  return box;
}

let current;

function show(state) {
  current = state;
  $('version').textContent = state.version;
  $('version').hidden = !state.version;
  $('channels').replaceChildren();
  state.channels.forEach(addChannel);
  if (!state.channels.length) $('channels').textContent = 'No games found yet. Add a channel and enter its game folder.';
  $('dataDir').value = state.dataDir;
  $('autoUpdate').checked = state.autoUpdate;
  $('askUpdate').checked = state.askUpdate;
  $('gameFolders').value = state.gameFolders.join('\n');
  showLanguages(state.language);
  setDirty(false);
}

async function run(work, done) {
  try {
    show(await work());
    say($('message'), done);
  } catch (e) {
    say($('message'), e.message, true);
  }
}

form.oninput = () => { setDirty(true); say($('message'), 'Unsaved changes'); };
form.onsubmit = (e) => {
  e.preventDefault();
  const channels = [...document.querySelectorAll('#channels fieldset')].map((box) => ({
    id: box.dataset.id,
    name: box.querySelector('[name=name]').value,
    path: box.querySelector('[name=path]').value,
    live: !box.querySelector('[name=separate]').checked,
  }));
  run(() => api('PUT', '/api/settings', { dataDir: $('dataDir').value, language: $('language').value, gameFolders: $('gameFolders').value.split('\n'), channels, autoUpdate: $('autoUpdate').checked, askUpdate: $('askUpdate').checked }), 'Saved');
};
$('detect').onclick = () => run(() => api('POST', '/api/detect'), 'Search finished');
$('add').onclick = () => {
  if (!document.querySelector('#channels fieldset')) $('channels').replaceChildren();
  addChannel({ id: '', name: '', path: '', live: false }).querySelector('input').focus();
  setDirty(true);
};

const pages = { strings: () => search(), blueprints: () => { showBlueprints(); watchLogs(); }, missions: () => showMissions(), info: () => showInfo(), scmdb: () => watchScmdb(), config: () => {}, log: () => watchLog() };
let page = 'strings';

function route() {
  page = Object.hasOwn(pages, location.hash.slice(1)) ? location.hash.slice(1) : 'strings';
  for (const m of document.querySelectorAll('main')) m.hidden = m.id !== page;
  for (const a of document.querySelectorAll('nav a')) a.toggleAttribute('aria-current', a.hash === `#${page}`);
  const plain = page === 'config' || page === 'log';
  $('applyBar').hidden = plain;
  $('channelPick').hidden = plain || current?.channels.length < 2;
  if (page !== 'log') clearLog();
  if (page === 'log') watchLog();
  else if (!plain && pickChannel()) {
    pages[page]();
    refresh();
  }
}
addEventListener('hashchange', route);
addEventListener('DOMContentLoaded', async () => {
  await run(() => api('GET', '/api/state'), '');
  route();
});
