// boot.js owns everything app.js does not: starting the WASM, reading and writing IndexedDB,
// putting a rendered pane on screen, and turning the bytes Go hands back into blob URLs.
//
// The split is deliberate. app.js is the desktop program's file with eight sites changed; if
// something breaks, keeping the new work out of it is what makes clear which side broke.

const DB_NAME = 'offgridresume', STORE = 'doc', KEY = 'document';

// ---------- IndexedDB: one document, one key ----------

function idb() {
  return new Promise((ok, no) => {
    const req = indexedDB.open(DB_NAME, 1);
    req.onupgradeneeded = () => req.result.createObjectStore(STORE);
    req.onsuccess = () => ok(req.result);
    req.onerror = () => no(req.error);
  });
}

function idbGet(key = KEY) {
  return idb().then((db) => new Promise((ok, no) => {
    const req = db.transaction(STORE, 'readonly').objectStore(STORE).get(key);
    req.onsuccess = () => ok(req.result || '');
    req.onerror = () => no(req.error);
  }));
}

function idbSet(key, value) {
  return idb().then((db) => new Promise((ok, no) => {
    const tx = db.transaction(STORE, 'readwrite');
    tx.objectStore(STORE).put(value, key);
    tx.oncomplete = () => ok();
    tx.onerror = () => no(tx.error);
  }));
}

function idbPut(text) {
  return idb().then((db) => new Promise((ok, no) => {
    const tx = db.transaction(STORE, 'readwrite');
    tx.objectStore(STORE).put(text, KEY);
    tx.oncomplete = () => ok();
    tx.onerror = () => no(tx.error);
  }));
}

// save is called after every write that succeeded. The browser's own store is the working
// copy; the export is the real save, because Safari deletes IndexedDB after seven days
// without a visit and no invisible store solves that.
function save() {
  changed = true;
  return idbPut(cvDump()).catch((e) => console.error('indexeddb:', e));
}

// ---------- blob URLs ----------
//
// Every render makes one, so every render must retire one. The rule here is that a blob URL
// belongs to whatever element currently displays it: newPDF mints one, dropPDF retires one,
// and nothing else creates a URL for a PDF. reloadPreview's anti-flicker keeps two alive for
// about a second on purpose, which is why retiring is a separate call and not a side effect
// of minting.

// newPDF renders a CV and returns a blob URL for it. An empty id is the live pool preview,
// which is what the pane beside the editor always shows.
function newPDF(id) {
  const bytes = cvPDF(id || '');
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
// which CV it was for, and reloadPreview needs to know.
function wire(root) {
  for (const img of root.querySelectorAll('img[src="/photo"]')) {
    if (photoURL) URL.revokeObjectURL(photoURL);
    photoURL = URL.createObjectURL(new Blob([cvPhoto()], { type: 'image/jpeg' }));
    img.src = photoURL;
  }
  for (const obj of root.querySelectorAll('object[type="application/pdf"]')) {
    const [base, hash] = (obj.getAttribute('data') || '').split('#');
    if (base.startsWith('blob:')) continue; // already wired
    obj.dataset.cv = base.startsWith('/saved/') ? base.split('/')[2] : '';
    obj.dataset.hash = hash ? '#' + hash : '';
    const url = newPDF(obj.dataset.cv);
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
  wire(document);
}

function show(url) {
  paint(cvGet(url, 'page'));
  nag();
}

// ---------- export and import ----------
//
// The durability story, and the reason it is a first-class control rather than a menu item:
// browser storage is the working copy, not the save. Clearing site data removes it, and Safari
// deletes it by itself after seven days without a visit. The exported file is what the user
// actually owns.

const EXPORTED_KEY = 'exported_at';

// changed tracks whether anything has been written since the last export, so the warning on
// leaving is only shown to someone who would actually lose something.
let changed = false;

function exportDoc() {
  const url = URL.createObjectURL(new Blob([cvDump()], { type: 'application/json' }));
  const a = document.createElement('a');
  a.href = url;
  a.download = 'offgridresume.json';
  a.click();
  // Revoked late rather than in the same tick: the click starts the download asynchronously
  // and a URL revoked immediately can be gone before it is read.
  setTimeout(() => URL.revokeObjectURL(url), 10000);
  changed = false;
  idbSet(EXPORTED_KEY, new Date().toISOString()).then(nag);
}

function importDoc(input) {
  const file = input.files && input.files[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = async () => {
    const err = cvLoad(String(reader.result));
    if (err) { alert('That file is not an OffGridResume export: ' + err); return; }
    await idbPut(cvDump());
    changed = false;
    show(location.pathname + location.search);
  };
  reader.readAsText(file);
}


// isSafari matters because Safari is the one browser that deletes this store on a timer rather
// than only when the user asks. Chromium fakes neither string, and Chrome on macOS carries
// "Safari" in its user agent, which is why Chrome and Chromium are excluded explicitly.
function isSafari() {
  const ua = navigator.userAgent;
  return /Safari/.test(ua) && !/Chrome|Chromium|Android/.test(ua);
}

// nag writes both lines: how long ago the last export was, and what is at stake if there has
// not been one. Wording carries the meaning, never colour alone.
async function nag() {
  const when = await idbGet(EXPORTED_KEY);
  const ago = document.getElementById('exportedago');
  const warn = document.getElementById('exportnag');
  if (!ago || !warn) return;

  let days = -1;
  if (when) days = Math.floor((Date.now() - Date.parse(when)) / 86400000);
  ago.textContent = days < 0 ? 'Never exported.'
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
    : 'Export a copy: this lives in your browser, and clearing site data loses it.' + safari;
}

// Leaving with unexported changes is the last chance to say so. The browser decides the
// wording; all a page can do is ask for the prompt at all, and only after a real interaction.
addEventListener('beforeunload', (e) => {
  if (!changed) return;
  e.preventDefault();
  e.returnValue = '';
});

// ---------- startup ----------

async function boot() {
  let text = '';
  try {
    text = await idbGet();
  } catch (e) {
    console.error('indexeddb:', e);
  }
  if (!text) { firstRun(); return; }
  const err = cvLoad(text);
  if (err) console.error('document:', err);
  show(location.pathname + location.search);
}

// DRAFT, for review at Gate A: the first visit.
//
// There is no account and no sign-up, so nothing fills the editor on its own and an empty
// four-pane workbench is a poor first thing to meet. The example is a real CV with six jobs
// and twelve skills, which shows what the program is for in one screen; starting empty is
// there because someone who came to type their own career should not have to delete a
// stranger's first. Loading the example automatically was the alternative and was rejected:
// data appearing that the user did not put there reads badly for a program whose entire pitch
// is that it holds your data and nobody else's.
async function firstRun() {
  const box = document.createElement('div');
  box.id = 'firstrun';
  box.innerHTML = `
    <h1>OffGridResume</h1>
    <p class="lede">A CV builder that runs entirely in your browser. No account, no upload,
    no server: your career data stays on this machine, and you export it as a file you own.</p>
    <div class="actions">
      <button type="button" class="primary" id="fr-example">Load the example</button>
      <button type="button" id="fr-empty">Start empty</button>
    </div>
    <p class="hint">The example is fictional. You can clear it at any time.</p>`;
  const css = document.createElement('style');
  css.textContent = `
    #firstrun { max-width: 34rem; margin: 0 auto; padding: 4rem 2rem;
      display: flex; flex-direction: column; gap: 1rem; }
    #firstrun .actions { display: flex; gap: .75rem; justify-content: flex-start; }`;
  document.head.appendChild(css);
  document.body.appendChild(box);

  const start = async (text) => {
    const err = cvLoad(text);
    if (err) console.error('document:', err);
    await idbPut(cvDump());
    show(location.pathname + location.search);
  };
  box.querySelector('#fr-example').onclick = async () => {
    start(await fetch('demo.json').then((r) => r.text()).catch(() => ''));
  };
  box.querySelector('#fr-empty').onclick = () => start('');
}

// cvReady is called by the Go side once the exported functions exist.
window.cvReady = () => { boot(); };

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
  } catch (e) {
    const mod = await WebAssembly.instantiate(await res.arrayBuffer(), goRuntime.importObject);
    return goRuntime.run(mod.instance);
  }
}

start().catch((e) => {
  document.body.textContent = 'Could not start: ' + e;
  console.error(e);
});
