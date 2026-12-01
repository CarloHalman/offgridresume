/* global editorReady, Go, address, dlgClose, dlgOpen, themePaint, resumeDump, resumeGet, resumeLoad, resumePDF, resumePhoto, resumePost, route, railApply */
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
// without a visit and no invisible store solves that. A tab that only shows writes nothing.
function save() {
  if (view) return Promise.resolve();
  changed = true;
  return idbPut(resumeDump()).then(saved, notSaved);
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
// writes, so two can never save over each other's work.
let view = '', stored = null;

const VIEW_SAYS = {
  broken: 'Your stored resume could not be read, so nothing can be changed yet. Download it first, then Start fresh or Import.',
  locked: 'OffGridResume is open in another tab, so this tab only shows. Make your changes there.',
};

// The writes a tab that only shows still takes: none of them change what is stored. The theme
// lives in memory until a save, and a download only reads.
const KEEPS_NOTHING = /^\/(theme|theme\/system|pdf\/download|saved\/\d+\/(export|generate))$/;

function writable(url) {
  return !view || KEEPS_NOTHING.test(url.split('?')[0]);
}

// guardWrites wraps the one door every write goes through, once, as soon as the Go side has
// opened it.
function guardWrites() {
  const post = window.resumePost;
  window.resumePost = (url, body) => (writable(url) ? post(url, body)
    : { ok: false, status: 403, text: VIEW_SAYS[view], location: '' });
}

// A field that cannot be written to says so before a key is pressed: in a tab that only shows,
// the fields of the editor and the look are read only, and a typed key goes nowhere.
function paintView() {
  document.body.classList.toggle('viewonly', !!view);
  document.body.dataset.view = view;
  // the buttons that would replace or hand out the stored document wait for the tab that writes
  for (const id of ['exportbtn', 'importbtn', 'startfresh', 'examplebox']) {
    const el = document.getElementById(id);
    if (el) el.disabled = view === 'locked';
  }
  if (!view) return;
  for (const el of document.querySelectorAll('.editor :is(input, textarea, select), .look :is(input, textarea, select)')) {
    if (el.closest('dialog') || el.type === 'hidden' || el.type === 'file') continue;
    if (el.tagName === 'SELECT' || /^(checkbox|radio|range|color)$/.test(el.type)) el.disabled = true;
    else el.readOnly = true;
  }
}
document.addEventListener('beforeinput', (e) => {
  if (view && e.target.closest?.('.editor, .look') && !e.target.closest('dialog')) e.preventDefault();
}, true);

// ---------- one tab writes ----------
//
// Every tab holds the whole document and writes all of it, so two tabs writing would each throw
// away what the other saved. The tab that writes holds a lock for as long as it is open; a tab
// opened beside it only shows, and takes over when asked once the other one has closed. A
// browser without locks has no way to tell and writes as it always did.
const LOCK = 'offgridresume-writer';

function claimWriter() {
  if (!navigator.locks) return Promise.resolve(true);
  return new Promise((ok) => {
    navigator.locks.request(LOCK, { ifAvailable: true }, (lock) => {
      ok(!!lock);
      // the lock is held until the page goes, by a promise that never settles
      return lock ? new Promise(() => {}) : null;
    }).catch((e) => { console.error('locks:', e); ok(true); });
  });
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
  box.replaceChildren(...[...banners].map(([id, b]) => {
    const line = document.createElement('div');
    line.id = 'banner-' + id;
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
  }));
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
  document.replaceChild(document.importNode(doc.documentElement, true), document.documentElement);
  railApply(); // the new root element has not been told whether the sidebar is collapsed
  wire(document);
}

function show(url) {
  paint(resumeGet(url, 'page'));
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
  // paint() replaces the pane, and the example switch and its note are inside what it replaces,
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

const EXPORTED_KEY = 'exported_at', WELCOMED_KEY = 'welcomed';

// changed tracks whether anything has been written since the last export, so the warning on
// leaving is only shown to someone who would actually lose something.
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

// A document that could not be read is downloaded as it is stored, byte for byte: it is the
// only copy, and whatever is wrong with it may be put right by hand.
function exportDoc() {
  if (view === 'broken') {
    if (stored !== null) saveFile(stored, 'offgridresume-stored.json');
    return;
  }
  if (view) return;
  saveFile(resumeDump(), 'offgridresume.json');
  changed = false;
  idbSet(EXPORTED_KEY, new Date().toISOString()).then(nag, (e) => console.error('indexeddb:', e));
}

function importDoc(input) {
  const file = input.files && input.files[0];
  if (!file || view === 'locked') return;
  const reader = new FileReader();
  reader.onload = async () => {
    const err = resumeLoad(String(reader.result), true);
    if (err) {
      input.value = ''; // so picking the same file again still fires a change
      // the parser's own words mean nothing to the person who picked the file; they go to the console
      console.error('import refused:', err);
      alert('That file is not an OffGridResume export, so nothing was changed.');
      return;
    }
    leaveBroken();
    changed = false;
    await idbPut(resumeDump()).then(saved, notSaved);
    show(route());
  };
  reader.readAsText(file);
}

// Start fresh empties the editor rather than filling it from a file, so someone else can pick
// up this browser without seeing the career that was in it. It has its own link under Your
// data, apart from Import. The dialog carries its own guard, driven by the same `changed` flag the
// export nag already tracks, rather than a second idea of "unsaved".
function openFresh() {
  if (view === 'locked') return;
  freshRecheck();
  dlgOpen('freshbox');
}

// Shown once when the dialog opens and again right after an export from inside it, so
// exporting first makes the warning and its button disappear rather than leaving them stale.
function freshRecheck() {
  const unread = view === 'broken' && stored !== null;
  document.getElementById('freshwarn').hidden = !changed && !unread;
  document.getElementById('freshexport').hidden = !changed && !unread;
}

// resumeLoad('') is the same empty document LoadStore hands a first-time visitor, so this
// replaces the browser's copy with exactly the state boot() would have started from.
async function doStartFresh() {
  dlgClose('freshbox');
  if (view && view !== 'broken') return;
  const err = resumeLoad('');
  if (err) { console.error('start fresh:', err); return; }
  leaveBroken();
  changed = false;
  // Starting fresh means starting fresh: a resume set aside behind the example is part of what
  // the next person should not find, so the stash goes with everything else, in one write.
  await idbWrite({ [STASH]: '', [PREVIEW]: '', [KEY]: resumeDump() }).then(saved, notSaved);
  show(route());
}

// leaveBroken ends the state of a stored document that could not be read, once the user has
// put something else in its place on purpose: an empty start or an import.
function leaveBroken() {
  if (view !== 'broken') return;
  view = '';
  stored = null;
  banner('broken', null);
}

// The example is a preview, not an import. Checking the box sets your own resume aside in the
// browser's store, loads the example over the top and remembers that it did; unchecking puts
// yours back exactly as it was. Nothing you typed is ever replaced by looking at an example,
// which is what the old "load the example" button did and what made it dangerous: it wrote
// over the store, and its only guard was a character count that a genuine small resume slipped
// under without a word.
//
// STASH holds the real document while the example is on screen. PREVIEW is the flag, and it
// lives in the same store rather than in a variable, so a reload while previewing still knows
// there is something to put back.
const STASH = 'stash', PREVIEW = 'previewing';

async function previewing() {
  return (await idbGet(PREVIEW).catch(() => '')) === '1';
}

// Anything typed while the example is on screen belongs to the example, and goes when it does.
// Said out loud on the label rather than discovered afterwards.
async function toggleExample(box) {
  if (view) { box.checked = false; return; }
  if (box.checked) {
    await idbSet(STASH, resumeDump());
    const text = await fetch('demo.json', { cache: 'no-cache' }).then((r) => r.text()).catch(() => '');
    if (!text) { box.checked = false; return; }
    const err = resumeLoad(text);
    if (err) { console.error('demo:', err); box.checked = false; return; }
    // The example becomes the working copy until the switch goes off, so a reload shows it again
    // rather than an empty editor under a ticked switch. Yours is safe in STASH meanwhile.
    await idbPut(resumeDump());
    await idbSet(PREVIEW, '1');
  } else {
    const mine = await idbGet(STASH);
    // An empty stash means the example was checked on an empty store, so an empty editor is
    // exactly what belongs back.
    const err = resumeLoad(mine || '');
    if (err) { console.error('restore:', err); return; }
    await idbSet(PREVIEW, '');
    await idbSet(STASH, '');
    await idbPut(resumeDump());
  }
  show(route());
}

// The switch and its note are driven from the store, not from whatever the last click did, so a
// reload lands in the same state it left.
async function paintPreviewState() {
  paintView();
  const on = await previewing();
  const box = document.getElementById('examplebox');
  if (box) box.checked = on;
  const note = document.getElementById('examplenote');
  if (note) note.hidden = !on;
  document.body.classList.toggle('previewing', on);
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
  // The example may have been on screen when the tab was closed. The store already holds it,
  // so nothing is loaded here; show() puts the switch back in the state the store implies.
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
  // A stored document that cannot be read is not an empty one. Starting empty would let the
  // first key press write over the only copy, so the tab only shows until the user chooses. A
  // tab that only shows anyway leaves the choice to the tab that writes.
  const err = unread ? '' : resumeLoad(text);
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
  return text;
}

// resumeReady is called by the Go side once the exported functions exist.
window.resumeReady = () => { guardWrites(); boot(); };

// goRuntime, not `go`: app.js already has a top-level function of that name, and a top-level
// `const go` beside it is a SyntaxError that stops both files from running at all.
const goRuntime = new Go();

// instantiateStreaming is the fast path and it REFUSES a response that is not served as
// application/wasm. nginx sends that already; python3 -m http.server sends
// application/octet-stream and the streaming call rejects outright, which is a blank page
// rather than a slow one. So the buffered path is not an optimisation to skip, it is what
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

// These functions are called from app.js and from the inline handlers of the page, never from
// this file. As plain scripts they are global already; naming them here says that out loud and
// lets a linter that reads the file alone see that they are used.
Object.assign(window, { doStartFresh, dropPDF, exportDoc, importDoc, openFresh, paintPreviewState, save, toggleExample });

start().catch((e) => {
  document.body.textContent = 'Could not start: ' + e;
  console.error(e);
});
