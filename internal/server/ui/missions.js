let msRun = 0;
let msShown = 0;
const msFilters = { q: 'msSearch', filter: 'msFilter', sort: 'msSort', giver: 'msGiver', type: 'msType', system: 'msSystem' };

async function showMissions() {
  const mine = channel;
  try {
    const c = await call('GET', 'missions/choices');
    if (mine !== channel) return;
    fillChoices($('msGiver'), c.givers);
    fillChoices($('msType'), c.types);
    fillChoices($('msSystem'), c.systems);
  } catch (e) {
    say($('msFound'), e.message, true);
    return;
  }
  findMissions();
}

async function findMissions(more = false) {
  const mine = ++msRun;
  if (!more) msShown = 0;
  if (!$('msRows').children.length) say($('msFound'), 'Reading missions...');
  const params = new URLSearchParams({ offset: msShown });
  for (const [name, id] of Object.entries(msFilters)) params.set(name, $(id).value);
  try {
    const found = await call('GET', `missions?${params}`);
    if (mine !== msRun) return;
    if (!more) $('msRows').replaceChildren();
    const rows = found.rows.map((m) => drawMission(m));
    $('msRows').append(...rows);
    msShown += found.rows.length;
    say($('msFound'), `${plural(found.total, 'mission')} shown`);
    $('msMore').hidden = msShown >= found.total;
    if (found.total === 1) rows[0].querySelector('button').click();
  } catch (e) {
    if (mine === msRun) say($('msFound'), e.message, true);
  }
}

const blueprintCount = (all, missing) => (all ? `${plural(all, 'blueprint')}, ${missing ? `${missing} missing` : 'you have them all'}` : 'No blueprints');

function drawMission(m) {
  const button = el('button', { type: 'button', textContent: 'Details' });
  button.setAttribute('aria-expanded', 'false');
  button.setAttribute('aria-label', `Details of ${m.title}`);
  const count = el('span', { textContent: blueprintCount(m.blueprints, m.missing) });
  const facts = [m.from, m.type, m.where, m.rep && `${m.rep.toLocaleString()} rep`, m.items].filter(Boolean).join(' | ');
  const row = el('div', { className: 'blueprint mission' }, el('strong', { textContent: m.title }), el('span', { className: 'hint' }, `${facts} | `, count), button);
  let box;
  const load = async (mine) => {
    try {
      const d = await call('GET', `missions/details?${new URLSearchParams({ title: m.title })}`);
      count.textContent = blueprintCount(d.blueprints.length, d.blueprints.filter((b) => !b.owned).length);
      mine.replaceChildren(el('p', { className: 'hint' }, ...d.details.map((text) => el('span', { textContent: text }))));
      if (d.text) mine.append(el('p', { className: 'about', textContent: d.text }));
      if (d.blueprints.length) mine.append(el('div', {}, ...d.blueprints.map((b) => drawBlueprint(b, () => load(mine), true))));
    } catch (e) {
      say(mine, e.message, true);
    }
  };
  button.onclick = () => {
    button.setAttribute('aria-expanded', String(!box));
    if (box) {
      box.remove();
      box = undefined;
      return;
    }
    box = el('div', { className: 'sources', textContent: 'Reading the mission...' });
    row.append(box);
    load(box);
  };
  return row;
}

let msTyping;
$('msSearch').oninput = () => { clearTimeout(msTyping); msTyping = setTimeout(() => findMissions(), 120); };
for (const id of Object.values(msFilters)) if (id !== 'msSearch') $(id).onchange = () => findMissions();
$('msClear').onclick = () => {
  for (const id of Object.values(msFilters)) $(id).value = '';
  findMissions();
};
$('msMore').onclick = () => findMissions(true);
