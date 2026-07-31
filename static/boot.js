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

function idbGet() {
  return idb().then((db) => new Promise((ok, no) => {
    const req = db.transaction(STORE, 'readonly').objectStore(STORE).get(KEY);
    req.onsuccess = () => ok(req.result || '');
    req.onerror = () => no(req.error);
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
  if (location.hash !== '#bare') dataPanel();
}

// ---------- export and import: the part with no desktop equivalent ----------
//
// DRAFT, for review at Gate A. It is injected from JS rather than written into app.html
// because that template is still byte-identical to the desktop editor's, which is what the
// visual regression suite proves. The #bare fragment leaves it out so that comparison stays
// honest; a fragment is used rather than a query parameter because it never reaches the Go
// router, so the HTML being compared is unchanged as well as the pixels.
//
// Why it exists at all: this is the durability story. IndexedDB is the working copy and
// Safari deletes it after seven days without a visit, so the exported file is the real save,
// and the line that says how long ago you took one is the warning that matters.

const EXPORTED_KEY = 'exported_at';

function exportDoc() {
  const text = cvDump();
  const url = URL.createObjectURL(new Blob([text], { type: 'application/json' }));
  const a = document.createElement('a');
  a.href = url;
  a.download = 'offgridresume.json';
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 10000);
  idb().then((db) => db.transaction(STORE, 'readwrite').objectStore(STORE)
    .put(new Date().toISOString(), EXPORTED_KEY));
  const line = document.getElementById('exportedago');
  if (line) line.textContent = 'Exported just now.';
}

function importDoc(input) {
  const file = input.files && input.files[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = async () => {
    const err = cvLoad(String(reader.result));
    if (err) { alert('That file is not an OffGridResume export: ' + err); return; }
    await idbPut(cvDump());
    show(location.pathname + location.search);
  };
  reader.readAsText(file);
}

function exportedAgo() {
  return idb().then((db) => new Promise((ok) => {
    const req = db.transaction(STORE, 'readonly').objectStore(STORE).get(EXPORTED_KEY);
    req.onsuccess = () => {
      if (!req.result) { ok('Never exported. Your data lives only in this browser.'); return; }
      const days = Math.floor((Date.now() - Date.parse(req.result)) / 86400000);
      ok(days < 1 ? 'Exported today.'
        : days === 1 ? 'Exported yesterday.'
        : `Exported ${days} days ago.`);
    };
    req.onerror = () => ok('');
  }));
}

// go() in app.js swaps the whole .vault, which takes the panel with it. Wrapping it here
// keeps that new-screen concern out of app.js, which stays the desktop program's file with
// eight sites changed.
const appGo = go;
window.go = async function (url, push) {
  const out = await appGo(url, push);
  if (location.hash !== '#bare') dataPanel();
  return out;
};

// DRAFT, for review at Gate A: the small-screen answer. The editor is four panes beside a
// full-height PDF, and iOS Safari will not render a PDF inline in an <object> at all, so a
// phone gets an honest sentence rather than a broken editor.
function smallScreen() {
  if (document.getElementById('smallscreen')) return;
  const css = document.createElement('style');
  css.textContent = `
    #smallscreen { display: none; }
    @media (max-width: 860px) {
      body.app > .grid4 { display: none; }
      #smallscreen { display: flex; flex-direction: column; justify-content: center;
        min-height: 100vh; padding: 2rem; gap: .75rem; text-align: left; }
    }`;
  const box = document.createElement('div');
  box.id = 'smallscreen';
  box.innerHTML = `
    <h1>Open this on a computer</h1>
    <p class="lede">OffGridResume is a four-pane editor beside a full-size page preview, and
    it needs a desktop screen to be usable. Your data stays in this browser either way.</p>`;
  document.head.appendChild(css);
  document.body.appendChild(box);
}

function dataPanel() {
  smallScreen();
  const vault = document.querySelector('.vault');
  if (!vault || document.getElementById('datapanel')) return;
  const box = document.createElement('section');
  box.id = 'datapanel';
  box.className = 'look';
  // .vaultsave, not .vaultacts: the latter is styled for the 2.2rem icon buttons on a saved
  // version and squashes a worded button into an unreadable stack.
  box.innerHTML = `
    <h2>Your data</h2>
    <p class="hint" id="exportedago">&nbsp;</p>
    <div class="vaultsave" style="border:0; background:none; padding:.5rem 0 0">
      <button type="button" class="primary" onclick="exportDoc()">Export a copy</button>
    </div>
    <div class="vaultsave" style="border:0; background:none; padding:.35rem 0 0">
      <button type="button" onclick="document.getElementById('importfile').click()">Import a file</button>
      <input type="file" id="importfile" accept="application/json,.json" hidden onchange="importDoc(this)">
    </div>`;
  vault.insertBefore(box, vault.querySelector('.vaultlist'));
  exportedAgo().then((s) => { const l = document.getElementById('exportedago'); if (l) l.textContent = s; });
}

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
