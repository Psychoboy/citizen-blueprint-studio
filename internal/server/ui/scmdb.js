let scTimer;
let scSeen = '';
let scLink = '';

// watchScmdb shows the sync state while its page is on screen.
async function watchScmdb(method = 'GET', path = '', body) {
  clearTimeout(scTimer);
  if (page !== 'scmdb' || document.hidden) return;
  try {
    showScmdb(await api(method, `/api/scmdb${path}`, body));
    if (method !== 'GET') refresh();
  } catch (e) {
    say($('scStatus'), e.message, true);
  }
  clearTimeout(scTimer);
  scTimer = setTimeout(watchScmdb, 3000);
}

function showScmdb(s) {
  scLink = s.link;
  $('scLink').textContent = s.link ? 'Make a new link' : 'Create link';
  $('scCopy').hidden = !s.link;
  let text = 'Not connected yet.';
  if (s.last) text = `Connected${s.handle ? ` as ${s.handle}` : ''}. Last message: ${new Date(s.last).toLocaleString()}.`;
  else if (s.link) text = 'Waiting for the first message from SCMDB.';
  say($('scStatus'), s.problem ? `${text} ${s.problem}` : text, !!s.problem);
  $('scWatcher').checked = s.watcher;
  let watcher = '';
  if (s.watcher) watcher = s.blocked || (s.pages ? 'An SCMDB page is connected.' : 'Ready. No SCMDB page is connected.');
  say($('scWatcherStatus'), watcher, !!s.blocked);
  $('scHere').hidden = !s.onlyHere.length;
  $('scHere').querySelector('h2').textContent = s.known ? `Only in this app: ${s.onlyHere.length.toLocaleString()}` : `Your blueprints in this app: ${s.onlyHere.length.toLocaleString()}`;
  $('scThere').hidden = !s.onlyThere.length;
  const seen = JSON.stringify([s.onlyHere, s.onlyThere]);
  if (seen === scSeen) return;
  scSeen = seen;
  refresh();
  $('scHereRows').replaceChildren(...s.onlyHere.map(drawDifference));
  $('scThereRows').replaceChildren(...s.onlyThere.map(drawDifference));
}

function drawDifference(b) {
  const box = el('input', { type: 'checkbox', checked: b.owned });
  box.onchange = () => watchScmdb('PUT', '/owned', { key: b.tag, owned: box.checked });
  return el('label', { className: 'tick blueprint' }, box, el('span', { textContent: b.name }), el('code', { textContent: b.tag }));
}

$('scLink').onclick = () => {
  if (!scLink || confirm('Make a new link? The old one stops working, so you need to paste the new one into SCMDB.')) watchScmdb('POST', '/link');
};
$('scCopy').onclick = async () => {
  try {
    await navigator.clipboard.writeText(scLink);
    say($('scCopied'), 'Copied');
  } catch {
    prompt('Copy this link:', scLink);
  }
};
$('scWatcher').onchange = () => watchScmdb('PUT', '/watcher', { on: $('scWatcher').checked });
addEventListener('visibilitychange', () => watchScmdb());
