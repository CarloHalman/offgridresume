/* global editorReady, Go, address, dlgClose, dlgOpen, themePaint, resumeCheck, resumeDump, resumeGet, resumeLoad, resumeNote, resumePDF, resumePhoto, resumePost, route, railApply */
// boot.js owns everything app.js does not: starting the WASM, reading and writing IndexedDB,
// putting a rendered pane on screen, and turning the bytes Go hands back into blob URLs.
//
// The split is deliberate: app.js drives the editor, this file drives the runtime and the
// storage, so when something breaks it is clear which side broke.

const DB_NAME = 'offgridresume', STORE = 'doc', KEY = 'document';

// systemTheme is true when the operating system is set to dark. index.html asks the same
// question inline before this file has loaded, so the shell is already the right colour while
// the WASM compiles; this is the copy the running program uses.
function systemTheme() {
  return window.matchMedia('(prefers-color-scheme: dark)').matches;
}

// The operating system can change its mind while the page is open, at dusk for instance. The Go
// side is told, and a page in the system's mode follows at once.
window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
  if (typeof resumePost !== 'function') return;
  resumePost('/theme/system', 'theme=' + (systemTheme() ? 'dark' : 'light'));
  const btn = document.querySelector('.themebtn');
  if (btn && btn.dataset.mode === 'system') themePaint('system');
});

// ---------- IndexedDB: one document, one key ----------

// One connection, kept. A write made as the page is being closed has no time to open a
// database first: with the connection already there the write is queued at once. A browser that
// refuses the database is asked again on the next call rather than remembered as refusing.
let dbOpen = null;
function idb() {
  if (dbOpen) return dbOpen;
  dbOpen = new Promise((ok, no) => {
    const req = indexedDB.open(DB_NAME, 1);
    req.onupgradeneeded = () => req.result.createObjectStore(STORE);
    req.onsuccess = () => {
      const db = req.result;
      db.onclose = () => { dbOpen = null; };
      db.onversionchange = () => { dbOpen = null; db.close(); };
      ok(req.result);
    };
    req.onerror = () => no(req.error);
  }).catch((e) => { dbOpen = null; throw e; });
  return dbOpen;
}

function idbGet(key = KEY) {
  return idb().then((db) => new Promise((ok, no) => {
    const req = db.transaction(STORE, 'readonly').objectStore(STORE).get(key);
    req.onsuccess = () => ok(req.result || '');
    req.onerror = () => no(req.error);
  }));
}

// idbWrite puts several keys in one transaction, so they are stored together or not at all. A
// full disk aborts the transaction rather than failing a request, so both ends are listened to.
function idbWrite(pairs) {
  return idb().then((db) => new Promise((ok, no) => {
    const tx = db.transaction(STORE, 'readwrite');
    for (const [key, value] of Object.entries(pairs)) tx.objectStore(STORE).put(value, key);
    tx.oncomplete = () => ok();
    tx.onerror = () => no(tx.error);
    tx.onabort = () => no(tx.error);
  }));
}

function idbSet(key, value) {
  return idbWrite({ [key]: value });
}

function idbPut(text) {
  return idbWrite({ [KEY]: text });
}

// save is called after every write that succeeded. The browser's own store is the working
// copy; the export is the real save, because Safari deletes IndexedDB after seven days
// without a visit and no invisible store solves that. A tab that only shows writes nothing, and
// neither does the example.
// The document is stored with the word that it has changed since the last export, in one write,
// so the warnings that read it still know after a reload.
function save() {
  if (view) return Promise.resolve();
  // a tab that slept while another took over writes nothing over the other tab's work
  if (!stillWriter()) return giveUp();
  const text = resumeDump();
  // a document the Go side failed to write out must never reach the store as an empty one
  if (typeof text !== 'string' || !text) { notSaved(new Error('the document could not be written out')); return Promise.resolve(); }
  changed = true;
  return idbWrite({ [KEY]: text, [UNEXPORTED_KEY]: '1' }).then(saved, notSaved);
}

// A refused write is said on the page, not only in the console, and stays said until a write
// goes through: until then a reload loses what was typed, and the export is the way out.
function saved() {
  if (banners.has('notsaved')) banner('notsaved', null);
}
function notSaved(e) {
  console.error('indexeddb:', e);
  banner('notsaved', {
    warn: true, text: 'Not saved: your browser refused to store this. Export a copy to keep your work.',
    buttons: [['Export a copy', exportDoc]],
  });
}

// ---------- what this tab may do ----------
//
// view is '' while this tab edits and saves. Otherwise the tab only shows: the fields cannot be
// typed in, nothing is written to the store, and a write that would change the document is
// answered here with the reason and never reaches the Go side. 'broken' is a stored document
// that could not be read: it is kept as it is, and stored holds its text for a download, or
// null when the browser would not read its storage at all. 'locked' is a second tab: one tab
// writes, so two can never save over each other's work. 'example' is the example on screen: a
// demo held in memory only, which can be changed like any resume and is never saved.
let view = '', stored = null;

const VIEW_SAYS = {
  broken: 'Your stored resume could not be read, so nothing can be changed yet. Download it first, then Start fresh or Import.',
  locked: 'OffGridResume is open in another tab, so this tab only shows. Make your changes there.',
};

// The writes a tab that only shows still takes: none of them change what is stored. The theme
// lives in memory until a save, and a download only reads.
const KEEPS_NOTHING = /^\/(theme|theme\/system|pdf\/download|saved\/\d+\/(export|generate))$/;

// The example takes every write: they change the Go side's copy of the example and nothing else,
// because save() writes nothing while it shows.
function writable(url) {
  const path = url.split('?')[0];
  return !view || view === 'example' || KEEPS_NOTHING.test(path);
}

// guardWrites wraps the one door every write goes through, once, as soon as the Go side has
// opened it.
function guardWrites() {
  const post = window.resumePost;
  window.resumePost = (url, body) => (writable(url) ? post(url, body)
    : { ok: false, status: 403, text: VIEW_SAYS[view], location: '' });
}

// A field that cannot be written to says so before a key is pressed: in a tab that only shows,
// the fields of the editor and the look are read only, the buttons of the look wait, and a typed
// key goes nowhere. The example is edited like a resume, so only its Your data buttons wait.
const onlyShows = () => view !== '' && view !== 'example';

function paintView() {
  document.body.classList.toggle('viewonly', onlyShows());
  document.body.dataset.view = view;
  // the buttons that would replace or hand out the stored document wait for the tab that writes
  for (const id of ['exportbtn', 'importbtn', 'startfresh']) {
    const el = document.getElementById(id);
    if (el) el.disabled = view === 'locked' || view === 'example';
  }
  if (!onlyShows()) return;
  for (const el of document.querySelectorAll('.editor :is(input, textarea, select), .look :is(input, textarea, select, form button)')) {
    if (el.closest('dialog') || el.type === 'hidden' || el.type === 'file') continue;
    if (/^(SELECT|BUTTON)$/.test(el.tagName) || /^(checkbox|radio|range|color)$/.test(el.type)) el.disabled = true;
    else el.readOnly = true;
  }
}
document.addEventListener('beforeinput', (e) => {
  if (onlyShows() && e.target.closest?.('.editor, .look') && !e.target.closest('dialog')) e.preventDefault();
}, true);

// The Go side calls this when something inside it went wrong. What went wrong was stopped there,
// so the program keeps running, and the page says so rather than going quiet.
window.resumeFailed = (msg) => banner('failed', {
  warn: true, text: `Something went wrong and was stopped, so the program still runs: ${msg}. If the screen looks wrong, export a copy and reload.`,
  buttons: [['Export a copy', exportDoc], ['Close', () => banner('failed', null)]],
});

// A load that had to leave something out says what, once: a picture that could not be read.
function noteLoad() {
  const note = resumeNote();
  if (note) banner('note', { text: note, buttons: [['Close', () => banner('note', null)]] });
}

// ---------- one tab writes ----------
//
// Every tab holds the whole document and writes all of it, so two tabs writing would each throw
// away what the other saved. The tab that writes holds a lock for as long as it is open; a tab
// opened beside it only shows, and takes over when asked once the other one has closed.
const LOCK = 'offgridresume-writer';

function claimWriter() {
  if (!navigator.locks) return claimByBeat();
  return new Promise((ok) => {
    navigator.locks.request(LOCK, { ifAvailable: true }, (lock) => {
      ok(!!lock);
      // the lock is held until the page goes, by a promise that never settles
      return lock ? new Promise(() => {}) : null;
    }).catch((e) => { console.error('locks:', e); claimByBeat().then(ok); });
  });
}

// A browser without Web Locks, as on an address over plain http or in an older browser, keeps the
// same rule in localStorage. The tab that writes puts its name and the time there every second,
// and answers a tab that asks whether one writes. A tab that hears an answer, or finds a recent
// time, only shows. A tab that finds another name there has been taken over, after it slept for
// instance, and only shows from then on. Without localStorage there is no way to tell, so the
// page says to use one tab and writes as before.
const tabName = Math.random().toString(36).slice(2);
let beat = 0, answers = 0, say = null;

const pause = (ms) => new Promise((ok) => setTimeout(ok, ms));

// lockHolder answers who holds the lock, null for nobody, or undefined when localStorage refuses.
function lockHolder() {
  try {
    return JSON.parse(localStorage.getItem(LOCK) || 'null');
  } catch {
    return undefined;
  }
}

function holdLock() {
  try {
    localStorage.setItem(LOCK, JSON.stringify({ tab: tabName, at: Date.now() }));
  } catch (e) {
    console.error('localStorage:', e);
  }
}

async function claimByBeat() {
  if (lockHolder() === undefined) {
    banner('onetab', { warn: true, text: 'Open this program in one tab only.', buttons: [['Close', () => banner('onetab', null)]] });
    return true;
  }
  say ??= lockChannel();
  // every answer counts, also one meant for a second press of Edit here
  const before = answers;
  say({ ask: tabName });
  await pause(600);
  const held = lockHolder();
  if (answers > before || (held && held.tab !== tabName && Date.now() - held.at < 5000)) return false;
  holdLock();
  // two tabs that claimed at once both wrote their name, and the one written last holds it
  await pause(150);
  if (lockHolder()?.tab !== tabName) return false;
  clearInterval(beat);
  beat = setInterval(() => (stillWriter() ? holdLock() : giveUp()), 1000);
  return true;
}

// lockChannel carries the question and the answer between tabs: a BroadcastChannel where there is
// one, and otherwise a localStorage key, whose changes the other tabs hear as storage events.
function lockChannel() {
  const hear = (m) => {
    if (m?.ask && beat && stillWriter()) say({ writes: tabName });
    if (m?.writes) answers += 1;
  };
  if (typeof BroadcastChannel === 'function') {
    const ch = new BroadcastChannel(LOCK);
    ch.onmessage = (e) => hear(e.data);
    return (m) => ch.postMessage(m);
  }
  addEventListener('storage', (e) => {
    if (e.key !== LOCK + '-say' || !e.newValue) return;
    try { hear(JSON.parse(e.newValue)); } catch (err) { console.error('localStorage:', err); }
  });
  return (m) => {
    try {
      localStorage.setItem(LOCK + '-say', JSON.stringify({ ...m, at: Math.random() }));
    } catch (e) {
      console.error('localStorage:', e);
    }
  };
}

// stillWriter is false once another tab has taken the lock over. Only the localStorage lock can
// be lost; a name that is gone, as after the site data was cleared, is put back on the next beat.
function stillWriter() {
  if (!beat) return true;
  const held = lockHolder();
  return !held || held.tab === tabName;
}

addEventListener('storage', (e) => {
  if ((e.key === LOCK || e.key === null) && !stillWriter()) giveUp();
});

// The lock goes with the page. A page kept for the back button claims it again when it comes back.
addEventListener('pagehide', () => {
  if (!beat) return;
  clearInterval(beat);
  beat = -1; // this tab wrote: pageshow knows to claim again
  try {
    if (lockHolder()?.tab === tabName) localStorage.removeItem(LOCK);
  } catch (e) {
    console.error('localStorage:', e);
  }
});
addEventListener('pageshow', (e) => {
  if (!e.persisted || beat !== -1) return;
  beat = 0;
  claimByBeat().then((ok) => { if (!ok) giveUp(); });
});

// giveUp turns a tab that wrote into one that only shows, once another tab holds the lock. What it
// shows is read again from the store, which holds everything this tab saved.
async function giveUp() {
  clearInterval(beat);
  beat = 0;
  if (view === 'locked') return;
  view = 'locked';
  mine = null;
  stored = null;
  asking = '';
  for (const id of ['example', 'broken', 'undo', 'saved', 'notsaved']) banners.delete(id);
  lockedBanner(false);
  await loadStored();
  show(route());
}

function lockedBanner(still) {
  banner('locked', {
    text: still ? 'OffGridResume is still open in another tab. Close it there, then press Edit here.'
      : 'OffGridResume is open in another tab, so this tab only shows. To edit here, close the other tab and press Edit here.',
    buttons: [['Edit here', takeOver]],
  });
}

// takeOver makes this tab the one that writes, once the other has closed. The document is read
// again, because the other tab may have saved since this one opened.
async function takeOver() {
  if (!(await claimWriter())) { lockedBanner(true); return; }
  view = '';
  banner('locked', null);
  await loadStored();
  resumePost('/theme/system', 'theme=' + (systemTheme() ? 'dark' : 'light'));
  show(route());
}

// ---------- banners ----------
//
// A banner is a line at the foot of the window that stays while what it reports is true: a
// write the browser refused, a document that could not be read. Each has an icon and words, so
// the colour never carries the meaning alone. paint() replaces the whole page, so show() draws
// them again after every paint.
const banners = new Map();

function banner(id, b) {
  if (b) banners.set(id, b);
  else banners.delete(id);
  paintBanners();
}

function svgIcon(paths) {
  const NS = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(NS, 'svg');
  const attrs = { viewBox: '0 0 24 24', width: '20', height: '20', fill: 'none', stroke: 'currentColor',
    'stroke-width': '1.8', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' };
  for (const [k, v] of Object.entries(attrs)) svg.setAttribute(k, v);
  for (const d of paths) {
    const p = document.createElementNS(NS, 'path');
    p.setAttribute('d', d);
    svg.append(p);
  }
  return svg;
}
const WARN_ICON = ['M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h16.9a2 2 0 0 0 1.7-3L13.6 3.9a2 2 0 0 0-3.3 0z', 'M12 9.5v4M12 17h.01'];
const INFO_ICON = ['M12 2a10 10 0 1 0 0 20 10 10 0 1 0 0-20z', 'M12 11v6M12 7.5h.01'];

function paintBanners() {
  let box = document.getElementById('banners');
  if (!box) {
    box = document.createElement('div');
    box.id = 'banners';
    document.body.append(box);
  }
  box.replaceChildren(...[...banners].map(([id, b]) => bannerLine('banner-' + id, b)));
}

function bannerLine(id, b) {
  const line = document.createElement('div');
  line.id = id;
  line.className = 'banner' + (b.warn ? ' warn' : '');
  line.setAttribute('role', b.warn ? 'alert' : 'status');
  const words = document.createElement('span');
  words.textContent = b.text;
  line.append(svgIcon(b.warn ? WARN_ICON : INFO_ICON), words);
  for (const [label, fn] of b.buttons || []) {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.textContent = label;
    btn.addEventListener('click', fn);
    line.append(btn);
  }
  return line;
}

// ---------- blob URLs ----------
//
// Every render makes one, so every render must retire one. The rule here is that a blob URL
// belongs to whatever element currently displays it: newPDF mints one, dropPDF retires one,
// and nothing else creates a URL for a PDF. reloadPreview's anti-flicker keeps two alive for
// about a second on purpose, which is why retiring is a separate call and not a side effect
// of minting.

// newPDF renders a resume and returns a blob URL for it. An empty id is the live pool preview,
// which is what the pane beside the editor always shows.
function newPDF(id) {
  const bytes = resumePDF(id || '');
  if (!bytes) return '';
  return URL.createObjectURL(new Blob([bytes], { type: 'application/pdf' }));
}

function dropPDF(url) {
  const base = (url || '').split('#')[0];
  if (base.startsWith('blob:')) URL.revokeObjectURL(base);
}

let photoURL = '';

// wire replaces the two URLs the templates write that no server is going to answer: the
// portrait and the PDF preview. The object keeps its original path and its fragment in data
// attributes, because once the data attribute holds a blob URL there is nothing left to say
// which resume it was for, and reloadPreview needs to know.
function wire(root) {
  // Links are written from the router's root and have to be read from the site's. A plain click
  // is intercepted and never uses the attribute, but a ctrl-click, a middle-click, "copy link"
  // and the status bar all do, so it is the attribute itself that has to be right.
  for (const a of root.querySelectorAll('a[href^="/"]')) a.setAttribute('href', address(a.getAttribute('href')));
  for (const img of root.querySelectorAll('img[src="/photo"]')) {
    if (photoURL) URL.revokeObjectURL(photoURL);
    photoURL = URL.createObjectURL(new Blob([resumePhoto()], { type: 'image/jpeg' }));
    img.src = photoURL;
  }
  for (const obj of root.querySelectorAll('object[type="application/pdf"]')) {
    const [base, hash] = (obj.getAttribute('data') || '').split('#');
    if (base.startsWith('blob:')) continue; // already wired
    obj.dataset.resume = base.startsWith('/saved/') ? base.split('/')[2] : '';
    obj.dataset.hash = hash ? '#' + hash : '';
    const url = newPDF(obj.dataset.resume);
    if (url) obj.setAttribute('data', url + obj.dataset.hash);
  }
}

// ---------- putting a pane on screen ----------
//
// The handlers return a whole document, exactly as they did over HTTP, so the whole document
// is what gets swapped. replaceChild rather than document.write: the window, and with it the
// running Go instance and every listener app.js put on `document`, has to survive.
function paint(html) {
  const doc = new DOMParser().parseFromString(html, 'text/html');
  // The pane is wired while it is still only a parsed page. An object put on screen with the
  // path the template wrote asks for it at once, and the pane then keeps the failure it got.
  wire(doc);
  document.replaceChild(document.importNode(doc.documentElement, true), document.documentElement);
  railApply(); // the new root element has not been told whether the sidebar is collapsed
}

function show(url) {
  const html = resumeGet(url, 'page');
  if (!html) return; // drawing failed, and resumeFailed has said why; the screen stays as it was
  paint(html);
  editorReady(); // picks the first entry of a list, whose form shows under it
  // An address naming a version that is gone, as after an import, shows the full list; the
  // address is made to say so too.
  const ed = document.querySelector('.editor');
  if (ed && !ed.dataset.resume && /[?&]resume=/.test(location.search)) {
    const q = new URLSearchParams(location.search);
    q.delete('resume');
    history.replaceState({}, '', address('/?' + q.toString()));
  }
  nag();
  // paint() replaces the pane, and the example button and its note are inside what it replaces,
  // so their state has to be put back after the swap rather than before it. Doing it here means
  // every caller gets it, including the ones that only navigate.
  paintPreviewState();
  paintBanners();
}

// ---------- export and import ----------
//
// The durability story, and the reason it is a first-class control rather than a menu item:
// browser storage is the working copy, not the save. Clearing site data removes it, and Safari
// deletes it by itself after seven days without a visit. The exported file is what the user
// actually owns.

const EXPORTED_KEY = 'exported_at', WELCOMED_KEY = 'welcomed', UNEXPORTED_KEY = 'unexported';

// KEPT holds the document an import or Start fresh replaced, written in the same transaction as
// what replaced it. UNDO says which of the two it was, while the line that offers to put it back
// stands: it goes when the user closes that line or exports.
const KEPT = 'replaced', UNDO = 'undo';

// changed tracks whether anything has been written since the last export, so the warning on
// leaving, Start fresh and Import are only careful with someone who would actually lose
// something. It is stored beside the document as UNEXPORTED_KEY, '1' or '0', and read back at
// start; a store from before it was kept counts as changed when it holds anything.
let changed = false;

// saveFile hands the browser a text to download under a name.
function saveFile(text, name) {
  const url = URL.createObjectURL(new Blob([text], { type: 'application/json' }));
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  a.click();
  // Revoked late rather than in the same tick: the click starts the download asynchronously
  // and a URL revoked immediately can be gone before it is read.
  setTimeout(() => URL.revokeObjectURL(url), 10000);
}

// Nothing counts as exported until it is known to be on the disk. Where the browser saves the file
// itself and says when it is written (Chrome, Edge), that is when, and a cancelled save changes
// nothing. Elsewhere a download starts, which no page can follow to the disk, so the user is
// asked, and until Yes the warnings stay. A document that could not be read is downloaded as it
// is stored, byte for byte: it is the only copy, and whatever is wrong with it may be put right
// by hand.
async function exportDoc() {
  if (view === 'broken') {
    if (stored !== null) saveFile(stored, 'offgridresume-stored.json');
    return;
  }
  if (view) return;
  const text = resumeDump();
  if (typeof window.showSaveFilePicker === 'function') {
    try {
      const file = await window.showSaveFilePicker({
        suggestedName: 'offgridresume.json',
        types: [{ description: 'OffGridResume export', accept: { 'application/json': ['.json'] } }],
      });
      const out = await file.createWritable();
      await out.write(text);
      await out.close();
      exported(text);
      return;
    } catch (e) {
      if (e?.name === 'AbortError') return; // cancelled: nothing was saved
      console.error('save picker:', e); // refused or failed: the download below takes over
    }
  }
  saveFile(text, 'offgridresume.json');
  asking = text;
  banner('saved', SAVED_ASK);
  freshRecheck();
}

// asking is the text of a download not yet answered for, so Yes is about what was downloaded.
let asking = '';
const SAVED_ASK = { text: 'Did the file save?', buttons: [['Yes', () => answerSaved(true)], ['No', () => answerSaved(false)]] };

function answerSaved(yes) {
  const text = asking;
  asking = '';
  banner('saved', null);
  if (yes && text) exported(text);
  else freshRecheck();
}

// exported records an export known to be on the disk. A document changed while it was being
// saved is still not all in a file, so then only the date is kept.
function exported(text) {
  if (view) return;
  const same = resumeDump() === text;
  if (same) changed = false;
  closeUndo();
  idbWrite({ [EXPORTED_KEY]: new Date().toISOString(), ...(same && { [UNEXPORTED_KEY]: '0' }) })
    .then(nag, (e) => console.error('indexeddb:', e));
  freshRecheck();
}

// hasContent tells a document anybody typed into from an empty one: an entry, a version, a
// picture or a personal detail.
function hasContent(text) {
  try {
    const doc = JSON.parse(text);
    return Object.values(doc.tables || {}).some((t) => Array.isArray(t) && t.length > 0)
      || (doc.resumes || doc.cvs || []).length > 0 || !!doc.photo
      || Object.entries(doc.profile || {}).some(([k, v]) => !['id', 'hidden', 'updated_at'].includes(k)
        && typeof v === 'string' && v.trim() !== '');
  } catch {
    return text.trim() !== '';
  }
}

// summary says in a few words what a document holds, for the question before an import.
function summary(text) {
  try {
    const doc = JSON.parse(text);
    const rows = Object.values(doc.tables || {}).reduce((n, t) => n + (Array.isArray(t) ? t.length : 0), 0);
    const versions = (doc.resumes || doc.cvs || []).length;
    const name = typeof doc.profile?.full_name === 'string' && doc.profile.full_name.trim();
    const parts = [rows === 1 ? '1 entry' : `${rows} entries`, versions === 1 ? '1 version' : `${versions} versions`];
    if (doc.photo) parts.push('a picture');
    return `${name || 'no name'}: ${parts.join(', ')}`;
  } catch {
    return 'a document that could not be read';
  }
}

// Import replaces everything in this browser, so a file that is an export is not read in at
// once: a dialog says what goes and what comes, and its button downloads a copy of what is here
// first. An empty browser has nothing to lose and nothing to ask about.
let incoming = '';

function importDoc(input) {
  const file = input.files && input.files[0];
  if (!file || view === 'locked' || view === 'example') return;
  const reader = new FileReader();
  reader.onload = () => {
    input.value = ''; // so picking the same file again still fires a change
    const text = String(reader.result);
    const err = resumeCheck(text);
    if (err) {
      // the parser's own words mean nothing to the person who picked the file; they go to the console
      console.error('import refused:', err);
      alert('That file is not an OffGridResume export, so nothing was changed.');
      return;
    }
    const here = view === 'broken' ? stored : resumeDump();
    if (view !== 'broken' && !hasContent(here)) {
      runImport(text);
      return;
    }
    // storage the browser would not read is no empty browser: it may hold a resume
    const now = view !== 'broken' ? summary(here)
      : here === null ? 'what is stored could not be read, so your resume may still be there'
        : 'the stored resume that could not be read';
    incoming = text;
    document.getElementById('importwhat').textContent = 'Everything in this browser is replaced by the file. '
      + `Here now: ${now}. In the file: ${summary(text)}.`
      + (changed && view !== 'broken' ? ' Some of what is here now is not in your last export.' : '');
    dlgOpen('importbox');
  };
  reader.readAsText(file);
}

// doImport is the dialog's answer: a download of what is here first, then the file. A browser
// cannot tell whether a download reached the disk, so what is replaced is kept in this browser
// as well, and the line after the import puts it back.
async function doImport() {
  dlgClose('importbox');
  const text = incoming;
  incoming = '';
  if (!text || view === 'example') return;
  const here = view === 'broken' ? stored : resumeDump();
  if (here !== null) saveFile(here, view === 'broken' ? 'offgridresume-stored.json' : 'offgridresume.json');
  await runImport(text);
}

async function runImport(text) {
  const err = await replaceDoc('import', () => resumeLoad(text, true));
  if (err) {
    console.error('import refused:', err);
    alert('That file is not an OffGridResume export, so nothing was changed.');
  }
}

// replaceDoc puts a new document in the place of the one here, for an import or Start fresh. What
// it replaces is kept under KEPT in the same write, and a line offers to put it back. An empty
// document is not worth keeping and leaves an earlier copy where it is. A write the browser
// refuses changes nothing, on screen or in the store. load swaps the new document into the Go
// side and answers why it could not.
async function replaceDoc(kind, load) {
  if (view === 'example') return '';
  if (!stillWriter()) return giveUp().then(() => '');
  let old = view === 'broken' ? stored : resumeDump();
  // Storage the browser would not read may still hold a resume. It is read once more, to be kept,
  // and when that fails too the user says whether it goes: it may never be readable again.
  if (old === null) {
    old = await idbGet().catch((e) => { console.error('indexeddb:', e); return null; });
    if (old === null && !confirm('This browser still would not read what is stored, so it cannot be kept. Replace it anyway?')) return '';
  }
  const back = resumeDump();
  const err = load();
  if (err) return err;
  const keep = !!old && (view === 'broken' || hasContent(old));
  // the file came from an export and an empty start holds nothing, so nothing here is unexported
  const pairs = { [KEY]: resumeDump(), [UNEXPORTED_KEY]: '0', [UNDO]: keep ? kind : '' };
  if (keep) pairs[KEPT] = old;
  // Starting fresh means starting fresh: a resume an earlier version set aside behind the
  // example is part of what the next person should not find, so it goes in the same write.
  if (kind === 'fresh') Object.assign(pairs, { [STASH]: '', [PREVIEW]: '' });
  try {
    await idbWrite(pairs);
  } catch (e) {
    resumeLoad(back);
    notSaved(e);
    return '';
  }
  leaveBroken();
  if (kind === 'import') noteLoad();
  changed = false;
  saved();
  offerUndo(keep ? kind : '');
  show(route());
  return '';
}

// Start fresh empties the editor rather than filling it from a file, so someone else can use
// the editor without the career that was in it on screen. What was there is kept for Undo, and the
// dialog says how to remove that too. It has its own link under Your
// data, apart from Import. The dialog carries its own guard, driven by the same `changed` flag the
// export nag already tracks, rather than a second idea of "unsaved".
function openFresh() {
  if (view === 'locked' || view === 'example') return;
  freshRecheck();
  dlgOpen('freshbox');
}

const UNREAD_WARN = 'This browser would not read what is stored, so your resume may still be there. Reload to try again first.';

// Shown once when the dialog opens and again right after an export from inside it, so
// exporting first makes the warning and its button disappear rather than leaving them stale.
function freshRecheck() {
  const warn = document.getElementById('freshwarn');
  if (!warn) return;
  // a document that could not be read is here to download; storage that would not be read may
  // hold a resume, but there is nothing to download
  const kept = view === 'broken' && stored !== null, unread = view === 'broken' && stored === null;
  warn.hidden = !changed && !kept && !unread;
  const words = warn.querySelector('span');
  if (words) {
    words.dataset.said ??= words.textContent;
    words.textContent = unread ? UNREAD_WARN : words.dataset.said;
  }
  document.getElementById('freshexport').hidden = (!changed && !kept) || unread || !!asking;
  // the dialog covers the line at the foot of the window, so a download is asked about here too
  document.getElementById('freshask')?.remove();
  if (asking) {
    const ask = bannerLine('freshask', SAVED_ASK);
    ask.style.margin = '.6rem 1.4rem 0';
    warn.after(ask);
  }
}

// resumeLoad('') is the same empty document LoadStore hands a first-time visitor, so this
// replaces the browser's copy with exactly the state boot() would have started from.
async function doStartFresh() {
  dlgClose('freshbox');
  if (view && view !== 'broken') return;
  const err = await replaceDoc('fresh', () => resumeLoad(''));
  if (err) console.error('start fresh:', err);
}

// leaveBroken ends the state of a stored document that could not be read, once the user has
// put something else in its place on purpose: an empty start or an import.
function leaveBroken() {
  if (view !== 'broken') return;
  view = '';
  stored = null;
  banner('broken', null);
}

// The line after an import or Start fresh. It stands until the user closes it or exports, also
// after a reload, because a download that never reached the disk is found out later.
const UNDO_SAYS = {
  import: ['Imported. What was here before is kept in this browser.', 'Undo import'],
  fresh: ['Started fresh. What was here before is kept in this browser.', 'Undo'],
};

function offerUndo(kind) {
  const says = UNDO_SAYS[kind];
  banner('undo', says && { text: says[0], buttons: [[says[1], undoReplace], ['Close', closeUndo]] });
}

function closeUndo() {
  if (!banners.has('undo')) return;
  banner('undo', null);
  if (!view) idbSet(UNDO, '').catch((e) => console.error('indexeddb:', e));
}

// undoReplace puts the kept document back. What is here now becomes the kept copy in the same
// write, so the undo loses nothing either.
async function undoReplace() {
  const line = banners.get('undo');
  if (view || !line) return;
  if (!stillWriter()) return giveUp();
  banner('undo', null); // a second press finds nothing to press
  let old;
  try {
    old = await idbGet(KEPT);
    if (old) await idbWrite({ [KEY]: old, [KEPT]: resumeDump(), [UNDO]: '', [UNEXPORTED_KEY]: hasContent(old) ? '1' : '0' });
  } catch (e) {
    console.error('indexeddb:', e);
    banner('undo', line);
    alert('This browser would not let the program put the copy back, so nothing was changed. Reload to try again.');
    return;
  }
  if (!old) {
    idbSet(UNDO, '').catch((e) => console.error('indexeddb:', e));
    return;
  }
  await loadStored();
  show(route());
}

// ---------- the example ----------
//
// The example is a view, held in this tab's memory and nowhere else. Your own resume stays in
// the store, untouched, the whole time it shows: nothing about the example is ever written, so
// a reload, a closed tab or a second tab can only ever find yours. It is a working demo: it can
// be changed like any resume, and every change is dropped with it. Every write that reaches the
// store checks the view first and refuses. Export, Import and Start fresh wait, so none of them
// can act on the example by mistake.
//
// mine is your document as the Go side held it when the example came up, and it is what comes
// back: the store may be behind it when a save was refused.
let mine = null, switching = false;

async function toggleExample() {
  if (switching || (view && view !== 'example')) return;
  switching = true;
  try {
    if (view === 'example') {
      // a theme picked while looking at the example is a choice about this screen, so it stays
      const theme = JSON.parse(resumeDump()).settings?.theme;
      const moved = theme !== JSON.parse(mine).settings?.theme;
      const err = resumeLoad(moved ? withTheme(mine, theme) : mine);
      if (err) { console.error('back:', err); return; }
      mine = null;
      view = '';
      banner('example', null);
      if (moved) save();
    } else {
      const text = await fetch('demo.json', { cache: 'no-cache' }).then((r) => (r.ok ? r.text() : '')).catch(() => '');
      if (!text) { alert('The example could not be loaded, so nothing was changed.'); return; }
      // read after the wait, so an edit still being sent is part of what comes back
      const own = resumeDump();
      const err = resumeLoad(withTheme(text, JSON.parse(own).settings?.theme));
      if (err) { console.error('demo:', err); return; }
      mine = own;
      view = 'example';
      banner('example', {
        text: 'This is the example. Change anything to try it out: nothing here is kept, and your own resume is stored as it was.',
        buttons: [['Back to my resume', toggleExample]],
      });
    }
    resumePost('/theme/system', 'theme=' + (systemTheme() ? 'dark' : 'light'));
    // a version of one document is no version of the other, though their numbers may match
    const q = new URLSearchParams(location.search);
    if (q.has('resume')) {
      q.delete('resume');
      history.replaceState({}, '', address('/?' + q.toString()));
    }
    show(route());
  } finally {
    switching = false;
  }
}

// withTheme gives a document the theme in force, so switching between yours and the example
// does not flip the colours of the screen.
function withTheme(text, theme) {
  const doc = JSON.parse(text);
  doc.settings = doc.settings || {};
  if (theme) doc.settings.theme = theme;
  else delete doc.settings.theme;
  return JSON.stringify(doc);
}

// The button and its note say which of the two is on screen. app.js calls this after it draws
// the panel again.
function paintPreviewState() {
  paintView();
  const on = view === 'example';
  const btn = document.getElementById('examplebtn');
  if (btn) {
    btn.textContent = on ? 'Back to my resume' : 'Show example';
    btn.disabled = view === 'locked' || view === 'broken';
  }
  const note = document.getElementById('examplenote');
  if (note) note.hidden = !on;
}

// Before this version the example was written into the store over your own resume, which
// waited under STASH while PREVIEW said so. A browser that still holds that gets yours back
// once, and the example it had open, edits and all, is offered as a download rather than lost.
// A stash goes back only when it holds something and the store holds the example. PREVIEW alone
// is not trusted: with an empty stash it would empty the store, and a store that holds a resume
// of your own is newer work than the stash, which is left where it is.
const STASH = 'stash', PREVIEW = 'previewing';

async function putStashBack(text) {
  let stash;
  try {
    stash = await idbGet(STASH);
  } catch {
    return text;
  }
  if (!stash || stash === text || !(await isExample(text))) return text;
  try {
    // your own resume comes back from before it was set aside, and may be in no file
    await idbWrite({ [KEY]: stash, [STASH]: '', [PREVIEW]: '', [UNEXPORTED_KEY]: hasContent(stash) ? '1' : '0' });
  } catch (e) {
    console.error('indexeddb:', e);
    return text;
  }
  banner('putback', {
    text: 'Your own resume is back. The example that was open when this browser last closed was put away; download it if you changed it.',
    buttons: [['Download the example', () => saveFile(text, 'offgridresume-example.json')], ['Close', () => banner('putback', null)]],
  });
  return stash;
}

async function isExample(text) {
  try {
    const demo = await fetch('demo.json', { cache: 'no-cache' }).then((r) => r.json());
    return JSON.parse(text).profile.full_name === demo.profile.full_name;
  } catch {
    return false;
  }
}

// isSafari matters because Safari is the one browser that deletes this store on a timer rather
// than only when the user asks. Chromium fakes neither string, and Chrome on macOS carries
// "Safari" in its user agent, which is why Chrome and Chromium are excluded explicitly.
function isSafari() {
  const ua = navigator.userAgent;
  return /Safari/.test(ua) && !/Chrome|Chromium|Android/.test(ua);
}

// nag writes both lines: how long ago the last export was, if there has been one, and what is at
// stake. Wording carries the meaning, never colour alone.
async function nag() {
  const when = await idbGet(EXPORTED_KEY).catch(() => '');
  const ago = document.getElementById('exportedago');
  const warn = document.getElementById('exportnag');
  if (!ago || !warn) return;

  let days = -1;
  if (when) days = Math.floor((Date.now() - Date.parse(when)) / 86400000);
  ago.textContent = days < 0 ? ''
    : days < 1 ? 'Exported today.'
    : days === 1 ? 'Exported yesterday.'
    : `Exported ${days} days ago.`;

  // Safari's rule is seven days without a VISIT, and this is a visit, so the countdown is from
  // now rather than from the last export. Saying "7 days" flatly is the honest version.
  const safari = isSafari()
    ? ' Safari deletes this browser\'s copy after 7 days without a visit.'
    : '';
  warn.textContent = (days === 0 && !safari)
    ? ''
    : 'Your data lives only in this browser. Export a copy when you are done, and import it next time.' + safari;
}

// Leaving with unexported changes is the last chance to say so. The browser decides the
// wording; all a page can do is ask for the prompt at all, and only after a real interaction.
addEventListener('beforeunload', (e) => {
  if (!changed || view === 'locked') return;
  e.preventDefault();
  e.returnValue = '';
});

// ---------- dialogs: click the backdrop to close ----------
//
// A native <dialog> has no box of its own outside its content — app.css puts padding:0 on it
// and every visible margin is on the children instead — so the dialog element's own rectangle
// IS the visible card, nothing more. Pointer events over its ::backdrop (the dimmed area
// outside that card, all the way to the corners of the viewport) have no pseudo-element node to
// target, so the browser reports the dialog itself as e.target. That single fact is the whole
// mechanism: "the click landed on the dialog and on none of its children" already means "the
// click landed on the backdrop", for every dialog alike, with nothing to wire per dialog.
//
// The one click that must NOT count: a text selection started on a field inside the dialog and
// dragged out past the card before the button comes up. The click event that follows still
// reports the dialog as its target, because that is where the mouse happened to come up, even
// though the gesture began on a field. So the mousedown is watched too, and only a mousedown
// *and* the click that follows it both landing on the dialog itself count as the backdrop.
let dialogDownWasBackdrop = false;
document.addEventListener('mousedown', (e) => {
  dialogDownWasBackdrop = e.target instanceof HTMLDialogElement;
});
document.addEventListener('click', (e) => {
  const dlg = e.target;
  if (!dialogDownWasBackdrop || !(dlg instanceof HTMLDialogElement)) return;
  if (dlg.dataset.dirty) {
    if (!confirm('Discard the changes in this dialog?')) return;
    dlg.querySelector('form')?.reset();
  }
  dlg.close();
});

// Any field changing inside an open dialog is what "dirty" means here; a backdrop click reads
// that flag rather than diffing values. 'input' catches text as it is typed; 'change' catches
// the controls that only ever fire that one (a select, a checkbox, a range settling on release).
function markDialogDirty(e) {
  e.target.closest('dialog')?.setAttribute('data-dirty', '1');
}
document.addEventListener('input', markDialogDirty);
document.addEventListener('change', markDialogDirty);
// The flag means "unsaved edits in a dialog that is currently open", so it is cleared the
// moment a dialog closes for any reason at all: Escape, the Cancel button, a submit that
// succeeded, or the backdrop handler above. Escape and Cancel are handled here because neither
// one re-renders the editor: an edit dialog closed that way keeps its own DOM nodes rather than
// being replaced by a fresh render the way a successful submit's whole-editor swap does, so
// without this its next open would start out already marked dirty from the last visit.
document.addEventListener('close', (e) => {
  if (e.target instanceof HTMLDialogElement) delete e.target.dataset.dirty;
}, true);

// ---------- startup ----------
//
// The editor starts EMPTY. Nothing is loaded that the user did not put there, which is the
// same principle the whole program rests on; the example is a button in the right-hand column
// for anyone who wants to see what a filled-in resume looks like.
async function boot() {
  if (!(await claimWriter())) {
    view = 'locked';
    lockedBanner(false);
  }
  const text = await loadStored();
  // A first visit is a browser that holds no document and has not been welcomed. Someone who
  // arrives with a document, from an earlier version, has already found their way round.
  let first = false;
  try { first = !view && text === '' && !(await idbGet(WELCOMED_KEY)); } catch (e) { console.error('indexeddb:', e); }
  // What the operating system is set to, handed over before the first render so a user who has
  // never touched the toggle gets their machine's colours instead of an arbitrary default. The
  // Go side keeps it out of the document, and forgets it the moment the tab closes.
  resumePost('/theme/system', 'theme=' + (systemTheme() ? 'dark' : 'light'));
  show(route());
  // The welcome is shown once: the flag is set as it opens, so closing the tab with it open
  // does not bring it back. Help can open it again.
  if (first) {
    dlgOpen('welcomebox');
    idbSet(WELCOMED_KEY, '1').catch((e) => console.error('indexeddb:', e));
  }
}

// loadStored reads the stored document into the Go side and answers its text.
async function loadStored() {
  let text = '', unread = false;
  try {
    text = await idbGet();
  } catch (e) {
    console.error('indexeddb:', e);
    unread = true;
  }
  if (!unread && !view) text = await putStashBack(text);
  // A stored document that cannot be read is not an empty one. Starting empty would let the
  // first key press write over the only copy, so the tab only shows until the user chooses. A
  // tab that only shows anyway leaves the choice to the tab that writes.
  const err = unread ? '' : resumeLoad(text);
  if (!unread && !err) noteLoad();
  if (!unread) {
    const flag = await idbGet(UNEXPORTED_KEY).catch(() => '');
    changed = flag === '1' || (flag !== '0' && hasContent(text));
  }
  if ((unread || err) && view !== 'locked') {
    if (err) console.error('document:', err);
    view = 'broken';
    stored = unread ? null : text;
    banner('broken', unread ? {
      warn: true, text: 'This browser did not let the program read its storage, so nothing can be changed. Reload to try again, or Start fresh to begin empty.',
      buttons: [['Start fresh', openFresh]],
    } : {
      warn: true, text: 'Your stored resume could not be read, so it is kept as it is and nothing can be changed. Download it to keep it, then Start fresh or Import.',
      buttons: [['Download it', exportDoc], ['Start fresh', openFresh]],
    });
  }
  if (!view) offerUndo(await idbGet(UNDO).catch(() => ''));
  return text;
}

// resumeReady is called by the Go side once the exported functions exist.
window.resumeReady = () => { guardWrites(); boot(); };

// goRuntime, not `go`: app.js already has a top-level function of that name, and a top-level
// `const go` beside it is a SyntaxError that stops both files from running at all.
const goRuntime = new Go();

// instantiateStreaming is the fast path and it REFUSES a response that is not served as
// application/wasm. Not every static file server sends that, and then the
// streaming call rejects outright, which is a blank page rather than a slow one. So the buffered path is not an optimisation to skip, it is what
// makes the app work on any static file server at all.
async function start() {
  const res = await fetch('app.wasm');
  try {
    const mod = await WebAssembly.instantiateStreaming(Promise.resolve(res.clone()), goRuntime.importObject);
    return goRuntime.run(mod.instance);
  } catch {
    const mod = await WebAssembly.instantiate(await res.arrayBuffer(), goRuntime.importObject);
    return goRuntime.run(mod.instance);
  }
}

// These functions are called from app.js, from the inline handlers of the page and, idbPut, from
// the browser check, never from this file. As plain scripts they are global already; naming them
// here says that out loud and lets a linter that reads the file alone see that they are used.
Object.assign(window, { doImport, doStartFresh, dropPDF, exportDoc, idbPut, importDoc, openFresh, paintPreviewState, save, toggleExample });

start().catch((e) => {
  document.body.textContent = 'Could not start: ' + e;
  console.error(e);
});
