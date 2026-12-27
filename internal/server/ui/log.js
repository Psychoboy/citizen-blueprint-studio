let appLogTimer;
let appLogNext = 0;

// watchLog reads new log lines while its page is on screen, and stops when it is not.
async function watchLog() {
  clearTimeout(appLogTimer);
  if (page !== 'log' || document.hidden) return;
  try {
    const r = await api('GET', `/api/log?from=${appLogNext}`);
    if (page !== 'log') return;
    const box = $('logText');
    const atEnd = box.scrollHeight - box.scrollTop - box.clientHeight < 40;
    if (r.restart) box.textContent = r.text;
    else if (r.text) box.append(r.text);
    if (r.text && (atEnd || r.restart)) box.scrollTop = box.scrollHeight;
    appLogNext = r.next;
    say($('logNote'), '');
  } catch (e) {
    say($('logNote'), e.message, true);
  }
  clearTimeout(appLogTimer);
  appLogTimer = setTimeout(watchLog, 2000);
}

function clearLog() {
  clearTimeout(appLogTimer);
  appLogNext = 0;
  $('logText').textContent = '';
}
addEventListener('visibilitychange', watchLog);
