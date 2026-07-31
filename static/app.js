// The picture framer. It exists so the preview and the server agree: the same zoom and the
// same two offsets drive both, so what you frame is exactly what gets cropped.
//
// The maths, matched to preparePhoto in store.go:
//   side = min(w, h) / zoom            the square cut out of the source, in source pixels
//   x    = (w - side) * offx           where that square sits
//   y    = (h - side) * offy
// On screen the mask is one square of F pixels showing `side` source pixels, so the image is
// drawn at scale F / side and shifted by -x and -y at that same scale.

// Dialogs: the picture framer, the extra-line form and the save box all use the same pair.
function dlgOpen(id) { document.getElementById(id).showModal(); }
function dlgClose(id) { document.getElementById(id).close(); }

function cropLoad(input) {
  const file = input.files && input.files[0];
  if (!file) return;
  const img = document.getElementById('cropimg');
  img.onload = () => {
    document.getElementById('cropzoom').value = 1;
    document.getElementById('cropx').value = 0.5;
    document.getElementById('cropy').value = 0.28;
    cropDraw();
  };
  img.src = URL.createObjectURL(file);
}

function cropDraw() {
  const img = document.getElementById('cropimg');
  if (!img.naturalWidth) return;
  const mask = img.parentElement;
  const F = mask.clientWidth;
  const w = img.naturalWidth, h = img.naturalHeight;
  const zoom = parseFloat(document.getElementById('cropzoom').value);
  const offx = parseFloat(document.getElementById('cropx').value);
  const offy = parseFloat(document.getElementById('cropy').value);

  const side = Math.min(w, h) / zoom;
  const scale = F / side;
  img.style.width = w * scale + 'px';
  img.style.height = h * scale + 'px';
  img.style.left = -(w - side) * offx * scale + 'px';
  img.style.top = -(h - side) * offy * scale + 'px';
}

// Dragging is the same two offsets, just expressed with the mouse.
(function () {
  let from = null;
  document.addEventListener('pointerdown', (e) => {
    const img = e.target.closest('#cropimg');
    if (!img || !img.naturalWidth) return;
    from = {
      x: e.clientX, y: e.clientY,
      offx: parseFloat(document.getElementById('cropx').value),
      offy: parseFloat(document.getElementById('cropy').value),
    };
    img.setPointerCapture(e.pointerId);
    e.preventDefault();
  });
  document.addEventListener('pointermove', (e) => {
    if (!from) return;
    const img = document.getElementById('cropimg');
    const F = img.parentElement.clientWidth;
    const w = img.naturalWidth, h = img.naturalHeight;
    const zoom = parseFloat(document.getElementById('cropzoom').value);
    const side = Math.min(w, h) / zoom;
    const scale = F / side;
    // room is how many source pixels the crop can still travel; zero means no room to drag
    const roomX = (w - side) * scale, roomY = (h - side) * scale;
    const clamp = (v) => Math.max(0, Math.min(1, v));
    if (roomX > 0) document.getElementById('cropx').value = clamp(from.offx - (e.clientX - from.x) / roomX);
    if (roomY > 0) document.getElementById('cropy').value = clamp(from.offy - (e.clientY - from.y) / roomY);
    cropDraw();
  });
  document.addEventListener('pointerup', () => { from = null; });
})();

// A language level select shows only the code ("C1") while closed, so it does not crowd
// the pairs layout, and the full "code — description" text while the list is open, so the
// choice is still explained. The selected option's own text is what carries the two states;
// every other option already holds the full text (rendered by the server), since only the
// selected one is ever visible while the control is closed.
function levelExpand(sel) {
  const o = sel.options[sel.selectedIndex];
  if (o && o.dataset.full) o.textContent = o.dataset.full;
}
function levelCollapse(sel) {
  const o = sel.options[sel.selectedIndex];
  if (o && o.dataset.full) o.textContent = o.value;
}

function dlgToggle(id) {
  const d = document.getElementById(id);
  d.open ? d.close() : d.showModal();
}

function helpTab(btn, id) {
  btn.parentElement.querySelectorAll('button').forEach((b) => b.classList.toggle('on', b === btn));
  for (const body of btn.closest('dialog').querySelectorAll('.tabbody')) body.hidden = body.id !== id;
}

// Visibility is a background call, so ticking a row does not lose your place or your scroll.
// The preview is what has to change, so that is what gets reloaded.
function setVisible(table, id, on, el) {
  const body = new URLSearchParams();
  if (on) body.set('on', '1');
  cvPost(`/entries/${table}/${id}/visible`, body.toString());
  save();
  el.closest('.record').classList.toggle('off', !on);
  reloadPreview();
}

// Errors belong beside the thing that failed, not in a browser alert you have to dismiss
// before you can even see the form again.
function showError(form, msg) {
  let box = form.querySelector('.formerror');
  if (!box) {
    box = document.createElement('p');
    box.className = 'formerror';
    (form.querySelector('.actions') || form).before(box);
  }
  box.textContent = msg;
  setTimeout(() => box.remove(), 6000);
}

function askDelete(table, id, what) {
  document.getElementById('delform').action = `/entries/${table}/${id}/delete`;
  document.getElementById('delwhat').textContent = what;
  dlgOpen('delbox');
}

// The preview used to blink white on every change, because replacing an object's data makes
// the browser tear down the old render before the new one arrives. So the new page is built
// underneath, invisible, and only swapped in once it has had a chance to paint. The old one
// stays on screen until then, which is what removes the flash.
let previewBusy = false;
function reloadPreview() {
  const page = document.querySelector('.viewer .page');
  const cur = page && page.querySelector('object');
  if (!cur || previewBusy) return;
  previewBusy = true;

  // The cache-busting query string is gone with the server: a render now produces bytes, and
  // a fresh blob URL is what makes the object reload them. The old URL is revoked in swap(),
  // not here, because the old object is still on screen until then and revoking early is
  // exactly the flash this whole function exists to remove.
  const next = cur.cloneNode(false);
  next.setAttribute('data', newPDF(cur.dataset.cv || '') + (cur.dataset.hash || ''));
  next.style.position = 'absolute';
  next.style.inset = '0';
  next.style.opacity = '0';
  page.style.position = 'relative';
  page.appendChild(next);

  const swap = () => {
    next.style.position = next.style.inset = next.style.opacity = '';
    dropPDF(cur.getAttribute('data'));
    cur.remove();
    previewBusy = false;
  };
  // objects do not reliably fire load for a PDF plugin, so the timer is the real trigger
  next.addEventListener('load', () => setTimeout(swap, 120), { once: true });
  setTimeout(swap, 900);
}

// Moving between categories swaps only the editor pane. The CV pane is never touched, so it
// never reloads and never blinks. The server ignores X-Pane and always sends the whole page
// back, so the same response also carries a fresh saved-versions aside: any write that adds,
// stores, loads or deletes a saved version routes through here too, which is what keeps that
// list current without a per-write special case.
async function go(url, push) {
  // A fold-out is client-side state, not something the server remembers, so a re-render
  // would otherwise close it right after you added the bullet you opened it to add.
  const openFolds = [...document.querySelectorAll('.editor .foldout:not([hidden])')].map((f) => f.id);
  const doc = new DOMParser().parseFromString(cvGet(url, 'editor'), 'text/html');
  const fresh = doc.querySelector('.editor');
  if (!fresh) { location.href = url; return; }
  document.querySelector('.editor').replaceWith(fresh);
  wire(fresh); // the portrait is an <img src="/photo">, which no server is going to answer
  for (const id of openFolds) fresh.querySelector('#' + id)?.removeAttribute('hidden');
  const freshVault = doc.querySelector('.vault');
  if (freshVault) { document.querySelector('.vault').replaceWith(freshVault); wire(freshVault); }
  document.querySelectorAll('.rail nav a').forEach((a) => {
    a.classList.toggle('on', a.getAttribute('href') === url);
  });
  const counts = doc.querySelectorAll('.rail nav a b');
  document.querySelectorAll('.rail nav a b').forEach((b, i) => {
    if (counts[i]) b.textContent = counts[i].textContent;
  });
  if (push) history.pushState({}, '', url);
  document.querySelector('.editor').scrollTop = 0;
}

// A fold-out lives beside a work experience row so its bullets are reachable without the
// wrench. One toggle, keyed by "table-id" the same way an edit dialog is.
function foldToggle(key, e) {
  if (e) e.stopPropagation();
  document.getElementById('fold-' + key).toggleAttribute('hidden');
}

document.addEventListener('click', (e) => {
  const a = e.target.closest('.rail nav a');
  if (!a || e.metaKey || e.ctrlKey) return;
  e.preventDefault();
  go(a.getAttribute('href'), true);
});
addEventListener('popstate', () => go(location.pathname + location.search, false));

// Adding, editing and deleting go the same way: send it, refresh the editor, refresh the
// preview. The page itself never navigates, so nothing else on screen moves.
document.addEventListener('submit', async (e) => {
  const form = e.target;
  if (form.method.toLowerCase() !== 'post' || form.closest('.viewer')) return;
  const url = form.getAttribute('action') || location.pathname;
  e.preventDefault();
  // The picture is the one form that cannot go straight through: there is no multipart body
  // to post and no server to decode one. FileReader turns the picked file into base64 and
  // sendPhoto posts it as an ordinary field, so the same three crop numbers still reach the
  // same preparePhoto and what you framed is still what gets cropped.
  if (form.enctype === 'multipart/form-data') { sendPhoto(form); return; }
  const dlg = form.closest('dialog');
  // export and generate answer with what got written instead of the usual empty 204
  const wrote = /\/(export|generate)$/.test(url);
  // URLSearchParams, not FormData: FormData serialises as multipart, and the handlers parse
  // an urlencoded body, so every field would arrive empty
  const res = cvPost(url, new URLSearchParams(new FormData(form)).toString());
  if (!res.ok) { showError(form, res.text); return; }
  save();
  if (dlg) dlg.close();
  if (wrote) { showWritten(JSON.parse(res.text)); return; }
  // The theme used to navigate the whole page to repaint it. One attribute drives every
  // colour in app.css, so flipping it here is the same repaint without the reload.
  if (url === '/theme') {
    const html = document.documentElement;
    html.dataset.theme = html.dataset.theme === 'dark' ? 'light' : 'dark';
  }
  // reset clears an entry form after adding a row; a lookform's select IS the saved
  // state, so resetting it would snap the picker back to the value the page loaded with
  if (!form.classList.contains('lookform')) form.reset();
  await go(location.pathname + location.search, false);
  reloadPreview();
});

// sendPhoto reads the picked file, hands it to Go base64 and refreshes what shows it.
function sendPhoto(form) {
  const file = form.querySelector('input[type=file]').files[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = () => {
    const body = new URLSearchParams(new FormData(form));
    body.delete('photo');
    body.set('photo', String(reader.result).split(',')[1]); // strip the data: URL prefix
    const res = cvPost('/profile/photo', body.toString());
    if (!res.ok) { showError(form, res.text); return; }
    save();
    form.closest('dialog').close();
    go(location.pathname + location.search, false).then(reloadPreview);
  };
  reader.readAsDataURL(file);
}

// The file is the useful part of a write. On the desktop it had been written to a folder and
// the path was the thing worth taking away; here the browser downloads it, so the same dialog
// reports the file name it saved under. One page is the target; more than one gets a word and
// an icon, not just a colour, since colour alone does not carry meaning here.
function showWritten(data) {
  if (data.pdf) download(data.path, 'application/pdf', data.pdf);
  document.getElementById('genpath').value = data.path;
  const many = data.pages > 1;
  const pages = document.getElementById('genpages');
  pages.textContent = data.pages + (many ? ' pages.' : ' page.');
  pages.classList.toggle('many', many);
  document.getElementById('genwarn').hidden = !many;
  dlgOpen('genbox');
}

function copyPath() {
  navigator.clipboard.writeText(document.getElementById('genpath').value);
}

// A click anywhere on a row opens that entry's editor, for every section alike: the row
// knows its own table from the .sortable it lives in, so one handler covers all of them
// instead of a click binding per section. The tick, the delete button, the fold toggle and
// a drag all opt out because each is already its own action; .rowbtn covers the fold, the
// wrench and the delete button in one go.
let justDragged = false;
document.addEventListener('click', (e) => {
  if (justDragged || e.target.closest('.rowbtn, .see')) return;
  const rec = e.target.closest('.record');
  const list = rec && rec.closest('.sortable');
  if (!list) return;
  dlgOpen(`edit-${list.dataset.table}-${rec.dataset.id}`);
});

// Dragging a row rewrites the whole order of that list in one request.
(function () {
  let dragged = null;
  document.addEventListener('dragstart', (e) => {
    dragged = e.target.closest('.record');
    if (dragged) dragged.classList.add('dragging');
  });
  document.addEventListener('dragend', () => {
    if (!dragged) return;
    dragged.classList.remove('dragging');
    justDragged = true;
    setTimeout(() => { justDragged = false; }, 0);
    const list = dragged.closest('.sortable');
    dragged = null;
    if (!list) return;
    // :scope > .record only, not querySelectorAll: a work experience row's fold-out nests
    // a whole bullets .sortable inside the jobs one, and a plain descendant match would
    // sweep those up into the jobs list's own reorder.
    const ids = [...list.querySelectorAll(':scope > .record')].map((r) => r.dataset.id).join(',');
    cvPost(`/entries/${list.dataset.table}/reorder`, new URLSearchParams({ ids }).toString());
    save();
    reloadPreview();
  });
  document.addEventListener('dragover', (e) => {
    const list = dragged && dragged.closest('.sortable');
    if (!list || !list.contains(e.target)) return;
    e.preventDefault();
    const over = e.target.closest('.record');
    // same nesting hazard: a row from the inner bullets list is not a sibling of a job
    if (!over || over === dragged || over.parentElement !== list) return;
    const box = over.getBoundingClientRect();
    list.insertBefore(dragged, e.clientY < box.top + box.height / 2 ? over : over.nextSibling);
  });
})();

function exportOpen(id, name) {
  document.getElementById('exportform').action = `/saved/${id}/export`;
  document.getElementById('exportname').value = name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
  // A browser picks the folder itself, so the field that asked for one has nothing to ask.
  // Hidden rather than deleted: app.html is still byte-identical to the desktop editor's, and
  // this dialog is one of the four screens the owner reviews before the template is changed.
  // style.display, not the hidden attribute: app.css sets `display` on .f, and an author rule
  // beats the user-agent rule [hidden] relies on, so the field stayed on screen.
  document.getElementById('exportdir').closest('.f').style.display = 'none';
  dlgOpen('exportbox');
}

// download hands bytes to the browser as a file. It is the whole of "export" here: there is
// no folder to write to and no server to write from, so a blob and an <a download> is the
// entire mechanism, for a PDF and for the JSON document alike.
function download(name, type, base64) {
  const bytes = Uint8Array.from(atob(base64), (c) => c.charCodeAt(0));
  const url = URL.createObjectURL(new Blob([bytes], { type }));
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  a.click();
  // Revoked on the next frame rather than immediately: the click starts the download
  // asynchronously and a URL revoked in the same tick can be gone before it is read.
  setTimeout(() => URL.revokeObjectURL(url), 10000);
}
