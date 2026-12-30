let bpRun = 0;
let bpShown = 0;
const bpFilters = { q: 'bpSearch', filter: 'bpFilter', type: 'bpType', maker: 'bpMaker', mission: 'bpMission', material: 'bpMaterial' };

async function showBlueprints() {
  const mine = channel;
  $('bpScmdb').hidden = !current?.channels.find((c) => c.id === channel)?.live;
  try {
    const c = await call('GET', 'blueprints/choices');
    if (mine !== channel) return;
    fillChoices($('bpType'), c.types);
    fillChoices($('bpMaker'), c.makers);
    fillChoices($('bpMaterial'), c.materials);
    $('bpMissions').replaceChildren(...c.missions.map((title) => new Option('', title)));
  } catch (e) {
    say($('bpNote'), e.message, true);
  }
  findBlueprints();
}

function fillChoices(select, names) {
  const picked = select.value;
  select.replaceChildren(select.options[0], ...names.map((name) => new Option(name, name)));
  select.value = names.includes(picked) ? picked : '';
}

async function findBlueprints(more = false) {
  const mine = ++bpRun;
  if (!more) bpShown = 0;
  if (!$('bpRows').children.length) say($('bpFound'), 'Reading blueprints...');
  const params = new URLSearchParams({ offset: bpShown });
  for (const [name, id] of Object.entries(bpFilters)) params.set(name, $(id).value);
  try {
    const found = await call('GET', `blueprints?${params}`);
    if (mine !== bpRun) return;
    if (!more) $('bpRows').replaceChildren();
    $('bpRows').append(...found.rows.map((b) => drawBlueprint(b)));
    bpShown += found.rows.length;
    say($('bpFound'), `${plural(found.total, 'blueprint')} shown, ${found.owned.toLocaleString()} of ${found.all.toLocaleString()} owned`);
    $('bpMore').hidden = bpShown >= found.total;
  } catch (e) {
    if (mine === bpRun) say($('bpFound'), e.message, true);
  }
}

function drawBlueprint(b, after = () => {}, inMission = false) {
  const box = el('input', { type: 'checkbox', checked: b.owned });
  const row = el('div', { className: 'blueprint' }, el('label', { className: 'tick' }, box, b.name));
  if (b.type) {
    row.append(el('span', { className: 'hint', textContent: `${b.type}, ${b.maker === 'Unknown' ? 'maker unknown' : b.maker}${b.where ? `, only in ${b.where}` : ''}` }),
      inMission ? openButton('Show', `Show ${b.name} on the Blueprints page`, 'blueprints', { bpSearch: b.tag }) : b.missions ? expander(plural(b.missions, 'mission'), b.name, row, () => missionsOf(b)) : el('span', { className: 'hint', textContent: 'No mission found' }));
  }
  row.append(el('code', { textContent: b.tag }));
  if (b.recipe) row.append(expander('Recipe', b.name, row, () => recipeOf(b)));
  box.onchange = async () => {
    try {
      await call('PUT', 'blueprints', { key: b.tag, owned: box.checked });
      say($('bpNote'), '');
      after();
      refresh();
    } catch (e) {
      box.checked = !box.checked;
      say($('bpNote'), `Not saved: ${e.message}`, true);
    }
  };
  return row;
}

// expander opens and closes a box under the row. It is filled each time it opens.
function expander(text, name, row, read) {
  const button = el('button', { type: 'button', textContent: text });
  button.setAttribute('aria-expanded', 'false');
  button.setAttribute('aria-label', `${text} for ${name}`);
  let box;
  button.onclick = async () => {
    button.setAttribute('aria-expanded', String(!box));
    if (box) {
      box.remove();
      box = undefined;
      return;
    }
    const mine = box = el('div', { className: 'sources', textContent: 'Reading...' });
    row.append(box);
    try {
      mine.replaceChildren(...await read());
    } catch (e) {
      say(mine, e.message, true);
    }
  };
  return button;
}

async function missionsOf(b) {
  const found = await call('GET', `blueprints/${encodeURIComponent(b.tag)}/missions`);
  return found.map((m) => el('div', {}, el('div', {}, openButton(m.title, `Open mission ${m.title}`, 'missions', { msSearch: m.title }, 'link')), el('p', { className: 'hint' }, ...m.details.map((d) => el('span', { textContent: d })))));
}

async function recipeOf(b) {
  const r = await call('GET', `blueprints/${encodeURIComponent(b.tag)}/recipe`);
  const line = (tag, cells) => el('tr', {}, ...cells.map((text) => el(tag, { textContent: text })));
  const note = [r.time && `Takes ${r.time} to craft.`, r.choose && `Needs only ${r.choose} of these parts.`].filter(Boolean).join(' ');
  return [el('p', { className: 'hint', textContent: note }), el('table', {},
    el('thead', {}, line('th', ['Part', 'Material', 'From worst to best quality'])),
    el('tbody', {}, ...r.parts.map((p) => line('td', [p.name, p.materials, p.effects || 'No change']))))];
}

// openButton goes to another page with only these fields filled in.
function openButton(text, label, page, fields, className = '') {
  const button = el('button', { type: 'button', textContent: text, className });
  button.setAttribute('aria-label', label);
  button.onclick = () => {
    for (const id of Object.values({ blueprints: bpFilters, missions: msFilters }[page])) $(id).value = fields[id] ?? '';
    location.hash = page;
  };
  return button;
}

let logTimer;
let logReading = false;
let rereading = '';
let logSeen = '';
let reviewSeen = '';

// watchLogs keeps the page in step with the game log while it is on screen.
async function watchLogs(method = 'GET', path = 'logs', body) {
  clearTimeout(logTimer);
  const mine = channel;
  if (page !== 'blueprints' || document.hidden) return;
  try {
    const s = await call(method, path, body);
    if (mine !== channel) return;
    showLogs(s);
  } catch (e) {
    say($('logStatus'), e.message, true);
  }
  clearTimeout(logTimer);
  logTimer = setTimeout(watchLogs, logReading ? 500 : 5000);
}

function showLogs(s) {
  let text = 'Watching the game log for new blueprints.';
  if (s.reading) text = s.total ? `Reading old game logs, ${s.done} of ${s.total}...` : 'Reading the game log...';
  else if (s.last) text += ` Last one: ${s.last}, ${new Date(s.until).toLocaleString()}.`;
  if (s.problem) text = `Game log: ${s.problem}. Trying again in a minute.`;
  say($('logStatus'), text, !!s.problem);
  $('logReread').disabled = logReading = s.reading;
  if (rereading && !s.reading) {
    if (rereading === channel && !s.problem) say($('bpNote'), `Done. Read ${plural(s.total, 'old game log')} and the current one, and ticked every blueprint found.`);
    rereading = '';
  }
  const seen = `${channel} ${s.version}`;
  const changed = logSeen.startsWith(`${channel} `) && logSeen !== seen;
  logSeen = seen;
  if (changed) {
    findBlueprints();
    refresh();
  }
  const review = JSON.stringify([channel, s.review]);
  if (review === reviewSeen) return;
  reviewSeen = review;
  $('logReview').replaceChildren(...s.review.map((r) => {
    const done = el('button', { type: 'button', textContent: 'Done' });
    done.setAttribute('aria-label', `Done with ${r.name}`);
    done.onclick = () => watchLogs('PUT', 'logs/reviewed', { name: r.name });
    const why = r.choices.length ? `You received "${r.name}", which can be any of these. Tick the one you have.` : `You received "${r.name}", which this version of the game does not list.`;
    return el('div', { className: 'group' }, el('div', { className: 'bar' }, el('span', { textContent: why }), done), ...r.choices.map((b) => drawBlueprint(b, findBlueprints)));
  }));
}
addEventListener('visibilitychange', () => watchLogs());
$('logReread').onclick = () => {
  if (confirm('Read every game log again? Blueprints found there are ticked again, even if you removed them.')) {
    rereading = channel;
    say($('bpNote'), '');
    watchLogs('POST', 'logs/reread', {});
  }
};

let bpTyping;
$('bpSearch').oninput = $('bpMission').oninput = () => { clearTimeout(bpTyping); bpTyping = setTimeout(() => findBlueprints(), 120); };
$('bpFilter').onchange = $('bpType').onchange = $('bpMaker').onchange = $('bpMaterial').onchange = () => findBlueprints();
$('bpClear').onclick = () => {
  for (const id of Object.values(bpFilters)) $(id).value = '';
  findBlueprints();
};
$('bpMore').onclick = () => findBlueprints(true);
async function importOwned(source, read) {
  const buttons = [$('bpImport'), $('bpOpen')];
  for (const b of buttons) b.disabled = true;
  say($('bpNote'), 'Importing...');
  try {
    const r = await read();
    let text = `${source} has ${plural(r.total, 'owned blueprint')}. Added ${r.added.toLocaleString()} new here.`;
    if (r.unclear.length) text += ` These names belong to more than one blueprint, so search for them and tick the right one: ${r.unclear.join(', ')}.`;
    if (r.unknown.length) text += ` Not found in this version of the game: ${r.unknown.join(', ')}.`;
    say($('bpNote'), text);
    findBlueprints();
    refresh();
  } catch (e) {
    say($('bpNote'), `Nothing imported: ${e.message}`, true);
  }
  for (const b of buttons) b.disabled = false;
}
$('bpImport').onclick = () => importOwned('Smart Citizen', () => call('POST', 'import-smart-citizen', {}));
$('bpOpen').onclick = () => $('bpFile').click();
$('bpFile').onchange = () => {
  const file = $('bpFile').files[0];
  if (file) importOwned(file.name, async () => call('POST', 'blueprints/import', { file: await readText(file) }));
  $('bpFile').value = '';
};

// readText also takes files that Excel saved in the older Windows encoding.
async function readText(file) {
  if (file.size > 5e6) throw new Error('the file is too large to be a blueprint list.');
  const bytes = await file.arrayBuffer();
  try {
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes);
  } catch {
    return new TextDecoder('windows-1252').decode(bytes);
  }
}

for (const button of document.querySelectorAll('[data-export]')) {
  button.onclick = async () => {
    try {
      const file = await call('GET', `blueprints/export?format=${button.dataset.export}`);
      const link = el('a', { href: URL.createObjectURL(new Blob([file.text])), download: file.name });
      link.click();
      setTimeout(() => URL.revokeObjectURL(link.href), 1000);
      const next = button === $('bpScmdb') ? ' On SCMDB, open the Watcher panel, choose Import past session history, and confirm.' : '';
      say($('bpNote'), `Saved ${file.name} to your downloads.${next}`);
    } catch (e) {
      say($('bpNote'), `Not saved: ${e.message}`, true);
    }
  };
}

const groups = {
  components: { title: 'Ship components', parts: '{name} {class} {size} {grade}', presets: ['{name} [{class}-{size}-{grade}]', '[{class}-{size}-{grade}] {name}', '{name} ({size}{grade})'] },
  weapons: { title: 'Ship weapons', parts: '{name} {damage} {size}', presets: ['{name} [{damage}-{size}]', '[{damage}-{size}] {name}', '{name} ({size})'] },
  missiles: { title: 'Missiles and bombs', parts: '{name} {tracking} {size}', presets: ['{name} [{tracking}-{size}]', '[{tracking}-{size}] {name}', '{name} ({size})'] },
};
const missionOptions = {
  blueprints: 'List the possible blueprints and their chance',
  owned: 'Mark blueprints you own, and missions where you own them all',
  itemTags: 'Show component tags in blueprint lists',
  type: 'Mission type',
  difficulty: 'Difficulty',
  cooldown: 'Cooldown',
  reputation: 'Reputation reward and rank',
  titleBlueprint: '[BP] in mission titles',
  titleReputation: 'Reputation in mission titles',
};

let infoTimer;
let infoSaving = Promise.resolve();
const infoPending = () => infoTimer !== undefined;

function saveInfo(wait) {
  clearTimeout(infoTimer);
  infoTimer = setTimeout(flushInfo, wait);
}

function flushInfo() {
  if (!infoPending()) return infoSaving;
  clearTimeout(infoTimer);
  infoTimer = undefined;
  infoSaving = infoSaving.then(async () => {
    try {
      await api('PUT', '/api/text-options', { tags: current.tags, missions: current.missions });
      say($('infoStatus'), 'Saved');
      await refresh();
      return true;
    } catch (e) {
      say($('infoStatus'), `Not saved: ${e.message}`, true);
      return false;
    }
  });
  return infoSaving;
}

function tick(text, from, name) {
  const box = el('input', { type: 'checkbox', checked: from[name] });
  box.onchange = () => { from[name] = box.checked; saveInfo(0); };
  return el('label', { className: 'tick' }, box, text);
}

function showInfo() {
  $('groups').replaceChildren(...Object.entries(groups).map(([id, g]) => {
    const group = current.tags[id];
    const format = el('input', { value: group.format, spellcheck: false });
    const pick = el('select', {}, new Option('Pick a format', ''), ...g.presets.map((p) => new Option(p, p)));
    format.setAttribute('aria-label', `Format for ${g.title}`);
    pick.setAttribute('aria-label', `Ready-made formats for ${g.title}`);
    format.oninput = () => { group.format = format.value; saveInfo(500); };
    pick.onchange = () => { if (pick.value) { format.value = group.format = pick.value; pick.value = ''; saveInfo(0); } };
    return el('div', { className: 'group' }, tick(g.title, group, 'on'), el('div', { className: 'bar' }, format, pick),
      el('p', { className: 'hint', textContent: `Can use: ${g.parts}` }), el('p', { className: 'examples', id: `examples-${id}` }));
  }));
  $('labels').replaceChildren(...Object.entries(current.tags.labels).map(([word, label]) => {
    const input = el('input', { value: label, spellcheck: false });
    input.oninput = () => { current.tags.labels[word] = input.value; saveInfo(500); };
    return el('label', {}, word, input);
  }));
  $('missionOptions').replaceChildren(...Object.entries(missionOptions).map(([name, text]) => tick(text, current.missions, name)));
}

function showExamples(examples) {
  for (const id of Object.keys(groups)) {
    const box = $(`examples-${id}`);
    if (box) box.textContent = examples.filter((x) => x.group === id).map((x) => x.text).join('   ');
  }
}
addEventListener('beforeunload', (e) => { if (infoPending()) { flushInfo(); e.preventDefault(); } });
