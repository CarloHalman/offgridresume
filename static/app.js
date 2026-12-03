/* global dropPDF, nag, newPDF, paintPreviewState, resumeGet, resumePost, save, wire */
// The picture framer. It exists so the preview and the server agree: the same zoom and the
// same two offsets drive both, so what you frame is exactly what gets cropped.
//
// The maths, matched to preparePhoto in store.go:
//   side = min(w, h) / zoom            the square cut out of the source, in source pixels
//   x    = (w - side) * offx           where that square sits
//   y    = (h - side) * offy
// On screen the mask is one square of F pixels showing `side` source pixels, so the image is
// drawn at scale F / side and shifted by -x and -y at that same scale.

// Dialogs: the picture framer, the save box and the help all use the same pair.
function dlgOpen(id) {
  const d = document.getElementById(id);
  d.showModal();
  // A textarea has no height until it is laid out, and a dialog has no layout until it opens,
  // so the first sizing pass has to happen here rather than when the markup arrives.
  d.querySelectorAll('textarea.grow').forEach(growFit);
}

// The sidebar is a full column of section names or a thin bar of section icons. The choice is
// kept in this browser, and until one is made the bar is thin on a narrow window, where the
// editor needs the room. It lives on the root element because that is where --rail-w is read.
const RAIL_KEY = 'offgridresume.rail';
function railChoice() {
  try { return localStorage.getItem(RAIL_KEY) || ''; } catch { return ''; }
}
function railApply() {
  railFit();
  const state = railChoice() || (innerWidth < 1280 ? 'collapsed' : 'open');
  document.documentElement.dataset.rail = state;
  const word = state === 'collapsed' ? 'Expand the sidebar' : 'Collapse the sidebar';
  document.querySelectorAll('.railtoggle').forEach((b) => {
    b.title = word;
    b.setAttribute('aria-label', word);
    b.setAttribute('aria-expanded', String(state !== 'collapsed'));
  });
}
// The section names are as large as the open sidebar allows: the longest name, in the bold of
// the picked section, ends just short of a count of three digits. The width of a name depends
// on the fonts of the machine, so it is measured here rather than fixed in app.css, and the
// size goes on the root element as --rail-fs.
function railFit() {
  const root = document.documentElement;
  const names = [...document.querySelectorAll('.rail nav a .lbl')].map((l) => l.textContent.trim());
  if (!names.length) return;
  const css = getComputedStyle(root);
  const rem = parseFloat(css.fontSize);
  const ctx = document.createElement('canvas').getContext('2d');
  const wide = (font, text) => { ctx.font = font; return ctx.measureText(text).width; };
  const sans = getComputedStyle(document.body).fontFamily;
  const name = Math.max(...names.map((n) => wide(`600 100px ${sans}`, n))) / 100;
  // the open width, less the left edge, the padding either side, the gap and the count
  const count = wide(`400 ${0.82 * rem}px ${css.getPropertyValue('--mono')}`, '100') + 0.84 * rem;
  const room = parseFloat(css.getPropertyValue('--rail-open')) * rem - 3 - 1.85 * rem - count - 2;
  const size = Math.min(21, Math.max(13, Math.floor((room / name) * 4) / 4));
  root.style.setProperty('--rail-fs', size + 'px');
}
function railToggle() {
  const next = document.documentElement.dataset.rail === 'collapsed' ? 'open' : 'collapsed';
  try { localStorage.setItem(RAIL_KEY, next); } catch { /* the choice just is not kept */ }
  railApply();
}
addEventListener('resize', () => { if (!railChoice()) railApply(); });
railApply();

// A growing field is two lines to start and one line taller each time the text wraps past the
// end. Setting height to auto first is what lets it shrink again when text is deleted:
// scrollHeight never reports less than the height already set.
function growFit(t) {
  t.style.height = 'auto';
  t.style.height = t.scrollHeight + 'px';
}

// Enter in a field whose value the resume prints on one line. The box may stand three lines
// tall, because that is what makes it readable while typing, but a newline in the value would
// break the line it is drawn on, so Enter never types one: it sends the form instead, the way
// Enter does in a plain one-line input, and the form's own required fields still say what is
// missing. Shift+Enter does nothing: there is no case where a break belongs in a skill. A paste
// can still carry one, which is why Go scrubs the value too.
document.addEventListener('keydown', (e) => {
  if (e.key !== 'Enter' || e.isComposing || !e.target.matches('textarea.grow[data-line]')) return;
  e.preventDefault();
  if (!e.shiftKey && e.target.form) e.target.form.requestSubmit();
});
document.addEventListener('input', (e) => {
  if (e.target.matches('textarea.grow')) growFit(e.target);
});
function dlgClose(id) { document.getElementById(id).close(); }

// Ticking Current hides the end date. The server draws the line already hidden for a row that is
// current; this is the same thing for the tick being pressed. The end date is hidden and not
// disabled, because a disabled control is not posted and the stored date would be emptied: it
// is kept, unticking shows it again, and the resume leaves it out while the entry is current.
document.addEventListener('change', (e) => {
  if (!e.target.matches('.dateline input[name="is_current"]')) return;
  const end = e.target.closest('.dateline').querySelector('[name^="date_end"]').closest('.f');
  end.hidden = e.target.checked;
});

// The longest side a picture keeps. The page shows it at 600 pixels, so more only costs time.
const PICTURE_SIDE = 1200;
// The most pixels a picture may hold, the same limit the Go side has.
const PICTURE_PIXELS = 64000000;
const PICTURE_FORMAT = 'This picture format is not supported. Use JPEG, PNG or WebP.';
const PICTURE_LARGE = 'This picture is too large. Use one under 64 megapixels.';
const PICTURE_READ = 'This picture could not be read.';

// pictureHead says what the first bytes of a picked file are: its format, and its size in pixels
// when the header gives it ([0, 0] when it does not, which the decoder then settles). A format
// the file filter leaves out is refused here, whatever the browser's decoder would make of it.
function pictureHead(b) {
  const u16 = (i) => (b[i] << 8) | b[i + 1];
  const u32 = (i) => u16(i) * 65536 + u16(i + 2);
  const text = (i, s) => [...s].every((c, k) => b[i + k] === c.charCodeAt(0));
  if (b.length > 24 && b[0] === 0x89 && text(1, 'PNG')) return { type: 'png', w: u32(16), h: u32(20) };
  if (b.length > 10 && text(0, 'GIF8')) return { type: 'gif', w: b[6] | (b[7] << 8), h: b[8] | (b[9] << 8) };
  if (b.length > 30 && text(0, 'RIFF') && text(8, 'WEBP')) {
    if (text(12, 'VP8X')) return { type: 'webp', w: 1 + (b[24] | (b[25] << 8) | (b[26] << 16)), h: 1 + (b[27] | (b[28] << 8) | (b[29] << 16)) };
    if (text(12, 'VP8L')) {
      const v = b[21] | (b[22] << 8) | (b[23] << 16) | (b[24] << 24);
      return { type: 'webp', w: 1 + (v & 0x3fff), h: 1 + ((v >> 14) & 0x3fff) };
    }
    if (text(12, 'VP8 ')) return { type: 'webp', w: (b[26] | (b[27] << 8)) & 0x3fff, h: (b[28] | (b[29] << 8)) & 0x3fff };
    return { type: 'webp', w: 0, h: 0 };
  }
  if (b.length > 3 && b[0] === 0xff && b[1] === 0xd8 && b[2] === 0xff) {
    for (let i = 2; i + 9 < b.length;) {
      if (b[i] !== 0xff) break;
      const m = b[i + 1];
      if (m >= 0xc0 && m <= 0xcf && m !== 0xc4 && m !== 0xc8 && m !== 0xcc) return { type: 'jpeg', w: u16(i + 7), h: u16(i + 5) };
      if (m === 0xff) { i++; continue; }
      i += 2 + (m === 0xd8 || m === 0x01 || (m >= 0xd0 && m <= 0xd7) ? 0 : u16(i + 2));
    }
    return { type: 'jpeg', w: 0, h: 0 };
  }
  return null;
}

// pictureWhole says whether a file of that format ends where its format ends. A browser draws
// the part of a cut-off picture it has and says nothing, so a half picture would print.
function pictureWhole(type, b) {
  const end = b.length;
  if (type === 'png') return end >= 12 && [...'IEND'].every((c, k) => b[end - 8 + k] === c.charCodeAt(0));
  if (type === 'gif') return b[end - 1] === 0x3b;
  if (type === 'webp') return (b[4] | (b[5] << 8) | (b[6] << 16) | (b[7] << 24)) + 8 <= end;
  // a JPEG is segments, and after the scan headers the compressed data runs to the next marker
  for (let i = 2; i + 1 < end;) {
    if (b[i] !== 0xff) return false;
    const m = b[i + 1];
    if (m === 0xff) { i++; continue; }
    if (m === 0xd9) return true;
    if (m === 0xd8 || m === 0x01 || (m >= 0xd0 && m <= 0xd7)) { i += 2; continue; }
    i += 2 + ((b[i + 2] << 8) | b[i + 3]);
    if (m !== 0xda) continue;
    while (i + 1 < end && !(b[i] === 0xff && b[i + 1] !== 0 && !(b[i + 1] >= 0xd0 && b[i + 1] <= 0xd7))) i++;
  }
  return false;
}

// fitPicture reads a picked file in the browser's own decoder and draws it again on white, at
// most PICTURE_SIDE on the long side. The browser knows more formats than Go does (WebP among
// them), turns a phone photo the way its EXIF orientation says when it draws it, and does the
// scaling outside the Go program, which would otherwise freeze the tab on a photo of 50
// megapixels. What comes out is a plain upright JPEG, so the framer and the server look at the
// same picture. The file's own header is read first: a picture of too many pixels, a format
// the file filter leaves out and a picture cut short are refused before the decoder sees them.
async function fitPicture(file) {
  const head = pictureHead(new Uint8Array(await file.slice(0, 1 << 20).arrayBuffer()));
  if (!head) throw new Error(PICTURE_FORMAT);
  if (head.w * head.h > PICTURE_PIXELS) throw new Error(PICTURE_LARGE);
  if (!pictureWhole(head.type, new Uint8Array(await file.arrayBuffer()))) throw new Error(PICTURE_READ);
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file);
    const img = new Image();
    img.onload = () => {
      URL.revokeObjectURL(url);
      const w = img.naturalWidth, h = img.naturalHeight;
      if (!w || !h) { reject(new Error(PICTURE_READ)); return; }
      if (w * h > PICTURE_PIXELS) { reject(new Error(PICTURE_LARGE)); return; }
      const k = Math.min(1, PICTURE_SIDE / Math.max(w, h));
      const canvas = document.createElement('canvas');
      canvas.width = Math.max(1, Math.round(w * k));
      canvas.height = Math.max(1, Math.round(h * k));
      const g = canvas.getContext('2d');
      g.fillStyle = '#fff';
      g.fillRect(0, 0, canvas.width, canvas.height);
      g.drawImage(img, 0, 0, canvas.width, canvas.height);
      canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error(PICTURE_READ))), 'image/jpeg', 0.92);
    };
    img.onerror = () => { URL.revokeObjectURL(url); reject(new Error(PICTURE_READ)); };
    img.src = url;
  });
}

// The picture as fitPicture made it. sendPhoto posts this, and falls back to the picked file
// when it is not ready, which Go then makes fit the same way.
let pictureFit = null;

async function cropLoad(input) {
  const file = input.files && input.files[0];
  if (!file) return;
  const form = input.form;
  const img = document.getElementById('cropimg');
  pictureFit = null;
  let fit;
  try {
    fit = await fitPicture(file);
  } catch (e) {
    input.value = '';
    img.removeAttribute('src');
    showError(form, e.message);
    return;
  }
  pictureFit = fit;
  img.onload = () => {
    document.getElementById('cropzoom').value = 1;
    document.getElementById('cropx').value = 0.5;
    document.getElementById('cropy').value = 0.28;
    cropDraw();
  };
  img.src = URL.createObjectURL(fit);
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

// The saved version open in the editor, or '' while the full list is. The editor carries it, so
// every write can name it and land in that version rather than in the full list.
function openVersion() {
  const ed = document.querySelector('.editor');
  return (ed && ed.dataset.resume) || '';
}

// Visibility is a background call, so pressing an eye does not lose your place or your scroll.
// The preview is what has to change, so that is what gets reloaded. el is the eye that was
// pressed; the row or field it sits in is greyed while it is hidden.
function setVisible(table, id, on, el) {
  const body = new URLSearchParams();
  if (on) body.set('on', '1');
  if (openVersion()) body.set('resume', openVersion());
  resumePost(`/entries/${table}/${id}/visible`, body.toString());
  save();
  setEye(el, on);
  // a resume prints one profile text: the others are hidden with it, as the server hides them
  if (table === 'descriptions' && on) {
    document.querySelectorAll('.sortable[data-table="descriptions"] > .record button.eye')
      .forEach((other) => { if (other !== el) setEye(other, false); });
  }
  reloadPreview();
  // a bullet point has no heading of its own: the control that answers for it is the one of the
  // job or the study it belongs to, and the dots on that row change with it
  const block = el.closest('.bulletblock');
  if (table === 'bullets' && block) {
    syncTickAll(block.dataset.parent);
    patchRowSoon(block.dataset.parent, block.closest('.entry').dataset.id);
  } else if (table !== 'extra_lines') {
    syncTickAll(table);
  }
}

// setEye turns an eye and greys what it belongs to: open and on the resume, or crossed out and
// hidden. The words a screen reader hears turn with it.
function setEye(eye, on) {
  eye.setAttribute('aria-pressed', String(on));
  eye.title = on ? 'On the resume. Press to hide' : 'Hidden from the resume. Press to show';
  eye.setAttribute('aria-label', `${eye.dataset.what}: ${on ? 'on the resume. Press to hide' : 'hidden from the resume. Press to show'}`);
  eye.closest('.record, .fw').classList.toggle('off', !on);
}

// The Personal details form saves as you type and as you leave a field, the way a tick does, so
// neither switching to another section nor closing the page costs what was typed. A key press
// writes the document at once, which is cheap, and the preview waits for a pause in the typing,
// which is not. It is a background call for the same reason as setVisible: re-rendering the
// editor on every change would drop the focus the next keystroke needs, which is also why there
// is no Save button. Every entry in a list saves the same way, through saveEntry below.
const PROFILE_PAUSE = 500;
let profileTimer = 0;
function storeProfile(form) {
  const res = resumePost('/profile', new URLSearchParams(new FormData(form)).toString());
  if (!res.ok) { showError(form, res.text); return false; }
  save();
  return true;
}
function saveProfileSoon(form) {
  if (!storeProfile(form)) return;
  clearTimeout(profileTimer);
  profileTimer = setTimeout(reloadPreview, PROFILE_PAUSE);
}
function saveProfile(form) {
  clearTimeout(profileTimer);
  if (storeProfile(form)) reloadPreview();
}

// The three faces of a tick-all control are rendered once with a full page and go stale the
// moment a single row's tick changes underneath them, because that tick deliberately skips the
// re-render above. Each is recomputed here from rows already on screen. Every control the screen
// carries is refreshed rather than only the one whose table was touched: a bullet point's tick
// moves its own job's control and the work experience heading that counts every bullet at once.
function syncTickAll(head) {
  document.querySelectorAll('form.bullettick').forEach((form) => {
    const fold = document.getElementById(`fold-${form.dataset.parent || 'experiences'}-${form.dataset.owner}`);
    if (fold) applyTickState(form, stateOf(fold.querySelectorAll('.sortable[data-table="bullets"] > .record')));
  });

  // head is the section whose heading control answers for the row that was changed. For a
  // bullet point that is work experience's or education's, which counts the rows and every
  // bullet under them, exactly the rows its own button writes to.
  const list = document.querySelector(`.sortable[data-table="${head}"]`);
  const form = document.querySelector(`form.tickallform[action="/entries/${head}/visible-all"]:not(.bullettick)`);
  if (list && form) {
    // a draft is not kept yet, so it is not on or off anything
    let rows = [...list.querySelectorAll(':scope > .record:not(.draft)')];
    if (head === 'experiences' || head === 'education') {
      rows = rows.concat([...document.querySelectorAll('.bulletblock .sortable[data-table="bullets"] > .record')]);
    }
    applyTickState(form, stateOf(rows));
  }
}

// The same three words the store's own tickState answers with, read off the DOM instead: a row
// that is off carries the class that greys it.
function stateOf(rows) {
  const all = [...rows];
  if (!all.length) return 'empty';
  const ticked = all.filter((r) => !r.classList.contains('off')).length;
  return ticked === 0 ? 'none' : ticked === all.length ? 'all' : 'mixed';
}

// Anything shown offers to hide all; only a list with nothing shown offers to show all. The words
// are the tooltip and the label a screen reader reads, since the button has no text.
function applyTickState(form, state) {
  form.dataset.tick = state;
  form.querySelector('input[name="on"]').value = state === 'none' ? '1' : '0';
  const words = `${state === 'none' ? 'Show' : 'Hide'} all ${form.dataset.noun}`;
  const btn = form.querySelector('.tickall');
  btn.title = words;
  btn.setAttribute('aria-label', words);
}

// Hiding a whole list asks first, because one press takes every entry off the resume. Showing
// all acts at once. The count is what is in the list now, read off the screen.
let hideForm = null;
function askHideAll(form) {
  const list = form.closest('.group, .bulletblock');
  const n = list.querySelectorAll('.sortable > .record:not(.draft)').length;
  const noun = form.dataset.noun;
  const single = { entries: 'entry', 'bullet points': 'bullet point' }[noun];
  const what = n === 1 ? `the only ${single}` : `all ${n} ${noun}`;
  document.getElementById('hidewhat').textContent = `Hide ${what}${openVersion() ? ' on this version' : ''}?`;
  hideForm = form;
  dlgOpen('hidebox');
}
function doHideAll() {
  dlgClose('hidebox');
  if (!hideForm) return;
  hideForm.dataset.sure = '1';
  hideForm.requestSubmit();
  hideForm = null;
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
  if (!id) return;
  document.getElementById('delform').action = `/entries/${table}/${id}/delete`;
  document.getElementById('delwhat').textContent = what;
  // a job and a study take their bullet points with them
  document.getElementById('delkids').hidden = !(table in { experiences: 1, education: 1 });
  dlgOpen('delbox');
}

// The preview used to blink white on every change, because replacing an object's data makes
// the browser tear down the old render before the new one arrives. So the new page is built
// underneath, invisible, and only swapped in once it has had a chance to paint. The old one
// stays on screen until then, which is what removes the flash.
//
// A refresh asked for while one is under way cannot start a second build, since two objects
// stacked under the old one would swap in out of order. It is not dropped either: the render
// being built may already be out of date, so the request is remembered and one more refresh
// runs the moment the swap is done. However many arrive meanwhile, they fold into that one.
// paintFitNote says so under the page when the double column template has side column items that
// did not fit on it. The names come from the renderer, as a JSON list; none means no note.
function paintFitNote(resumeID) {
  const viewer = document.querySelector('.viewer');
  if (!viewer) return;
  let unfit = [];
  try { unfit = JSON.parse(resumeGet(resumeID ? `/saved/${resumeID}/pdf/overflow` : '/pdf/overflow', 'editor')); } catch { /* no note */ }
  let note = document.getElementById('fitnote');
  if (!unfit.length) { if (note) note.remove(); return; }
  if (!note) {
    note = document.createElement('p');
    note.id = 'fitnote';
    note.className = 'hint warn';
    note.setAttribute('role', 'status');
    viewer.appendChild(note);
  }
  const shown = unfit.slice(0, 4).join(', ') + (unfit.length > 4 ? ', ...' : '');
  note.textContent = `Some items in the side column did not fit on the page: ${shown}`;
}

let previewBusy = false, previewAgain = false;
function reloadPreview() {
  const page = document.querySelector('.viewer .page');
  const cur = page && page.querySelector('object');
  if (!cur) return;
  if (previewBusy) { previewAgain = true; return; }
  previewBusy = true;

  // The cache-busting query string is gone with the server: a render now produces bytes, and
  // a fresh blob URL is what makes the object reload them. The old URL is revoked in swap(),
  // not here, because the old object is still on screen until then and revoking early is
  // exactly the flash this whole function exists to remove.
  const next = cur.cloneNode(false);
  next.setAttribute('data', newPDF(cur.dataset.resume || '') + (cur.dataset.hash || ''));
  next.style.position = 'absolute';
  next.style.inset = '0';
  next.style.opacity = '0';
  page.style.position = 'relative';
  page.appendChild(next);
  paintFitNote(cur.dataset.resume || '');

  // The load event and the timer both end in swap, and the second must not run: by then
  // previewBusy may belong to the refresh that followed.
  let swapped = false;
  const swap = () => {
    if (swapped) return;
    swapped = true;
    next.style.position = next.style.inset = next.style.opacity = '';
    dropPDF(cur.getAttribute('data'));
    cur.remove();
    previewBusy = false;
    if (previewAgain) { previewAgain = false; reloadPreview(); }
  };
  // objects do not reliably fire load for a PDF plugin, so the timer is the real trigger
  next.addEventListener('load', () => setTimeout(swap, 120), { once: true });
  setTimeout(swap, 900);
}

// Two kinds of path, and the gap between them.
//
// The router inside the WASM only knows paths from its own root: "/", "/?tab=skills",
// "/saved/3/generate". The address bar knows where index.html was actually served from, which
// on a project site is a subdirectory, "/user/repo/". A leading slash there means the domain
// root, which is not where anything is, so a pushed path walks the bar out of the application
// and a refresh 404s.
//
// BASE is that subdirectory, worked out once from the document's own location: "/" when the
// site is at a domain root, "/repo/" when it is not. Everything crossing into the browser goes
// through address(), everything coming back through router(). Both are idempotent, because
// wire() runs over panes that may already have been converted.
const BASE = location.pathname.replace(/[^/]*$/, '');
const address = (path) => (path.startsWith(BASE) ? path : BASE + path.replace(/^\//, ''));
const router = (href) => '/' + (href.startsWith(BASE) ? href.slice(BASE.length) : href.replace(/^\//, ''));
const route = () => router(location.pathname).replace(/^\/index\.html$/, '/') + location.search;

// Moving between categories swaps only the editor pane. The resume pane is never touched, so it
// never reloads and never blinks. The server ignores X-Pane and always sends the whole page
// back, so the same response also carries a fresh saved-versions aside: any write that adds,
// stores, loads or deletes a saved version routes through here too, which is what keeps that
// list current without a per-write special case.
async function go(url, push, keepScroll) {
  // keepScroll is a write redrawing the screen it was made on, which must not jump to the top
  const scroll = document.querySelector('.editor').scrollTop;
  const doc = new DOMParser().parseFromString(resumeGet(url, 'editor'), 'text/html');
  const fresh = doc.querySelector('.editor');
  if (!fresh) { location.href = address(url); return; }
  // wire runs before a pane goes into the page: an object put in with the path the template
  // wrote asks for it at once, and the answer (none) is what the pane would keep showing.
  wire(fresh); // the portrait is an <img src="/photo">, which no server is going to answer
  document.querySelector('.editor').replaceWith(fresh);
  const freshVault = doc.querySelector('.vault');
  if (freshVault) { wire(freshVault); document.querySelector('.vault').replaceWith(freshVault); }
  // Opening or closing a version changes which resume the preview shows. The preview is only
  // swapped then, so moving between sections never makes it blink.
  const freshObj = doc.querySelector('.viewer object');
  const curObj = document.querySelector('.viewer object');
  const wants = freshObj && freshObj.getAttribute('data').startsWith('/saved/')
    ? freshObj.getAttribute('data').split('/')[2] : '';
  if (freshObj && curObj && wants !== (curObj.dataset.resume || '')) {
    const viewer = document.importNode(doc.querySelector('.viewer'), true);
    wire(viewer);
    dropPDF(curObj.getAttribute('data'));
    document.querySelector('.viewer').replaceWith(viewer);
  }
  // The section list carries the open version in its links, the counts and the highlight, so
  // it is taken whole from the fresh page. Its listeners are on the document, so none are lost.
  const freshNav = doc.querySelector('.rail nav');
  if (freshNav) {
    const nav = document.importNode(freshNav, true);
    document.querySelector('.rail nav').replaceWith(nav);
    wire(nav);
  }
  if (push) history.pushState({}, '', address(url));
  // The entry that was picked is client side state, not something the server remembers, so it
  // is picked again on the fresh screen.
  editorReady();
  document.querySelector('.editor').scrollTop = keepScroll ? scroll : 0;
  // The example switch lives in the Look panel, which this function replaces wholesale, so its
  // state has to be put back from the store afterwards. boot.js owns that state; without this
  // line, walking to another section while the example is up leaves the switch reading off.
  if (typeof paintPreviewState === 'function') paintPreviewState();
  // The Your data panel is part of what this function replaces, and the reminder in it is
  // written by boot.js after a paint, so it has to be written again here.
  if (typeof nag === 'function') nag();
}

document.addEventListener('click', (e) => {
  const a = e.target.closest('.rail nav a, a.nav');
  if (!a || e.metaKey || e.ctrlKey) return;
  e.preventDefault();
  go(router(a.getAttribute('href')), true);
});
addEventListener('popstate', () => go(route(), false));

// Adding, editing and deleting go the same way: send it, refresh the editor, refresh the
// preview. The page itself never navigates, so nothing else on screen moves.
document.addEventListener('submit', async (e) => {
  const form = e.target;
  if (form.method.toLowerCase() !== 'post' || form.closest('.viewer')) return;
  const url = form.getAttribute('action') || route();
  e.preventDefault();
  // the hide-all of a list asks first; the confirmation sends the same form again with sure set
  if (form.classList.contains('tickallform')) {
    const sure = form.dataset.sure === '1';
    delete form.dataset.sure;
    if (form.querySelector('input[name="on"]').value === '0' && !sure) { askHideAll(form); return; }
  }
  // An entry's form is saved as it is typed in. Enter sends it at once, and in a short list it
  // opens the next new entry, so a list can be typed without the mouse.
  if (form.classList.contains('entryform')) {
    const entry = form.closest('.entry');
    if (saveEntry(form) && entry.dataset.id && QUICK.includes(entry.dataset.table)) addEntry(entry.dataset.table);
    return;
  }
  // The picture is the one form that cannot go straight through: there is no multipart body
  // to post and no server to decode one. FileReader turns the picked file into base64 and
  // sendPhoto posts it as an ordinary field, so the same three crop numbers still reach the
  // same preparePhoto and what you framed is still what gets cropped.
  if (form.enctype === 'multipart/form-data') { sendPhoto(form); return; }
  const dlg = form.closest('dialog');
  // export and generate answer with what got written instead of the usual empty 204
  const wrote = /\/(export|generate|download)$/.test(url);
  // URLSearchParams, not FormData: FormData serialises as multipart, and the handlers parse
  // an urlencoded body, so every field would arrive empty. With a version open every write names
  // it, so a tick, a new entry or a copy lands in that version.
  const body = new URLSearchParams(new FormData(form));
  const rid = openVersion();
  if (rid && !body.has('resume')) body.set('resume', rid);
  const res = resumePost(url, body.toString());
  if (!res.ok) { showError(form, res.text); return; }
  save();
  if (dlg) dlg.close();
  if (wrote) { showWritten(JSON.parse(res.text)); return; }
  // A new version opens in the editor at once, and deleting the open one closes it.
  const made = url === '/saved' && /^\/saved\/(\d+)$/.exec(res.location || '');
  if (made || (rid && url === `/saved/${rid}/delete`)) {
    form.reset();
    await go(here(made ? made[1] : ''), true);
    reloadPreview();
    return;
  }
  // The theme used to navigate the whole page to repaint it. One attribute drives every
  // colour in app.css, so setting it here is the same repaint without the reload. The mode
  // moves the way the Go side moved it: light, dark, the system's.
  if (url === '/theme') {
    const mode = form.querySelector('.themebtn').dataset.mode;
    themePaint({ light: 'dark', dark: 'system' }[mode] || 'light');
  }
  // reset clears an entry form after adding a row; a lookform's select IS the saved
  // state, so resetting it would snap the picker back to the value the page loaded with
  if (!form.classList.contains('lookform')) form.reset();
  await go(route(), false, true);
  reloadPreview();
  // The editor was drawn again, so the box a bullet point was typed into is a new one. Putting
  // the cursor back in the same box is what lets a list be typed without the mouse.
  if (form.classList.contains('addbullet')) {
    const again = document.querySelector(`.addbullet[data-owner="${form.dataset.owner}"] input[name="body"]`);
    if (again) again.focus();
  }
});

// themePaint shows a theme mode: the colours in force, the drawing on the button and its words.
// The system's mode takes the colours the operating system asks for.
function themePaint(mode) {
  const dark = mode === 'dark' || (mode === 'system' && matchMedia('(prefers-color-scheme: dark)').matches);
  document.documentElement.dataset.theme = dark ? 'dark' : 'light';
  const btn = document.querySelector('.themebtn');
  if (!btn) return;
  btn.dataset.mode = mode;
  btn.title = 'Theme: ' + mode;
  btn.setAttribute('aria-label', btn.title);
}

// sendPhoto reads the picked file, hands it to Go base64 and refreshes what shows it.
function sendPhoto(form) {
  const file = pictureFit || form.querySelector('input[type=file]').files[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = () => {
    const body = new URLSearchParams(new FormData(form));
    body.delete('photo');
    body.set('photo', String(reader.result).split(',')[1]); // strip the data: URL prefix
    const res = resumePost('/profile/photo', body.toString());
    if (!res.ok) { showError(form, res.text); return; }
    pictureFit = null;
    save();
    form.closest('dialog').close();
    go(route(), false).then(reloadPreview);
  };
  reader.readAsDataURL(file);
}

// The file is the useful part of a write. The browser downloads it, so the dialog reports the
// file name it saved under. One page is the target; more than one gets a word and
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

// here is the address of the section on screen, in the version given, or in the full list for ''.
function here(rid) {
  const tab = new URLSearchParams(location.search).get('tab');
  const q = new URLSearchParams();
  if (rid) q.set('resume', rid);
  if (tab) q.set('tab', tab);
  return '/?' + q.toString();
}

// The sections in the sidebar are the order of the CV. One moves by dragging, by its two arrow
// buttons, or by the up and down keys while it has the focus. The sidebar is put in its new
// order at once and the whole order is sent, for the open version or, with none open, as the
// default a new version starts from.
function railKeys() {
  return [...document.querySelectorAll('.rail nav .railrow[data-key]')].map((r) => r.dataset.key);
}
function railSend() {
  const body = new URLSearchParams({ order: railKeys().join(',') });
  if (openVersion()) body.set('resume', openVersion());
  const res = resumePost('/order', body.toString());
  if (!res.ok) return;
  save();
  reloadPreview();
}
function railMove(el, by) {
  const row = el.closest('.railrow');
  const next = by < 0 ? row.previousElementSibling : row.nextElementSibling;
  if (!next || !next.matches('.railrow[data-key]')) return;
  if (by < 0) next.before(row); else next.after(row);
  railSend();
  // Moving the row takes the focus out of it, and the pointer may no longer be over it. The
  // section takes the focus first, which shows its buttons again, then the button it was on,
  // unless that one is hidden because the row can move no further that way.
  row.querySelector('a').focus();
  if (el.matches('button') && getComputedStyle(el).visibility !== 'hidden') el.focus();
}
document.addEventListener('keydown', (e) => {
  if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return;
  if (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey || !e.target.matches('.rail nav .railrow > a')) return;
  e.preventDefault();
  railMove(e.target, e.key === 'ArrowUp' ? -1 : 1);
});
(function () {
  let row = null, from = '';
  document.addEventListener('dragstart', (e) => {
    const r = e.target.closest && e.target.closest('.rail nav .railrow');
    if (!r) return;
    row = r;
    from = railKeys().join(',');
    r.classList.add('dragging');
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', r.dataset.key);
  });
  document.addEventListener('dragover', (e) => {
    const over = row && e.target.closest && e.target.closest('.rail nav .railrow');
    if (!over) return;
    e.preventDefault();
    if (over === row) return;
    const box = over.getBoundingClientRect();
    if (e.clientY < box.top + box.height / 2) over.before(row); else over.after(row);
  });
  // a link dropped on the page would otherwise be opened as an address
  document.addEventListener('drop', (e) => { if (row) e.preventDefault(); });
  document.addEventListener('dragend', () => {
    if (!row) return;
    row.classList.remove('dragging');
    row = null;
    if (railKeys().join(',') !== from) railSend();
  });
})();

// The download dialog starts the file name as CV and the full name as it is now, not as it was
// when the panel was drawn: the name may have been typed since. It downloads the version given,
// or else what is on screen: the open version, or the full list.
function pdfOpen(id) {
  const rid = id ? String(id) : openVersion();
  document.querySelector('#pdfbox form').setAttribute('action', rid ? `/saved/${rid}/export` : '/pdf/download');
  document.getElementById('pdfname').value = resumeGet('/pdf/name', 'editor').trim();
  dlgOpen('pdfbox');
  document.getElementById('pdfname').select();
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

// These functions are called from the inline handlers of the page and from boot.js, never from
// this file. As plain scripts they are global already; naming them here says that out loud and
// lets a linter that reads the file alone see that they are used.
Object.assign(window, {
  addEntry, askDelete, copyPath, cropLoad, dlgClose, dlgToggle, doHideAll, editorReady,
  helpTab, levelCollapse, levelExpand, ownAdd, pdfOpen, pickEntry, railApply, railMove, railToggle, saveProfile,
  saveProfileSoon, setVisible, themePaint,
});

// ---------- the form and the list under it ----------
//
// A section's screen is the form of the picked entry on top and its list below it. Every row's
// form is drawn hidden, and picking a row shows its own. The pick is kept per screen here, not
// by the server, so a redraw after a write picks the same entry again.

// QUICK are the lists of short entries, where Enter in the form opens the next new entry.
const QUICK = ['skills', 'languages', 'certificates', 'licences'];
const picked = {};

function screenKey() {
  const g = document.querySelector('.editor .group');
  return g ? g.dataset.table : '';
}
function listOf(table) {
  return document.querySelector(`.editor .group .sortable[data-table="${table}"]`);
}

// pickEntry shows the form of one entry and marks its row. An entry being added and not kept
// yet is let go when another one is picked: it has nothing in it worth keeping.
function pickEntry(table, id) {
  const pane = document.querySelector('.editpane');
  if (!pane) return;
  if (id !== '') dropDraft();
  let shown = null;
  for (const entry of pane.querySelectorAll(':scope > .entry')) {
    entry.hidden = !(entry.dataset.table === table && entry.dataset.id === id);
    if (!entry.hidden) shown = entry;
  }
  for (const row of document.querySelectorAll('.editor .group .sortable > .record')) {
    row.classList.toggle('sel', !!shown && row.closest('.sortable').dataset.table === table && row.dataset.id === id);
  }
  pane.classList.toggle('none', !shown);
  picked[screenKey()] = shown ? `${table}:${id}` : '';
  if (shown) shown.querySelectorAll('textarea.grow').forEach(growFit);
  editingName();
}

function dropDraft() {
  document.querySelectorAll('.editpane > .entry[data-id=""], .editor .sortable > .record.draft').forEach((el) => el.remove());
}

// editingName writes the picked entry's name above its form.
function editingName() {
  const sel = document.querySelector('.editor .group .sortable > .record.sel .what');
  const b = document.querySelector('.editpane .editwhat');
  if (b) b.textContent = sel ? sel.textContent.trim() : '';
}

// editorReady runs after every paint of the editor: it picks the entry that was picked before,
// or the first one of the top list, and sizes the growing fields of the form that shows.
function editorReady() {
  paintFitNote((document.querySelector('.viewer object') || { dataset: {} }).dataset.resume || '');
  if (!document.querySelector('.editpane')) return;
  const [table, id] = (picked[screenKey()] || '').split(':');
  if (table && document.querySelector(`.editpane > .entry[data-table="${table}"][data-id="${id}"]`)) {
    pickEntry(table, id);
    return;
  }
  const first = document.querySelector('.editor .group .sortable > .record');
  if (first) pickEntry(first.closest('.sortable').dataset.table, first.dataset.id);
  else pickEntry('', 'none');
}

// addEntry opens an empty form for a new entry above the list, with a row for it at the end of
// the list that shows what is typed. It is kept once the fields it needs are filled in.
function addEntry(table) {
  dropDraft();
  const pane = document.querySelector('.editpane');
  const form = document.getElementById('new-' + table);
  const row = document.getElementById('newrow-' + table);
  if (!pane || !form || !row) return;
  pane.querySelector('.nopick').before(document.importNode(form.content, true));
  listOf(table).append(document.importNode(row.content, true));
  pickEntry(table, '');
  const draft = pane.querySelector(':scope > .entry[data-id=""]');
  const first = draft.querySelector('input:not([type=hidden]), textarea, select');
  if (first) first.focus();
  draft.scrollIntoView({ block: 'nearest' });
}

// A row is drawn by the server, so after a change it is taken from a fresh drawing of the
// screen rather than rebuilt here. The store is written at every key; the row follows a moment
// later, once the typing pauses.
function freshScreen() {
  return new DOMParser().parseFromString(resumeGet(route(), 'editor'), 'text/html');
}
const rowTimers = {};
function patchRowSoon(table, id) {
  const key = table + ':' + id;
  clearTimeout(rowTimers[key]);
  rowTimers[key] = setTimeout(() => patchRow(table, id), 200);
}
function patchRow(table, id, doc) {
  const cur = listOf(table)?.querySelector(`:scope > .record[data-id="${id}"]`);
  const fresh = (doc || freshScreen()).querySelector(`.editor .group .sortable[data-table="${table}"] > .record[data-id="${id}"]`);
  if (!cur || !fresh) return;
  const row = document.importNode(fresh, true);
  row.classList.toggle('sel', cur.classList.contains('sel'));
  // the focus may be on the row's own eye or grip, and has to stay where it was
  const focused = cur.contains(document.activeElement) && document.activeElement.className;
  cur.replaceWith(row);
  if (focused) row.querySelector('.' + focused.split(' ')[0])?.focus();
  editingName();
}

// refreshLists takes the lists, their counts and their show-all controls, and the sidebar, from a
// fresh drawing, for when a row was added while its form is being typed in: the form keeps its
// place and the focus, and everything around it catches up.
function refreshLists(doc) {
  for (const g of document.querySelectorAll('.editor .group')) {
    const fresh = doc.querySelector(`.editor .group[data-table="${g.dataset.table}"]`);
    if (fresh) g.replaceWith(document.importNode(fresh, true));
  }
  const nav = doc.querySelector('.rail nav');
  if (nav) {
    const fresh = document.importNode(nav, true);
    document.querySelector('.rail nav').replaceWith(fresh);
    wire(fresh);
  }
}

// saveEntry writes the form of one entry. A new one is written the first time every field it
// needs has something in it, and from then on it is an ordinary entry. It reports whether the
// form is now stored.
const entryTimers = {};
function saveEntry(form) {
  const entry = form.closest('.entry');
  const table = entry.dataset.table;
  const body = new URLSearchParams(new FormData(form));
  if (openVersion()) body.set('resume', openVersion());
  form.querySelector('.formerror')?.remove();
  if (!entry.dataset.id) {
    const ready = [...form.querySelectorAll('[required]')].every((el) => el.value.trim() !== '');
    const row = listOf(table).querySelector(':scope > .record.draft');
    const name = form.elements[form.dataset.label];
    if (row && name) row.querySelector('.what').textContent = name.value.trim() || row.dataset.blank;
    editingName();
    if (!ready) return false;
    const res = resumePost(form.getAttribute('action'), body.toString());
    if (!res.ok) { showError(form, res.text); return false; }
    const id = (res.location || '').split('/').pop();
    entry.dataset.id = id;
    form.elements.id.value = id;
    form.querySelector('.draftnote')?.remove();
    save();
    const doc = freshScreen();
    refreshLists(doc);
    // a job or a study gains its bullet points now it has an id to hang them on
    const block = doc.querySelector(`.editpane > .entry[data-table="${table}"][data-id="${id}"] .bulletblock`);
    if (block) entry.append(document.importNode(block, true));
    pickEntry(table, id);
    previewSoon();
    return true;
  }
  const res = resumePost(form.getAttribute('action'), body.toString());
  if (!res.ok) { showError(form, res.text); return false; }
  save();
  previewSoon();
  patchRowSoon(table, entry.dataset.id);
  return true;
}
let previewTimer = 0;
function previewSoon() {
  clearTimeout(previewTimer);
  previewTimer = setTimeout(reloadPreview, PROFILE_PAUSE);
}
function onEntryChange(e) {
  const form = e.target.closest('form.entryform');
  if (!form) return;
  // a change event follows the input events of the same edit; one write is enough
  const key = form.closest('.entry').dataset.table + ':' + form.closest('.entry').dataset.id;
  clearTimeout(entryTimers[key]);
  entryTimers[key] = setTimeout(() => saveEntry(form), 0);
}
document.addEventListener('input', onEntryChange);
document.addEventListener('change', onEntryChange);

// A bullet point is its own small form: the box is saved as it is typed in. An empty bullet is
// not a bullet, so an emptied box is not saved while the typing goes on; leaving it empty asks
// the same question as the bin does. Cancelling puts back the text it had, which is what the box
// kept from its last write.
document.addEventListener('input', (e) => {
  const box = e.target.closest('textarea.bulletbody');
  if (!box || !box.value.trim()) return;
  const body = new URLSearchParams({ id: box.closest('.record').dataset.id, body: box.value });
  body.set(box.dataset.col, box.dataset.owner);
  if (openVersion()) body.set('resume', openVersion());
  const res = resumePost('/entries/bullets', body.toString());
  if (!res.ok) return;
  box.dataset.kept = box.value;
  save();
  previewSoon();
});
let emptiedBullet = null;
document.addEventListener('change', (e) => {
  const box = e.target.closest('textarea.bulletbody');
  if (!box || box.value.trim()) return;
  emptiedBullet = box;
  askDelete('bullets', box.closest('.record').dataset.id, box.dataset.kept.trim());
});
// A dialog's close event does not bubble, so it is caught on the way down. After a delete the
// editor is drawn again and the box is gone from the page, so only a cancel finds it still there.
document.addEventListener('close', (e) => {
  if (e.target.id !== 'delbox' || !emptiedBullet) return;
  const box = emptiedBullet;
  emptiedBullet = null;
  if (box.isConnected) { box.value = box.dataset.kept; growFit(box); }
}, true);

// Clicks in the editor: a row picks its entry, the plus adds one, the bin asks before deleting
// and the eye shows or hides. The grip, the eye and the bin are their own actions, so a click
// on them picks nothing.
document.addEventListener('click', (e) => {
  const t = e.target;
  const add = t.closest('[data-add]');
  if (add) { addEntry(add.dataset.add); return; }
  const eye = t.closest('button.eye');
  if (eye) { pressEye(eye); return; }
  const del = t.closest('[data-del]');
  if (del) {
    const own = del.closest('.fw.own');
    if (own) {
      if (own.dataset.id) askDelete('extra_lines', own.dataset.id, own.dataset.label || 'this field');
      else { own.remove(); ownCount(); }
      return;
    }
    const rec = del.closest('.record');
    const table = rec.closest('.sortable').dataset.table;
    const box = rec.querySelector('textarea.bulletbody');
    const what = box ? (box.value.trim() || box.dataset.kept) : rec.querySelector('.what').textContent;
    askDelete(table, rec.dataset.id, what.trim());
    return;
  }
  if (t.closest('.grip')) return;
  const rec = t.closest('.editor .group .sortable > .record');
  if (rec) {
    pickEntry(rec.closest('.sortable').dataset.table, rec.dataset.id);
    paneInView();
  }
});

// The form is above the list, so a row picked low in a long list may have its form scrolled out
// of sight. The editor scrolls back up just far enough to show the top of the form.
function paneInView() {
  const pane = document.querySelector('.editpane');
  const ed = document.querySelector('.editor');
  if (!pane || !ed) return;
  const gap = pane.getBoundingClientRect().top - ed.getBoundingClientRect().top;
  if (gap < 0) ed.scrollTop += gap - 12;
}

function pressEye(eye) {
  const on = eye.getAttribute('aria-pressed') !== 'true';
  const field = eye.closest('.fw[data-field]');
  if (field) {
    const body = new URLSearchParams({ field: field.dataset.field });
    if (on) body.set('on', '1');
    if (openVersion()) body.set('resume', openVersion());
    const res = resumePost('/profile/visible', body.toString());
    if (!res.ok) return;
    save();
    setEye(eye, on);
    reloadPreview();
    return;
  }
  const own = eye.closest('.fw.own');
  if (own) {
    if (!own.dataset.id && !ownSave(own)) return;
    setVisible('extra_lines', own.dataset.id, on, eye);
    return;
  }
  const rec = eye.closest('.record');
  if (rec && rec.dataset.id) setVisible(rec.closest('.sortable').dataset.table, rec.dataset.id, on, eye);
}

// ---------- moving a row ----------
//
// A row moves by its grip: dragged with the mouse, or with Up and Down while the grip has the
// focus. It moves within its own list. On a screen with two lists a row dropped on the other
// list goes back where it was, with a line that says why: a language is not a skill. The own
// fields of Personal details move the same way; they stand two to a line, so a drag there
// reads across a line as well as down.
const GRIP = '.sortable > .record > button.grip, .ownlist > .fw.own > .lblrow > button.grip';
function rowsOf_(list) {
  return [...list.querySelectorAll(list.matches('.ownlist') ? ':scope > .fw.own' : ':scope > .record:not(.draft)')];
}
function sendOrder(list) {
  const ids = rowsOf_(list).map((r) => r.dataset.id).filter((id) => id).join(',');
  const body = new URLSearchParams({ ids });
  if (openVersion()) body.set('resume', openVersion());
  resumePost(`/entries/${list.dataset.table}/reorder`, body.toString());
  save();
  reloadPreview();
  const block = list.closest('.bulletblock');
  if (block) patchRowSoon(block.dataset.parent, block.closest('.entry').dataset.id);
}
function refuse(group, other) {
  const msg = group.querySelector('.nopemsg');
  if (!msg) return;
  const one = group.dataset.single;
  msg.textContent = `${one.charAt(0).toUpperCase() + one.slice(1)} cannot go into ${other.dataset.plural}. It went back where it was.`;
  clearTimeout(msg.timer);
  msg.timer = setTimeout(() => { msg.textContent = ''; }, 4000);
}
// before reports whether the pointer is before a row: above its middle in a list, and in a
// grid above its line or on its line left of its middle
function before(e, box, grid) {
  if (!grid) return e.clientY < box.top + box.height / 2;
  return e.clientY < box.top || (e.clientY <= box.bottom && e.clientX < box.left + box.width / 2);
}
(function () {
  let drag = null;
  document.addEventListener('pointerdown', (e) => {
    const grip = e.target.closest(GRIP);
    if (!grip || e.button) return;
    const item = grip.closest('.record, .fw.own');
    const list = item.parentElement;
    e.preventDefault();
    grip.focus();
    drag = { item, list, was: rowsOf_(list), group: list.closest('.group'), nope: null };
    item.classList.add('dragging');
    document.body.classList.add('grabbing');
  });
  document.addEventListener('pointermove', (e) => {
    if (!drag) return;
    const { item, list, group } = drag;
    const under = document.elementFromPoint(e.clientX, e.clientY);
    const other = under && under.closest('.editor .group');
    if (drag.nope && drag.nope !== other) { drag.nope.classList.remove('nope'); drag.nope = null; }
    if (group && other && other !== group) {
      other.classList.add('nope');
      drag.nope = other;
      return;
    }
    const grid = list.matches('.ownlist');
    const sibs = rowsOf_(list).filter((r) => r !== item);
    for (const s of sibs) {
      if (before(e, s.getBoundingClientRect(), grid)) {
        if (item.nextElementSibling !== s) list.insertBefore(item, s);
        return;
      }
    }
    const last = sibs[sibs.length - 1];
    if (last && item.previousElementSibling !== last) last.after(item);
  });
  const end = () => {
    if (!drag) return;
    const { item, list, was, group, nope } = drag;
    drag = null;
    item.classList.remove('dragging');
    document.body.classList.remove('grabbing');
    if (nope) {
      nope.classList.remove('nope');
      for (const row of was) list.append(row);
      const draft = list.querySelector(':scope > .record.draft');
      if (draft) list.append(draft);
      refuse(group, nope);
      return;
    }
    if (rowsOf_(list).some((r, i) => r !== was[i])) sendOrder(list);
  };
  document.addEventListener('pointerup', end);
  document.addEventListener('pointercancel', end);
})();
document.addEventListener('keydown', (e) => {
  if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return;
  if (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
  const grip = e.target.closest(GRIP);
  if (!grip) return;
  e.preventDefault();
  const row = grip.closest('.record, .fw.own');
  const list = row.parentElement;
  const rows = rowsOf_(list);
  const i = rows.indexOf(row);
  const next = rows[i + (e.key === 'ArrowUp' ? -1 : 1)];
  if (!next) return;
  if (e.key === 'ArrowUp') next.before(row); else next.after(row);
  sendOrder(list);
  grip.focus();
});

// ---------- own fields ----------
//
// An own field is a name and a value in the Personal details box. The name is a button: pressed,
// it becomes a box to type the name in, and the name is saved as it is typed, like the value.
// Enter or leaving the box closes it, and Escape closes it and puts back the name the box opened
// with. A field added with the button at the foot of the box starts with its name box open. It is
// stored the first time it has a name or a value, and saved as it is typed in from then on.
function ownCount() {
  const n = document.querySelectorAll('.ownlist > .fw.own').length;
  const head = document.querySelector('.ownhead');
  if (!head) return;
  head.hidden = n === 0;
  head.querySelector('.count').textContent = n;
}
function ownAdd() {
  const tpl = document.getElementById('ownfield-new');
  const list = document.querySelector('.ownlist');
  if (!tpl || !list) return;
  list.append(document.importNode(tpl.content, true));
  ownCount();
  ownName(list.lastElementChild);
}
function ownName(fw) {
  const btn = fw.querySelector('.lblbtn');
  if (!btn) return;
  const box = document.createElement('input');
  box.type = 'text';
  box.className = 'lblin';
  box.value = fw.dataset.label || '';
  box.dataset.orig = box.value;
  box.placeholder = 'Name this field';
  box.setAttribute('aria-label', 'Field name');
  btn.replaceWith(box);
  box.focus();
  box.select();
}
function ownNamed(box, keep) {
  const fw = box.closest('.fw.own');
  if (!fw || !box.isConnected) return;
  // Chrome fires blur and focusout while the box is being replaced, and that would run this
  // again on the same box. The mark makes the second call do nothing.
  if (box.dataset.closing) return;
  box.dataset.closing = '1';
  if (keep) fw.dataset.label = box.value.trim();
  const label = fw.dataset.label;
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'lblbtn' + (label ? '' : ' empty');
  btn.title = 'Press to name this field';
  const text = document.createElement('span');
  text.className = 'lbltext';
  text.textContent = label || 'Name this field';
  btn.append(text);
  btn.insertAdjacentHTML('beforeend', PEN);
  box.replaceWith(btn);
  fw.querySelector('.ownvalue').setAttribute('aria-label', (label || 'Own field') + ', value');
  fw.querySelector('.eye').dataset.what = label || 'This field';
  if (keep) ownSave(fw);
}
const PEN = '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.7"'
  + ' stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 20h4L19 9l-4-4L4 16z"/><path d="M13.5 6.5l4 4"/></svg>';
// ownSave writes one own field and reports whether it is stored.
function ownSave(fw) {
  const label = fw.dataset.label || '';
  const value = fw.querySelector('.ownvalue').value.trim();
  if (!fw.dataset.id && !label && !value) return false;
  const body = new URLSearchParams({ id: fw.dataset.id || '', label, value });
  const res = resumePost('/entries/extra_lines', body.toString());
  if (!res.ok) return !!fw.dataset.id;
  if (!fw.dataset.id) fw.dataset.id = (res.location || '').split('/').pop();
  save();
  previewSoon();
  return true;
}
document.addEventListener('click', (e) => {
  const btn = e.target.closest('.fw.own .lblbtn');
  if (btn) ownName(btn.closest('.fw.own'));
});
document.addEventListener('keydown', (e) => {
  if (!e.target.matches('.fw.own .lblin')) return;
  if (e.key === 'Enter') {
    e.preventDefault();
    const fw = e.target.closest('.fw.own');
    ownNamed(e.target, true);
    fw.querySelector('.ownvalue').focus();
  } else if (e.key === 'Escape') {
    e.preventDefault();
    // what was typed is already stored, so putting the old name back is a write too. A field
    // with no name before and no value cannot be stored blank, so it keeps what was typed.
    const fw = e.target.closest('.fw.own');
    const orig = e.target.dataset.orig;
    if (fw.dataset.label !== orig && (orig || fw.querySelector('.ownvalue').value.trim())) {
      fw.dataset.label = orig;
      ownSave(fw);
    }
    ownNamed(e.target, false);
  }
});
document.addEventListener('focusout', (e) => {
  if (e.target.matches('.fw.own .lblin')) ownNamed(e.target, true);
});
document.addEventListener('input', (e) => {
  const fw = e.target.closest('.fw.own');
  if (!fw) return;
  if (e.target.matches('.lblin')) fw.dataset.label = e.target.value.trim();
  else if (!e.target.matches('.ownvalue')) return;
  ownSave(fw);
});

// ---------- the open version's name and description ----------
//
// Pressed, the name or the description of the open version's card becomes a box, saved as it is
// typed. Enter or leaving the box closes it, and Escape closes it and puts back what the box
// opened with. The card carries both values as they are stored, because the description's button
// says "Add a description" while it is empty.
function verEdit(btn) {
  const card = btn.closest('.vaultitem');
  const desc = btn.classList.contains('vdesc');
  const box = document.createElement(desc ? 'textarea' : 'input');
  if (desc) box.rows = 2; else box.type = 'text';
  box.className = (desc ? 'vdesc' : 'vname') + ' vedit';
  box.value = desc ? card.dataset.desc : card.dataset.name;
  box.dataset.orig = box.value;
  box.placeholder = desc ? 'What this version is for. Optional' : 'A name for this version';
  box.setAttribute('aria-label', desc ? 'Description of this version' : 'Name of this version');
  btn.replaceWith(box);
  box.focus();
  box.select();
}
// verKeep writes the box and reports whether it is stored; a refusal is said under the card.
function verKeep(box) {
  const card = box.closest('.vaultitem');
  const desc = box.classList.contains('vdesc');
  const value = box.value.trim();
  if (value === (desc ? card.dataset.desc : card.dataset.name)) return true;
  const body = new URLSearchParams({
    name: desc ? card.dataset.name : value,
    description: desc ? value : card.dataset.desc,
  });
  const res = resumePost(`/saved/${card.dataset.id}/edit`, body.toString());
  if (!res.ok) {
    // A name that is another version's name is not stored. The keys before it were, though, and
    // would stay as a name with its last letter cut off, so the name the box opened with is put
    // back, and the box keeps what is typed until it is left.
    if (!desc && res.text.includes('already a version') && card.dataset.name !== box.dataset.orig) {
      const back = resumePost(`/saved/${card.dataset.id}/edit`, new URLSearchParams({ name: box.dataset.orig, description: card.dataset.desc }).toString());
      if (back.ok) { save(); card.dataset.name = box.dataset.orig; }
    }
    verSay(card, res.text);
    return false;
  }
  save();
  card.dataset[desc ? 'desc' : 'name'] = value;
  card.querySelector('.vaulterr')?.remove();
  return true;
}
function verSay(card, msg) {
  let p = card.querySelector('.vaulterr');
  if (!p) {
    p = document.createElement('p');
    p.className = 'vaulterr';
    p.setAttribute('role', 'status');
    card.append(p);
  }
  p.textContent = msg.charAt(0).toUpperCase() + msg.slice(1).replace(/\.?$/, '.');
  clearTimeout(p.timer);
  p.timer = setTimeout(() => p.remove(), 6000);
}
// verShow puts the button back with the stored value.
function verShow(box) {
  if (!box.isConnected) return;
  const card = box.closest('.vaultitem');
  const desc = box.classList.contains('vdesc');
  const value = desc ? card.dataset.desc : card.dataset.name;
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = (desc ? 'vdesc' : 'vname') + (desc && !value ? ' empty' : '');
  btn.title = desc ? 'Press to describe' : 'Press to rename';
  btn.textContent = value || 'Add a description';
  box.dataset.done = '1';
  box.replaceWith(btn);
  if (!desc) card.querySelector('.vaultlink').setAttribute('aria-label', 'Close this version, ' + value);
  return btn;
}
document.addEventListener('click', (e) => {
  const btn = e.target.closest('.vaultitem.open button.vname, .vaultitem.open button.vdesc');
  if (btn) verEdit(btn);
});
document.addEventListener('keydown', (e) => {
  const box = e.target;
  if (!box.matches || !box.matches('.vaultitem .vedit')) return;
  if (e.key === 'Enter' && !e.isComposing) {
    e.preventDefault();
    if (verKeep(box)) verShow(box)?.focus();
  } else if (e.key === 'Escape') {
    // Escape would also close a dialog; there is none here, but the key is the box's alone
    e.preventDefault();
    if (box.value.trim() !== box.dataset.orig) { box.value = box.dataset.orig; verKeep(box); }
    verShow(box)?.focus();
  }
});
document.addEventListener('input', (e) => {
  const box = e.target;
  if (!box.matches || !box.matches('.vaultitem .vedit')) return;
  // a version cannot have no name, so an emptied name waits for the box to be left
  if (!box.value.trim() && !box.classList.contains('vdesc')) return;
  verKeep(box);
});
document.addEventListener('focusout', (e) => {
  const box = e.target;
  if (!box.matches || !box.matches('.vaultitem .vedit') || box.dataset.done) return;
  verKeep(box);
  verShow(box);
});
