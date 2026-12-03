#!/usr/bin/env python3
"""browsercheck.py - the checks that need a real browser, in one real browser session.

One snippet in a fresh profile cannot answer "does this survive a reload?" because the profile
dies with the page. This drives one Chrome across several navigations of
the SAME profile, which is what makes the IndexedDB checks mean anything.

    tools/browsercheck.py [http://127.0.0.1:8080]

Checks, in order:
  1. the document is stored, and a write survives a real page reload
  2. export, import, export is byte-identical
  3. an import replaces what is on screen
  4. repeated preview renders neither accumulate objects nor leak blob URLs
  5. the photo pipeline: pick a file, crop it, and it reaches the PDF
  6. the editor starts empty and the example is a button, a view that keeps your own resume
  7. the export nag counts days and clears when you export
  8. a write arms the warning on leaving, an export disarms it
  9. a file that is not an export is refused and changes nothing
 10. Personal details typed, then another section and back, are still there
 11. the export reminder is still written after a section switch and a save
 12. the job form above the list: role, employer beside location, text, then one date line,
     where Current hides the end date and keeps it; a
     new job is kept once it has a role and an employer, and its row follows the typing
 13. the study form mirrors it and a study takes bullet points, each with an eye
 14. Skills and languages are one sidebar entry with two lists, languages on top
 15. Personal details take a street and a postcode, which start hidden, and every detail has an eye
 16. an activity takes a role, an organisation, dates and a text
 17. the CV language is chosen in the Look panel
 18. the download in the Versions heading asks for a file name and hands over a PDF
 19. Enter in a short list adds the next entry and the cursor stays in the bullet box
 20. Start fresh is its own link under Your data
 21. the first visit welcome dialog, once, and from help
 22. the sidebar collapses to icons and the choice is remembered
 23. the pin to top button is gone
 24. the four panes fit 1024x768, 1366x768, 1440x900, 1920x940 and 1920x1080, with the photo and the
     accent colours on one line, and Template and CV language one width, each word above its dropdown
 25. a saved version is opened by pressing its card and worked in, and pressing it again returns
     to the full list; a personal detail's eye belongs to the open version
 26. the issue 12 steps: the downloaded PDF is the template on screen
 27. a version has a name and a description, edited in place on its card, and the card is two
     lines: the name beside the date, then the description
 28. sections move by dragging, by their buttons and by the arrow keys, per version
 29. a reload while the example shows brings your own resume back
 30. a quick second edit still reaches the preview
 31. text typed in a Personal details field is not lost, with no Save button to press
 32. every button and text colour reads at 4.5 to 1 in both themes
 33. one Change picture button; the picture window removes an uploaded picture
 34. a refused import says why in plain words
 35. every sidebar name fits on one line, the theme, help and collapse buttons sit
     in one row under the title, the round theme button moves round light, dark and system, and
     the CV languages read in their own words first
 36. rows move by the grip and by the keys, a row dropped on the other list goes back, a
     hidden bullet point is a ring on its job's row, and own fields are added, named in place and
     moved by their grip
 37. the form above the list is an area of its own headed with the entry, the editor reads at
     16px, and at the narrowest editor nothing is under 12px or wraps
 38. every download icon points down into its tray, the import icon up out of it, and the
     Versions heading carries the save button and the download of what is on screen
 39. the name of an own field and the name of a version are stored as they are typed
 40. emptying a bullet point asks to delete it, cancel puts the text back
 41. only one profile text is shown, and nothing offers to show them all
 41b. the headline is typed in each profile text, above its text, and not in Personal details
 42. deleting a job says its bullet points go too, and an emptied profile text says what it is
 43. a save the browser refuses is said in a banner until a save goes through
 44. a stored document that cannot be read is kept, offered as a download, and the tab only
     shows until Start fresh
 45. a second tab only shows and writes nothing, and takes over once the first has closed
 46. a double press shows the example once, and Export, Import and Start fresh never act on it
 47. a resume an earlier version set aside behind the example is put back once
 48. an import asks first, says what it replaces and downloads a copy of it before it runs
 49. the word that something changed since the last export survives a reload
 50. a picture that cannot be read is left out with a note, a file with a null row is refused, and
     a failure inside the Go side is said and stopped there
 51. a version name typed equal to another's is never stored cut short, and goes back when left
 52. the browser refuses a 64 megapixel picture before decoding, a cut-off picture and a BMP
 53. emptying the name and the value of an own field empties its stored row at once
 54. the example's banner leaves room under what the editor holds
 55. an import and Start fresh keep what they replace in this browser, and Undo puts it back,
     also after a reload
 56. an export counts only once the file is known to be saved: a cancelled save dialog changes
     nothing, and a download asks whether the file saved, also inside Start fresh
 57. without Web Locks a second tab still only shows, takes over once the first has closed, and
     a tab that was taken over writes nothing; without localStorage either, the page says to use
     one tab
 58. storage the browser would not read counts as a resume that may be there: Start fresh warns,
     Import asks, and what is replaced is kept, or the user is asked when it still cannot be read
 59. a resume set aside by an earlier version goes back only over the example, never as an empty
     one, and counts as not exported
 60. the example is a working demo: it is edited, reordered and downloaded in every way and none
     of it reaches IndexedDB, and Back to my resume returns your data untouched
 61. a reload drops what was changed in the example
 62. the preview pane shows the PDF right after a page load and after a reload, with no request
     for a path the server never had
 63. the preview pane shows the PDF after a section switch, after Show example and after Back
 64. the preview pane shows the PDF of a saved version when it is opened and when it is closed
 65. a row dragged with a version open moves in that version only, and survives a reload
 66. a hidden entry is grey and still reads at 4.5 to 1, in both themes
Dev only. Never part of the application.
"""
import json, subprocess, sys, tempfile, time, urllib.request, websocket

BASE = sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:8080"
READY = """
for (let i=0;i<400;i++){ if (document.querySelector('.grid4')) break;
  await new Promise(r=>setTimeout(r,50)); }
// Most checks need a filled editor to act on, and the example is never stored, so its document
// is put in the store as this browser's own, the way an import would.
if (resumeDump().split('"format"')[1].length < 2000 && !view) {
  const text = await fetch('demo.json', {cache: 'no-cache'}).then((r) => r.text());
  resumeLoad(text);
  await save();
  show(route());
  await new Promise(r=>setTimeout(r,800));
}
await new Promise(r=>setTimeout(r,400));
"""

profile = tempfile.mkdtemp()
chrome = subprocess.Popen(
    ["google-chrome-stable", "--headless=new", "--disable-gpu", "--no-sandbox",
     "--hide-scrollbars", "--force-device-scale-factor=1", "--window-size=1920,1080",
     "--remote-debugging-port=0", "--remote-allow-origins=*", f"--user-data-dir={profile}",
     "about:blank"], stderr=subprocess.PIPE, text=True)
port = None
for line in chrome.stderr:
    if "DevTools listening on" in line:
        port = line.strip().split(":")[2].split("/")[0]
        break
if not port:
    sys.exit("chrome did not start")

tab = json.load(urllib.request.urlopen(urllib.request.Request(
    f"http://127.0.0.1:{port}/json/new?{BASE}", method="PUT")))
ws = websocket.create_connection(tab["webSocketDebuggerUrl"], timeout=45)
n = [0]
fails = []


def send(method, **params):
    n[0] += 1
    ws.send(json.dumps({"id": n[0], "method": method, "params": params}))
    while True:
        msg = json.loads(ws.recv())
        if msg.get("id") == n[0]:
            return msg.get("result", {})


def run(js, wait_ready=True):
    body = (READY if wait_ready else "") + js
    r = send("Runtime.evaluate", expression=f"(async()=>{{{body}}})()",
             awaitPromise=True, returnByValue=True)
    if "exceptionDetails" in r:
        raise RuntimeError(json.dumps(r["exceptionDetails"])[:1500])
    return r.get("result", {}).get("value")


def goto(url):
    send("Page.navigate", url=url)
    time.sleep(2.5)


def check(name, ok, detail=""):
    sys.stdout.flush()
    print(f"  {name:<52} {'ok' if ok else 'FAILED  ' + str(detail)}")
    if not ok:
        fails.append(name)


send("Page.enable")
send("Runtime.enable")
time.sleep(2)

# ---- 1. a write survives a real reload -------------------------------------------------
run("""
  const res = resumePost('/entries/skills', new URLSearchParams({name:'Underwater Welding'}).toString());
  if (!res.ok) throw new Error('post failed: ' + res.text);
  await save();
  return true;
""")
goto(BASE + "/?tab=skills")
after = run("""
  const names = [...document.querySelectorAll('.sortable[data-table=skills] .what')].map(e=>e.textContent.trim());
  const stored = await idbGet();
  return {onPage: names.includes('Underwater Welding'), inStore: stored.includes('Underwater Welding'),
          bytes: stored.length};
""")
check("a write survives a real page reload", after["onPage"] and after["inStore"], after)

# ---- 2. export, import, export is byte-identical ----------------------------------------
roundtrip = run("""
  const first = resumeDump();
  const err = resumeLoad(first);
  if (err) throw new Error(err);
  const second = resumeDump();
  return {same: first === second, len: first.length};
""")
check("export, import, export is byte-identical", roundtrip["same"], roundtrip)

# ---- 3. an import replaces what is on screen ---------------------------------------------
imported = run("""
  const doc = JSON.parse(resumeDump());
  doc.profile.full_name = 'Imported Person';
  doc.tables.skills = [{id:'1', name:'Only Skill', pos:'0', archived:'0'}];
  const err = resumeLoad(JSON.stringify(doc));
  if (err) throw new Error(err);
  await idbPut(resumeDump());
  show('/?tab=skills');
  await new Promise(r=>setTimeout(r,300));
  const names = [...document.querySelectorAll('.sortable[data-table=skills] .what')].map(e=>e.textContent.trim());
  return {names, count: names.length};
""", wait_ready=False)
check("an import replaces what is on screen",
      imported["names"] == ["Only Skill"], imported)

# the imported document must also be what a reload finds
goto(BASE + "/?tab=profile")
persisted = run("return document.querySelector('[name=full_name]').value;")
check("the imported document is what a reload finds", persisted == "Imported Person", persisted)

# ---- 4. the preview does not leak blob URLs ----------------------------------------------
# Every render mints a blob URL, so every render must retire one. Chrome exposes no count of
# live blob URLs, so this checks the two things that are observable and that actually matter:
# the viewer never accumulates <object> elements, and the URL the previous render was using is
# genuinely revoked afterwards (a revoked blob URL cannot be fetched).
#
# The cycles are run one at a time, waiting for each swap. Forcing previewBusy=false to run
# them faster was tried first and measured a leak that cannot happen: it defeats the guard
# reloadPreview relies on, so 200 objects were appended against a single one ever removed.
# A test that breaks an invariant to go faster measures the break, not the code.
leak = run("""
  const viewer = () => document.querySelectorAll('.viewer .page object').length;
  const url = () => document.querySelector('.viewer .page object').getAttribute('data').split('#')[0];
  const before = viewer();
  let revoked = 0, checked = 0;
  for (let i = 0; i < 20; i++) {
    const old = url();
    reloadPreview();
    await new Promise(r => setTimeout(r, 1000));   // past the 900ms anti-flicker timer
    if (url() === old) continue;                   // nothing swapped, nothing to revoke
    checked++;
    try { await fetch(old); } catch (e) { revoked++; }
  }
  return {before, after: viewer(), checked, revoked};
""", wait_ready=True)
check("20 renders leave one object in the viewer",
      leak["after"] == leak["before"] == 1, leak)
check("each render revokes the URL the previous one used",
      leak["checked"] > 0 and leak["revoked"] == leak["checked"], leak)

# ---- 5. the photo pipeline ----------------------------------------------------------------
# A 4x4 red PNG is enough: what is being checked is that the file reaches preparePhoto and the
# result comes back out of the store as a 600px JPEG.
photo = run("""
  // drawn here rather than pasted in as bytes: a hand-written PNG was wrong in its checksum
  // and the failure looked like a photo pipeline bug rather than a bad test fixture
  const c = document.createElement('canvas');
  c.width = c.height = 64;
  const g = c.getContext('2d');
  g.fillStyle = '#1f4e79'; g.fillRect(0, 0, 64, 64);
  g.fillStyle = '#e8e8e9'; g.fillRect(16, 8, 32, 32);
  const png = c.toDataURL('image/png').split(',')[1];
  const body = new URLSearchParams({photo: png, zoom: '1', offx: '0.5', offy: '0.28'});
  const res = resumePost('/profile/photo', body.toString());
  if (!res.ok) throw new Error(res.text);
  const bytes = resumePhoto();
  // a JPEG's SOF0 marker carries the dimensions; find it rather than decoding the whole file
  for (let i = 2; i < bytes.length - 9; i++) {
    if (bytes[i] === 0xFF && (bytes[i+1] === 0xC0 || bytes[i+1] === 0xC2)) {
      return {w: (bytes[i+7] << 8) | bytes[i+8], h: (bytes[i+5] << 8) | bytes[i+6],
              jpeg: bytes[0] === 0xFF && bytes[1] === 0xD8};
    }
  }
  return {w: 0, h: 0, jpeg: false};
""", wait_ready=True)
check("an uploaded picture becomes a 600px square JPEG",
      photo["jpeg"] and photo["w"] == 600 and photo["h"] == 600, photo)

pdf = run("""
  const on = resumePDF('').length;
  resumePost('/photo', 'on=0');
  const off = resumePDF('').length;
  resumePost('/photo', 'on=1');
  return {on, off, differ: on !== off};
""", wait_ready=False)
check("the photo toggle changes the rendered PDF", pdf["differ"], pdf)

# ---- 6. the editor starts empty, and the example is a button --------------------------------
# Nothing is loaded that the user did not put there. The example exists for anyone who wants to
# see a filled-in resume, and it is a button in the right-hand column rather than something that
# happens to you on a first visit.
# The earlier checks deliberately wrote to this profile, so the store is emptied first.
run("""
  const db = await idb();
  await new Promise((ok) => {
    const tx = db.transaction(STORE, 'readwrite');
    tx.objectStore(STORE).clear();
    // a browser that has been welcomed already, so the first visit dialog stays out of the way
    tx.objectStore(STORE).put('1', WELCOMED_KEY);
    tx.oncomplete = ok;
  });
  return true;
""", wait_ready=False)
goto(BASE + "/?tab=skills")
empty = run("""
  for (let i=0;i<400;i++){ if (document.querySelector('.grid4')) break;
    await new Promise(r=>setTimeout(r,50)); }
  await new Promise(r=>setTimeout(r,300));
  return {rows: document.querySelectorAll('.sortable[data-table=skills] > .record').length,
          hasToggle: !!document.getElementById('examplebtn')};
""", wait_ready=False)
check("a browser with nothing stored starts empty",
      empty["rows"] == 0 and empty["hasToggle"], empty)

filled = run("""
  document.getElementById('examplebtn').click();
  await new Promise(r=>setTimeout(r,900));
  return document.querySelectorAll('.sortable[data-table=skills] > .record').length;
""", wait_ready=False)
# The count comes from the example itself rather than a number typed here, so regenerating the
# fixtures does not quietly turn this into a check that the editor filled with the wrong thing.
want_skills = len(json.loads(
    urllib.request.urlopen(BASE + "/demo.json").read().decode())["tables"]["skills"])
check("the example button fills the editor", filled == want_skills, (filled, want_skills))

# ---- 6b. the example gives your own resume back --------------------------------------------
# The example is a view, not an import: whatever was in the editor stays stored, untouched, while
# the example is up, and comes back to the byte when it goes. The example itself can be changed,
# but none of it reaches the store.
restored = run("""
  const wait = (ms) => new Promise(r => setTimeout(r, ms));
  // start from mine: one skill nobody else has
  await toggleExample();
  await wait(400);
  resumePost('/entries/skills', new URLSearchParams({name: 'A skill only I have'}).toString());
  await save();
  const mineBefore = resumeDump(), storedBefore = await idbGet();
  document.getElementById('examplebtn').click();
  await wait(900);
  const out = {shownExample: resumeDump() !== mineBefore,
               button: document.getElementById('examplebtn').textContent,
               editable: [...document.querySelectorAll('.editor input:not([type=hidden]):not([type=file]), .editor textarea')]
                 .every((f) => (!f.readOnly && !f.disabled) || f.closest('dialog')),
               addShown: !!document.querySelector('[data-add=skills]').offsetParent,
               added: resumePost('/entries/skills', new URLSearchParams({name: 'Typed Into The Example'}).toString()).ok,
               dataOff: ['exportbtn', 'importbtn', 'startfresh'].every((id) => document.getElementById(id).disabled),
               lookOn: [...document.querySelectorAll('.look form :is(select, button)')].every((b) => !b.disabled)};
  const row = document.querySelector('.sortable[data-table=skills] > .record');
  const before = resumeDump();
  row.querySelector('.eye').click();
  await wait(400);
  out.eyeWorks = resumeDump() !== before;
  await save();
  out.storedDuring = (await idbGet()) === storedBefore;
  document.getElementById('banner-example').querySelector('button').click();
  await wait(900);
  out.identical = resumeDump() === mineBefore;
  out.survives = (await idbGet()) === storedBefore;
  out.buttonAfter = document.getElementById('examplebtn').textContent;
  return out;
""", wait_ready=False)
check("the example shows something else and its button reads Back to my resume",
      restored["shownExample"] and restored["button"] == "Back to my resume", restored)
check("the example can be changed, its eyes work, and only Your data waits",
      restored["editable"] and restored["addShown"] and restored["added"] and restored["eyeWorks"]
      and restored["dataOff"] and restored["lookOn"], restored)
check("nothing of the example is stored, and your own resume comes back to the byte",
      restored["storedDuring"] and restored["identical"] and restored["survives"]
      and restored["buttonAfter"] == "Show example", restored)

# ---- 7. the export nag ---------------------------------------------------------------------
nag_before = run("""
  return {ago: document.getElementById('exportedago').textContent,
          warn: document.getElementById('exportnag').textContent};
""", wait_ready=False)
check("an unexported document says so",
      nag_before["ago"] == "" and "lives only in this browser" in nag_before["warn"],
      nag_before)

nag_after = run("""
  await idbSet(EXPORTED_KEY, new Date().toISOString());
  await nag();
  return {ago: document.getElementById('exportedago').textContent,
          warn: document.getElementById('exportnag').textContent};
""", wait_ready=False)
check("exporting today clears the warning",
      nag_after["ago"] == "Exported today." and nag_after["warn"] == "", nag_after)

aged = run("""
  const old = new Date(Date.now() - 9*86400000).toISOString();
  await idbSet(EXPORTED_KEY, old);
  await nag();
  return document.getElementById('exportedago').textContent;
""", wait_ready=False)
check("an old export is counted in days", aged == "Exported 9 days ago.", aged)

# ---- 8. leaving with unexported changes -----------------------------------------------------
# beforeunload cannot be observed without a real user gesture, so what is checked is the flag
# the handler reads: a write sets it, an export clears it.
dirty = run("""
  changed = false;
  resumePost('/entries/skills', new URLSearchParams({name:'Anodising'}).toString());
  await save();
  const afterWrite = changed;
  changed = false;
  return {afterWrite, afterExport: changed};
""", wait_ready=False)
check("a write arms the warning on leaving, an export disarms it",
      dirty["afterWrite"] is True and dirty["afterExport"] is False, dirty)

# ---- 9. a file that is not an export changes nothing ----------------------------------------
# The steps of the report: have a name and a skill, import a plain text file and a JSON file of
# another shape, and find both still there. Each refusal must also say so.
refused = run("""
  const alerts = [];
  window.alert = (m) => alerts.push(String(m));
  resumePost('/profile', new URLSearchParams({full_name: 'Keep Me'}).toString());
  resumePost('/entries/skills', new URLSearchParams({name: 'Keep This Skill'}).toString());
  await save();
  const before = resumeDump();
  const out = [];
  for (const text of ['this is plain text, not an export', '{"hello":1}', '']) {
    const dt = new DataTransfer();
    dt.items.add(new File([text], 'not-an-export.txt'));
    importDoc({files: dt.files, value: 'x'});
    await new Promise(r => setTimeout(r, 600));
    out.push({same: resumeDump() === before, stored: (await idbGet()) === before});
  }
  return {out, alerts: alerts.length, kept: before.includes('Keep Me') && before.includes('Keep This Skill')};
""", wait_ready=False)
check("a file that is not an export is refused and changes nothing",
      refused["kept"] and refused["alerts"] == 3
      and all(o["same"] and o["stored"] for o in refused["out"]), refused)

# ---- 10. Personal details survive a switch of section ----------------------------------------
# Type a name, leave the field (the browser's change event), go to Experience and come back.
kept = run("""
  const wait = (ms) => new Promise(r => setTimeout(r, ms));
  const tab = async (key) => {
    document.querySelector(`.rail nav a[href$="tab=${key}"]`).click();
    await wait(600);
  };
  await tab('profile');
  const f = document.querySelector('[name=full_name]');
  f.value = 'Typed Then Switched';
  f.dispatchEvent(new Event('change', {bubbles: true}));
  await tab('experiences');
  await tab('profile');
  const back = document.querySelector('[name=full_name]').value;
  return {back, stored: (await idbGet()).includes('Typed Then Switched')};
""", wait_ready=False)
check("Personal details survive switching section and back",
      kept["back"] == "Typed Then Switched" and kept["stored"], kept)

# ---- 11. the export reminder is written again after a repaint -------------------------------
# The store is told it was never exported, then a section switch and a saved skill each repaint
# the panel. The line has to be there after both.
reminder = run("""
  const wait = (ms) => new Promise(r => setTimeout(r, ms));
  const read = () => ({ago: document.getElementById('exportedago').textContent,
                       warn: document.getElementById('exportnag').textContent});
  await idbSet(EXPORTED_KEY, '');
  await nag();
  const first = read();
  document.querySelector('.rail nav a[href$="tab=skills"]').click();
  await wait(600);
  const afterSwitch = read();
  // a hide-all press asks first, the confirmation saves and draws the editor again, and the
  // second press, which now offers show all, puts it back at once
  for (let i = 0; i < 2; i++) {
    document.querySelector('form.tickallform[action="/entries/skills/visible-all"]').requestSubmit();
    await wait(300);
    if (document.getElementById('hidebox').open) document.querySelector('#hidebox .primary').click();
    await wait(800);
  }
  return {first, afterSwitch, afterSave: read()};
""", wait_ready=False)
check("the export reminder survives a section switch and a save",
      all(r["ago"] == "" and "lives only in this browser" in r["warn"]
          for r in (reminder["first"], reminder["afterSwitch"], reminder["afterSave"])), reminder)

# ---- stage 3: the editor -------------------------------------------------------------------
# The checks above leave the store full of their own entries, so each of these opens the section
# it is about and sets up what it needs. WAIT is the pause the page needs to repaint after a write.
WAIT = "const wait = (ms) => new Promise(r => setTimeout(r, ms));\n"
OPEN = WAIT + """
  // the welcome dialog of a first visit is modal, and nothing behind it can take the focus
  const welcome = document.getElementById('welcomebox');
  if (welcome && welcome.open) welcome.close();
  const open = async (key) => {
    document.querySelector(`.rail nav a[href$="tab=${key}"]`).click();
    await wait(700);
  };
  // typing into a field the way a person does: the value changes and the field says so
  const type = async (el, text) => {
    el.focus();
    el.value = text;
    el.dispatchEvent(new Event('input', {bubbles: true}));
    el.dispatchEvent(new Event('change', {bubbles: true}));
    await wait(150);
  };
  // the plus under a list opens an empty form above the list, and this is that form
  const plus = async (table) => {
    document.querySelector(`[data-add="${table}"]`).click();
    await wait(200);
    return document.querySelector('.editpane > .entry[data-id=""]:not([hidden])');
  };
  const openEntry = () => document.querySelector('.editpane > .entry:not([hidden])');
"""

# ---- 12. the job form: role first, one date line, Current hides the end date ---------------
job = run(OPEN + """
  await open('experiences');
  const dlg = await plus('experiences');
  const box = (sel) => dlg.querySelector(sel).getBoundingClientRect();
  const mid = (r) => r.top + r.height / 2;
  const ends = [...dlg.querySelectorAll('[name^="date_end"]')];
  const tick = dlg.querySelector('[name="is_current"]');
  const endBox = ends[0].closest('.f');
  const open0 = ends.every((e) => !e.disabled) && !endBox.hidden;
  tick.click();
  const closed = endBox.hidden && ends.every((e) => !e.disabled);
  tick.click();
  const reopened = ends.every((e) => !e.disabled) && !endBox.hidden;
  const ys = [box('[name="date_start_m"]'), box('[name="date_end_m"]'), box('[name="is_current"]')].map(mid);
  // role; employer and location on one line; description; the date line
  const roleAbove = box('[name="role"]').top < box('[name="org"]').top
    && Math.abs(box('[name="org"]').top - box('[name="place"]').top) < 2
    && box('[name="org"]').left < box('[name="place"]').left
    && box('[name="place"]').bottom < box('[name="body"]').top
    && box('[name="body"]').bottom < box('[name="date_start_m"]').top;
  const draftRow = document.querySelector('.sortable[data-table="experiences"] > .record.draft');
  // a role alone is not kept yet, but the new row already shows it
  await type(dlg.querySelector('[name="role"]'), 'Check Role');
  const early = JSON.parse(resumeDump()).tables.experiences.some((j) => j.role === 'Check Role');
  const rowName = draftRow.querySelector('.what').textContent.trim();
  // with an employer it is kept, and the cursor stays where it was
  await type(dlg.querySelector('[name="org"]'), 'Check Employer');
  const kept = dlg.dataset.id;
  const focus = document.activeElement.name;
  // fill it in with a year alone, the way a student would
  await type(dlg.querySelector('[name="date_start_y"]'), '2023');
  await type(dlg.querySelector('[name="body"]'), 'A short story of the job.');
  // an end date, then Current: the end date is hidden and kept, and comes back when unticked
  await type(dlg.querySelector('[name="date_end_y"]'), '2025');
  await type(dlg.querySelector('[name="date_end_m"]'), '02');
  tick.click();
  await wait(500);
  const saved = JSON.parse(resumeDump()).tables.experiences.find((j) => j.role === 'Check Role');
  const hiddenKept = endBox.hidden && dlg.querySelector('[name="date_end_y"]').value === '2025';
  tick.click();
  await wait(500);
  const unticked = JSON.parse(resumeDump()).tables.experiences.find((j) => j.role === 'Check Role');
  const shownBack = !endBox.hidden && dlg.querySelector('[name="date_end_y"]').value === '2025'
    && dlg.querySelector('[name="date_end_m"]').value === '02';
  tick.click();
  await wait(500);
  const row = document.querySelector(`.sortable[data-table="experiences"] > .record[data-id="${kept}"]`);
  return {roleAbove, oneLine: Math.max(...ys) - Math.min(...ys) < 12, open0, closed, reopened, saved,
          hiddenKept, unticked: unticked.date_end + '/' + unticked.is_current, shownBack,
          early, rowName, kept, focus, picked: row && row.classList.contains('sel'),
          line2: row && row.querySelector('.l2 .dates').textContent.trim(),
          label: [...dlg.querySelectorAll('.f > span')].map((e) => e.textContent.trim()).includes('Description')};
""", wait_ready=False)
check("job form: role, employer beside location, description, then From, To and tick on one line",
      job["roleAbove"] and job["oneLine"], job)
check("job form: Current closes To and unticking opens it",
      job["open0"] and job["closed"] and job["reopened"], job)
check("job form: a new job is kept once it has a role and an employer",
      job["early"] is False and job["rowName"] == "Check Role" and job["kept"] and job["focus"] == "org"
      and job["picked"], job)
check("job form: description, a year alone and Current are stored, the row says so",
      job["saved"]["body"] == "A short story of the job." and job["saved"]["date_start"] == "2023"
      and job["saved"]["is_current"] == "1" and job["line2"] == "2023 to now" and job["label"], job)
check("job form: Current keeps the end date, hidden, and unticking shows it again",
      job["saved"]["date_end"] == "2025-02" and job["hiddenKept"] and job["unticked"] == "2025-02/0"
      and job["shownBack"], job)

# ---- 13. the study form mirrors the job form, and a study has bullet points ----------------
study = run(OPEN + """
  await open('education');
  const dlg = await plus('education');
  const top = (n) => dlg.querySelector(`[name="${n}"]`).getBoundingClientRect().top;
  const layout = {programAbove: top('program') < top('institution') && top('institution') === top('place')
                    && top('place') < top('body') && top('body') < top('date_start_m'),
                  dateLine: !!dlg.querySelector('.dateline [name="is_current"]'),
                  tick: dlg.querySelector('.dateline .check span').textContent.trim(),
                  text: !!dlg.querySelector('[name="body"]')};
  await type(dlg.querySelector('[name="program"]'), 'Check Programme');
  await type(dlg.querySelector('[name="institution"]'), 'Check Institution');
  await type(dlg.querySelector('[name="body"]'), 'Core subjects: statistics.');
  const st = JSON.parse(resumeDump()).tables.education.find((s) => s.program === 'Check Programme');
  const fold = () => document.getElementById('fold-education-' + st.id);
  const rows = () => [...fold().querySelectorAll('.sortable[data-table="bullets"] > .record')];
  const add = async (text) => {
    const f = fold().querySelector('form.addbullet');
    f.querySelector('[name="body"]').value = text;
    f.requestSubmit();
    await wait(800);
  };
  await add('First study bullet');
  await add('Second study bullet');
  const added = rows().map((r) => r.querySelector('textarea').value.trim());
  const owners = JSON.parse(resumeDump()).tables.bullets.filter((b) => b.education_id === st.id)
    .map((b) => [b.experience_id, b.education_id]);
  // edit the first one in its own box
  await type(rows()[0].querySelector('textarea'), 'First study bullet, edited');
  const edited = JSON.parse(resumeDump()).tables.bullets.find((b) => b.id === rows()[0].dataset.id).body;
  // hide the second: its eye crosses out, the study's own control is mixed, its row has a ring
  rows()[1].querySelector('.eye').click();
  await wait(500);
  const unticked = rows()[1].classList.contains('off') && rows()[1].querySelector('.eye').getAttribute('aria-pressed') === 'false';
  const mixed = fold().querySelector('form.bullettick').dataset.tick;
  const row = document.querySelector(`.sortable[data-table="education"] > .record[data-id="${st.id}"]`);
  const dots = [...row.querySelectorAll('.dot')].map((d) => d.classList.contains('hid') ? 'o' : '*').join('');
  // reorder: write the reverse order, as a drag does
  const ids = rows().map((r) => r.dataset.id).reverse().join(',');
  resumePost('/entries/bullets/reorder', new URLSearchParams({ids}).toString());
  await go(route(), false, true);
  const reordered = rows().map((r) => r.dataset.id).join(',') === ids;
  // delete the first of the new order
  const gone = rows()[0].dataset.id;
  askDelete('bullets', gone, 'x');
  document.getElementById('delform').requestSubmit();
  await wait(800);
  const deleted = !rows().some((r) => r.dataset.id === gone);
  return {layout, added, owners, edited, unticked, mixed, dots, reordered, deleted, left: rows().length,
          stillPicked: openEntry() && openEntry().dataset.id === st.id};
""", wait_ready=False)
check("study form: programme, institution beside location, text, the date line",
      study["layout"]["programAbove"] and study["layout"]["dateLine"]
      and study["layout"]["tick"] == "Current study" and study["layout"]["text"], study["layout"])
check("a study takes bullet points: add and edit",
      study["added"] == ["First study bullet", "Second study bullet"]
      and study["edited"] == "First study bullet, edited"
      and study["owners"] == [["", study["owners"][0][1]]] * 2 and study["owners"][0][1] != "", study)
check("a study's bullet points: eye, a ring on the row, reorder and delete",
      study["unticked"] and study["mixed"] == "mixed" and study["dots"] == "*o" and study["reordered"]
      and study["deleted"] and study["left"] == 1 and study["stillPicked"], study)

# ---- 14. Skills and languages are one entry with two lists --------------------------------
merged = run(OPEN + """
  const links = [...document.querySelectorAll('.rail nav a')].map((a) => a.getAttribute('href'));
  await open('skills');
  const lists = [...document.querySelectorAll('.editor .group .sortable')].map((l) => l.dataset.table);
  const dlg = await plus('languages');
  await type(dlg.querySelector('[name="name"]'), 'Check Language');
  await type(dlg.querySelector('[name="level"]'), 'B2');
  await wait(400);
  const names = [...document.querySelectorAll('.sortable[data-table="languages"] .what')].map((e) => e.textContent.trim());
  return {links, lists, names, title: document.querySelector('.editor h1').textContent,
          flat: [...document.querySelectorAll('.editor .group')].every((g) => g.classList.contains('flat')),
          level: (JSON.parse(resumeDump()).tables.languages.find((l) => l.name === 'Check Language') || {}).level};
""", wait_ready=False)
check("one sidebar entry for skills and languages",
      sum(l.endswith("tab=skills") for l in merged["links"]) == 1
      and not any(l.endswith("tab=languages") for l in merged["links"])
      and merged["title"] == "Skills & languages", merged)
check("both lists are on that screen, languages on top, and a language can be added",
      merged["lists"] == ["languages", "skills"] and merged["flat"] and "Check Language" in merged["names"]
      and merged["level"] == "B2", merged)

# ---- 15. Personal details take a street and a postcode, hidden at first --------------------
address = run(OPEN + """
  await open('profile');
  const f = (n) => document.querySelector(`form[action="/profile"] [name="${n}"]`);
  const eye = (n) => document.querySelector(`.fw[data-field="${n}"] .eye`);
  const fields = {street: !!f('street'), postcode: !!f('postcode')};
  const startedEmpty = f('street').value === '' && f('postcode').value === '';
  const startedHidden = eye('street').getAttribute('aria-pressed') === 'false'
    && eye('postcode').getAttribute('aria-pressed') === 'false';
  const eyes = document.querySelectorAll('.fw[data-field] .eye').length;
  f('street').value = 'Voorbeeldstraat 1';
  f('postcode').value = '3511 AA';
  f('postcode').dispatchEvent(new Event('change', {bubbles: true}));
  await wait(300);
  eye('street').click();
  await wait(300);
  await open('skills');
  await open('profile');
  return {fields, startedEmpty, startedHidden, eyes, street: f('street').value, postcode: f('postcode').value,
          stored: JSON.parse(resumeDump()).profile.street, hidden: JSON.parse(resumeDump()).profile.hidden,
          streetShown: eye('street').getAttribute('aria-pressed')};
""", wait_ready=False)
check("personal details: street and postcode, empty and hidden at first, kept",
      all(address["fields"].values()) and address["startedEmpty"] is True and address["startedHidden"]
      and address["street"] == "Voorbeeldstraat 1" and address["postcode"] == "3511 AA"
      and address["stored"] == "Voorbeeldstraat 1", address)
check("personal details: every one has an eye, and the eye shows the street",
      address["eyes"] == 8 and address["streetShown"] == "true" and "street" not in address["hidden"].split(","),
      address)

# ---- 16. an activity takes a role, an organisation, dates and a text ------------------------
activity = run(OPEN + """
  await open('activities');
  const dlg = await plus('activities');
  const names = [...dlg.querySelectorAll('input, textarea, select')].map((e) => e.name);
  const need = ['title', 'role', 'org', 'body', 'date_start_m', 'date_start_y', 'date_end_y', 'is_current'];
  // title; role and organisation on one line; description; the date line
  const top = (n) => dlg.querySelector(`[name="${n}"]`).getBoundingClientRect().top;
  const order = top('title') < top('role') && top('role') === top('org') && top('org') < top('body')
    && top('body') < top('date_start_m');
  await type(dlg.querySelector('[name="title"]'), 'Check Activity');
  await type(dlg.querySelector('[name="role"]'), 'Treasurer');
  await type(dlg.querySelector('[name="org"]'), 'Check Club');
  await type(dlg.querySelector('[name="date_start_y"]'), '2025');
  await type(dlg.querySelector('[name="date_start_m"]'), '09');
  dlg.querySelector('[name="is_current"]').click();
  const toOff = dlg.querySelector('[name="date_end_y"]').closest('.f').hidden
    && !dlg.querySelector('[name="date_end_y"]').disabled;
  await type(dlg.querySelector('[name="body"]'), 'Budget of ninety members.');
  await wait(400);
  const a = JSON.parse(resumeDump()).tables.activities.find((x) => x.title === 'Check Activity');
  return {missing: need.filter((n) => !names.includes(n)), order, toOff, a};
""", wait_ready=False)
check("activities: role, organisation, dates, Current and text",
      not activity["missing"] and activity["order"] and activity["toOff"] and activity["a"]["role"] == "Treasurer"
      and activity["a"]["org"] == "Check Club" and activity["a"]["date_start"] == "2025-09"
      and activity["a"]["is_current"] == "1" and activity["a"]["body"] == "Budget of ninety members.",
      activity)

# ---- 17. the CV language is chosen in the Look panel ---------------------------------------
lang = run(OPEN + """
  const sel = () => document.querySelector('.look select[name="lang"]');
  const codes = [...sel().options].map((o) => o.value);
  sel().value = 'nl';
  sel().dispatchEvent(new Event('change', {bubbles: true}));
  await wait(900);
  const out = {codes, stored: JSON.parse(resumeDump()).settings.lang, shown: sel().value};
  sel().value = 'en';
  sel().dispatchEvent(new Event('change', {bubbles: true}));
  await wait(900);
  out.back = JSON.parse(resumeDump()).settings.lang;
  return out;
""", wait_ready=False)
check("the Look panel sets the CV language",
      lang["codes"] == ["en", "nl", "fr", "de", "es", "it", "pt"]
      and lang["stored"] == "nl" and lang["shown"] == "nl" and lang["back"] == "en", lang)

# ---- 18. the download in the Versions heading, with the file name asked ----------------------
download_ = run(OPEN + """
  resumePost('/profile', new URLSearchParams({full_name: 'Noor Hendriks'}).toString());
  await open('profile');
  const got = [];
  const real = window.download;
  window.download = (name, type, b64) => got.push({name, type, head: atob(b64).slice(0, 4)});
  const btn = document.querySelector('.vaulthead button[onclick^="pdfOpen"]');
  btn.click();
  await wait(300);
  const dlg = document.getElementById('pdfbox');
  const out = {visible: !!btn && btn.offsetParent !== null, open: dlg.open,
               start: document.getElementById('pdfname').value};
  document.getElementById('pdfname').value = 'CV Noor Hendriks Stage';
  dlg.querySelector('form').requestSubmit();
  await wait(1500);
  window.download = real;
  out.got = got;
  out.report = document.getElementById('genbox').open;
  document.getElementById('genbox').close();
  return out;
""", wait_ready=False)
check("the download beside Versions asks for the file name, CV and the name",
      download_["visible"] and download_["open"] and download_["start"] == "CV Noor Hendriks", download_)
check("Download PDF hands over a PDF under the name given",
      download_["got"] == [{"name": "CV Noor Hendriks Stage.pdf", "type": "application/pdf", "head": "%PDF"}]
      and download_["report"], download_)

# ---- 19. Enter in a short list adds the next entry, and the cursor stays in the bullet box ---
enter = run(OPEN + """
  await open('skills');
  const dlg = await plus('skills');
  const box = dlg.querySelector('[name="name"]');
  await type(box, 'Enter Skill');
  // Shift+Enter must not open the next one and Enter must not type a line break
  box.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', shiftKey: true, bubbles: true, cancelable: true}));
  await wait(400);
  const afterShift = !!document.querySelector('.editpane > .entry[data-id=""]');
  const ev = new KeyboardEvent('keydown', {key: 'Enter', bubbles: true, cancelable: true});
  box.dispatchEvent(ev);
  await wait(600);
  const afterEnter = JSON.parse(resumeDump()).tables.skills.filter((s) => s.name === 'Enter Skill').length;
  const next = document.querySelector('.editpane > .entry[data-id=""]:not([hidden])');
  const nextFocused = !!next && document.activeElement === next.querySelector('[name="name"]');
  // a bullet point: the form is sent the way Enter sends it, and the cursor is still in the box
  await open('experiences');
  const jobId = openEntry().dataset.id;
  const field = () => document.querySelector(`.addbullet[data-owner="experiences-${jobId}"] input[name="body"]`);
  field().value = 'A bullet typed without the mouse';
  field().focus();
  field().form.requestSubmit();
  await wait(1000);
  const focused = document.activeElement === field();
  const empty = field().value === '';
  field().value = 'A second one';
  field().form.requestSubmit();
  await wait(1000);
  return {afterShift, afterEnter, prevented: ev.defaultPrevented, nextFocused, focused, empty,
          second: document.activeElement === field(),
          bullets: JSON.parse(resumeDump()).tables.bullets.filter((b) => /typed without|second one/.test(b.body)).length};
""", wait_ready=False)
check("Enter in a new skill keeps it and opens the next, Shift+Enter does not",
      enter["afterShift"] is False and enter["afterEnter"] == 1 and enter["prevented"] and enter["nextFocused"], enter)
check("after adding a bullet point the cursor stays in the bullet box",
      enter["focused"] and enter["empty"] and enter["second"] and enter["bullets"] == 2, enter)

# ---- 20. Start fresh is its own link under Your data, not part of Import ---------------------
fresh = run(OPEN + """
  const link = document.getElementById('startfresh');
  const out = {inPanel: !!link && !!link.closest('#datapanel'), inDialog: !!link && !!link.closest('dialog'),
               importDialog: !!document.getElementById('importchoice')};
  link.click();
  await wait(300);
  out.opens = document.getElementById('freshbox').open;
  document.getElementById('freshbox').close();
  out.untouched = JSON.parse(resumeDump()).tables.skills.length > 0;
  return out;
""", wait_ready=False)
check("Start fresh is a link under Your data and opens its own dialog",
      fresh["inPanel"] and not fresh["inDialog"] and fresh["opens"] and fresh["untouched"], fresh)
check("the Import button no longer holds Start fresh", not fresh["importDialog"], fresh)

# ---- 21. the first visit opens on Personal details with a dialog, once --------------------
# The store and the welcomed flag are both emptied, which is what a browser that has never seen
# the page looks like.
run("""
  const db = await idb();
  await new Promise((ok) => {
    const tx = db.transaction(STORE, 'readwrite');
    tx.objectStore(STORE).clear();
    tx.oncomplete = ok;
  });
  return true;
""", wait_ready=False)
goto(BASE + "/")
first = run(WAIT + """
  for (let i = 0; i < 200 && !document.querySelector('.grid4'); i++) await wait(50);
  await wait(500);
  const dlg = document.getElementById('welcomebox');
  const out = {open: !!dlg && dlg.open, onProfile: !!document.querySelector('.editor [name="full_name"]'),
               title: document.querySelector('.editor h1').textContent,
               text: dlg ? dlg.textContent : ''};
  dlg.close();
  return out;
""", wait_ready=False)
check("a first visit opens on Personal details with the welcome dialog",
      first["open"] and first["onProfile"] and first["title"] == "Personal details", first)
check("the welcome explains how it works and how saving works",
      "How it works" in first["text"] and "How saving works" in first["text"]
      and "Export a copy" in first["text"], first["text"][:200])
goto(BASE + "/")
again = run(WAIT + """
  for (let i = 0; i < 200 && !document.querySelector('.grid4'); i++) await wait(50);
  await wait(500);
  const out = {openAgain: document.getElementById('welcomebox').open};
  dlgToggle('helpbox');
  const button = [...document.querySelectorAll('#helpbox button')].find((b) => /welcome/i.test(b.textContent));
  out.helpButton = !!button;
  button.click();
  await wait(200);
  out.reopened = document.getElementById('welcomebox').open;
  out.helpClosed = !document.getElementById('helpbox').open;
  document.getElementById('welcomebox').close();
  return out;
""", wait_ready=False)
check("the welcome is shown once and can be reopened from help",
      again["openAgain"] is False and again["helpButton"] and again["reopened"] and again["helpClosed"], again)

# ---- 22. the sidebar collapses to a thin bar of icons that still open their section --------
rail1 = run(OPEN + """
  localStorage.removeItem('offgridresume.rail');
  railApply();
  const wide = () => document.querySelector('.rail').getBoundingClientRect().width;
  const start = {state: document.documentElement.dataset.rail, width: wide()};
  document.querySelector('.railtoggle').click();
  await wait(200);
  const toggled = {state: document.documentElement.dataset.rail, width: wide()};
  const icons = [...document.querySelectorAll('.rail nav a .ico')].filter((i) => i.offsetParent !== null).length;
  const labels = [...document.querySelectorAll('.rail nav a .lbl')].filter((i) => i.offsetParent !== null).length;
  const named = [...document.querySelectorAll('.rail nav a')].every((a) => a.title);
  document.querySelector('.rail nav a[href$="tab=education"]').click();
  await wait(700);
  return {start, toggled, icons, labels, named, opens: document.querySelector('.editor h1').textContent,
          stored: localStorage.getItem('offgridresume.rail')};
""", wait_ready=False)
check("the sidebar collapses to a thin bar of section icons",
      rail1["toggled"]["state"] == "collapsed" and rail1["toggled"]["width"] < 80
      and rail1["icons"] >= 6 and rail1["labels"] == 0 and rail1["named"], rail1)
check("an icon in the thin bar still opens its section",
      rail1["opens"] == "Education", rail1)
goto(BASE + "/?tab=education")
rail2 = run(WAIT + """
  for (let i = 0; i < 200 && !document.querySelector('.grid4'); i++) await wait(50);
  await wait(400);
  const out = {state: document.documentElement.dataset.rail,
               width: document.querySelector('.rail').getBoundingClientRect().width};
  document.querySelector('.railtoggle').click();
  await wait(200);
  out.expanded = {state: document.documentElement.dataset.rail,
                  width: document.querySelector('.rail').getBoundingClientRect().width};
  // a repaint of the whole page keeps the choice too
  show(route());
  await wait(600);
  out.afterPaint = document.documentElement.dataset.rail;
  localStorage.removeItem('offgridresume.rail');
  railApply();
  return out;
""", wait_ready=False)
check("the choice is remembered over a reload and a repaint",
      rail2["state"] == "collapsed" and rail2["width"] < 80 and rail2["expanded"]["state"] == "open"
      and rail2["expanded"]["width"] > 200 and rail2["afterPaint"] == "open", rail2)

# ---- 23. the pin to top button is gone -----------------------------------------------------
pin = run(OPEN + """
  await open('licences');
  return {pinbar: !!document.querySelector('.pinbar'),
          words: /pin to the top|unpin from the top/i.test(document.querySelector('.editor').textContent),
          lists: [...document.querySelectorAll('.editor .sortable')].map((l) => l.dataset.table)};
""", wait_ready=False)
check("the Licences screen has no pin to top button",
      not pin["pinbar"] and not pin["words"] and pin["lists"] == ["licences", "certificates"], pin)

# ---- 24. the four panes fit common laptop widths ---------------------------------------------
# No pane lies over another, the edit panel keeps its minimum width, a job title can be read, every
# row keeps to its two lines, and the form above the list stays inside the editor. Measured, not
# looked at. The
# sidebar is left to choose for itself, which is thin below 1280 pixels. The example is loaded
# when the store is empty, so there are jobs to read.
def pane_boxes(width, height):
    send("Emulation.setDeviceMetricsOverride", width=width, height=height, deviceScaleFactor=1, mobile=False)
    time.sleep(0.8)
    return run(OPEN + """
      localStorage.removeItem('offgridresume.rail');
      railApply();
      await open('experiences');
      const r = (sel) => { const b = document.querySelector(sel).getBoundingClientRect();
                           return {l: Math.round(b.left), r: Math.round(b.right), w: Math.round(b.width)}; };
      const title = document.querySelector('.sortable[data-table="experiences"] > .record .what');
      const rows = [...document.querySelectorAll('.sortable[data-table="experiences"] > .record')];
      const form = document.querySelector('.editpane > .entry:not([hidden])').getBoundingClientRect();
      return {rail: r('.rail'), editor: r('.editor'), viewer: r('.viewer'), page: r('.viewer .page'),
              vault: r('.vault'), title: title.clientWidth, full: title.scrollWidth,
              dialogRight: Math.round(form.right), dialogLeft: Math.round(form.left),
              rowHeights: [...new Set(rows.map((x) => Math.round(x.getBoundingClientRect().height)))],
              scrolls: document.documentElement.scrollWidth > innerWidth,
              swatchLines: new Set([...document.querySelectorAll('.lookpair .swatch')]
                .map((e) => Math.round(e.getBoundingClientRect().top))).size,
              swatchRight: Math.max(...[...document.querySelectorAll('.lookpair .swatch')]
                .map((e) => Math.round(e.getBoundingClientRect().right))),
              lookRight: Math.round(document.querySelector('.look').getBoundingClientRect().right),
              // each Look choice is its word above its dropdown, inside the panel; the two
              // dropdowns are one width, and it is at least what the longest language name needs
              lookSelects: (() => {
                const panel = document.querySelector('.look').getBoundingClientRect();
                const sels = [...document.querySelectorAll('.lookform select')];
                const widest = Math.max(...sels.map((sel) => {
                  const c = sel.cloneNode(true);
                  c.style.cssText = 'width:auto;position:absolute;visibility:hidden';
                  sel.parentNode.appendChild(c);
                  const w = c.getBoundingClientRect().width;
                  c.remove();
                  return w;
                }));
                return [...document.querySelectorAll('.lookform .f')].map((f) => {
                  const w = f.querySelector(':scope > span').getBoundingClientRect(), d = f.querySelector('select').getBoundingClientRect();
                  return {above: w.bottom <= d.top + 1, inside: d.left >= panel.left && d.right <= panel.right,
                          width: Math.round(d.width * 10) / 10, needs: Math.round(widest * 10) / 10}; }); })(),
              state: document.documentElement.dataset.rail};
    """, wait_ready=True)

for width, height in ((1024, 768), (1366, 768), (1440, 900), (1920, 940), (1920, 1080)):
    b = pane_boxes(width, height)
    label = f"{width}x{height}"
    check(f"{label}: no pane over another, nothing scrolls sideways",
          b["rail"]["r"] <= b["editor"]["l"] + 1 and b["editor"]["r"] <= b["viewer"]["l"] + 1
          and b["viewer"]["r"] <= b["vault"]["l"] + 1 and b["vault"]["r"] <= width + 1
          and b["page"]["l"] >= b["viewer"]["l"] and b["page"]["r"] <= b["viewer"]["r"] and not b["scrolls"], b)
    check(f"{label}: edit panel at least 27rem, a job title readable, rows on two lines, the form in the editor",
          b["editor"]["w"] >= 430 and b["title"] >= 120 and b["dialogLeft"] >= b["editor"]["l"]
          and b["dialogRight"] <= b["viewer"]["l"] + 2 and len(b["rowHeights"]) == 1
          and b["rowHeights"][0] < 70, b)
    check(f"{label}: the page is centred between the edit panel and the right sidebar, which is 22rem at 1920 wide",
          abs((b["page"]["l"] - b["editor"]["r"]) - (b["vault"]["l"] - b["page"]["r"])) <= 2
          and (width < 1920 or b["vault"]["w"] == 352), b)
    check(f"{label}: the photo and every accent colour on one line in the Look panel",
          b["swatchLines"] == 1 and b["swatchRight"] <= b["lookRight"], b)
    check(f"{label}: Template and CV language one width, the longest language name whole",
          len(b["lookSelects"]) == 2 and all(x["above"] and x["inside"] for x in b["lookSelects"])
          and abs(b["lookSelects"][0]["width"] - b["lookSelects"][1]["width"]) < 1
          and all(x["width"] >= x["needs"] for x in b["lookSelects"]), b)
send("Emulation.setDeviceMetricsOverride", width=1920, height=1080, deviceScaleFactor=1, mobile=False)

# ---- stage 4: saved versions and section order -----------------------------------------------
# A version is opened and worked in. Each check below starts from the full list.
CLOSED = OPEN + """
  // a card is pressed where a person presses it, on its date, which lets the press through to
  // the card's own link: a version opens, or closes when it is the open one
  const openCard = () => document.querySelector('.vaultitem.open');
  const press = async (card) => {
    card.scrollIntoView({block: 'nearest'});
    const r = card.querySelector('.when').getBoundingClientRect();
    document.elementFromPoint(r.left + 3, r.top + r.height / 2).click();
    await wait(900);
  };
  if (openVersion()) await press(openCard());
  const pick = (sel, value) => { const el = document.querySelector(sel); el.value = value;
    el.dispatchEvent(new Event('change', {bubbles: true})); return wait(900); };
  const saveVersion = async (name, description) => {
    dlgOpen('saver');
    const f = document.querySelector('#saver form');
    f.querySelector('[name="name"]').value = name;
    f.querySelector('[name="description"]').value = description || '';
    f.requestSubmit();
    await wait(1200);
    return openVersion();
  };
  const items = (doc, rid) => doc.resume_items.filter((i) => i.resume_id === rid)
    .map((i) => i.kind + ':' + i.item_id).sort().join(',');
"""

# ---- 25. a version is opened and worked in, by pressing its card ----------------------------
ver = run(CLOSED + """
  await open('skills');
  const rid = await saveVersion('Check Version', 'For the browser check');
  const doc0 = JSON.parse(resumeDump());
  const out = {rid, url: location.search,
    card: openCard() && [openCard().dataset.id, openCard().querySelector('.vname').textContent.trim(),
      openCard().getAttribute('aria-current'), document.querySelectorAll('.vaultitem.open').length],
    old: document.querySelectorAll('.verbar, .vaultitem a.btn, .vaultitem button[onclick^="dlgOpen"], dialog[id^="veredit"]').length,
    preview: document.querySelector('.viewer object').dataset.resume,
    gone: document.querySelectorAll('form[action$="/load"], form[action$="/store"]').length,
    dates: [...document.querySelectorAll('.vaultitem .when')].map((e) => e.textContent.trim()),
    every: !!document.querySelector('.rail .tickall')};
  const rec = document.querySelector('.sortable[data-table="skills"] > .record:not(.off)');
  rec.querySelector('.eye').click();
  await wait(500);
  await pick('.look select[name="key"]', 'single');
  await pick('.look select[name="lang"]', 'de');
  const doc1 = JSON.parse(resumeDump());
  const v = doc1.resumes.find((r) => r.id === rid);
  out.inVersion = items(doc1, rid).split(',').includes('skills:' + rec.dataset.id);
  out.fullListSame = JSON.stringify(doc0.tables) === JSON.stringify(doc1.tables)
    && JSON.stringify(doc0.settings) === JSON.stringify(doc1.settings);
  out.othersSame = doc0.resumes.filter((r) => r.id !== rid).every((r) =>
    JSON.stringify(r) === JSON.stringify(doc1.resumes.find((x) => x.id === r.id)) && items(doc0, r.id) === items(doc1, r.id));
  out.look = [v.template, v.lang];
  await press(openCard());
  out.closed = {open: !!openCard(), rid: openVersion(), url: location.search,
    preview: document.querySelector('.viewer object').dataset.resume,
    template: document.querySelector('.look select[name="key"]').value,
    ticked: !document.querySelector(`.sortable[data-table="skills"] > .record[data-id="${rec.dataset.id}"]`).classList.contains('off')};
  out.defaultTemplate = doc1.settings.default_template;
  await press(document.querySelector(`.vaultitem[data-id="${rid}"]`));
  out.reopened = openVersion() === rid && openCard().dataset.id === rid;
  await press(openCard());
  out.reclosed = openVersion() === '' && !openCard();
  return out;
""", wait_ready=False)
check("a version opened is the one highlighted card, with no bar, Open button or pen",
      ver["rid"] and ver["card"] == [ver["rid"], "Check Version", "true", 1] and ver["old"] == 0
      and "resume=" + ver["rid"] in ver["url"] and ver["preview"] == ver["rid"], ver)
check("Load and save over are gone, save dates are plain dates",
      ver["gone"] == 0 and ver["dates"] and all(
          __import__("re").fullmatch(r"\d{1,2} [A-Z][a-z]{2} \d{4}", d) for d in ver["dates"]), ver["dates"])
check("the sidebar has no show or hide all of its own", not ver["every"], ver["every"])
check("an eye and a look change land in the open version only",
      not ver["inVersion"] and ver["fullListSame"] and ver["othersSame"] and ver["look"] == ["single", "de"], ver)
check("pressing the open card closes it, back to the full list, and a press opens a card",
      ver["reopened"] and ver["reclosed"] and not ver["closed"]["open"] and ver["closed"]["rid"] == "" and "resume=" not in ver["closed"]["url"]
      and ver["closed"]["preview"] == "" and ver["closed"]["template"] == ver["defaultTemplate"]
      and ver["closed"]["ticked"], ver["closed"])

# ---- 25b. a personal detail's eye belongs to the open version ---------------------------------
eyes = run(CLOSED + """
  await open('profile');
  const doc0 = JSON.parse(resumeDump());
  const rid = await saveVersion('Check Eyes');
  const fw = () => document.querySelector('.fw[data-field="phone"]');
  const was = fw().classList.contains('off');
  fw().querySelector('.eye').click();
  await wait(500);
  const doc1 = JSON.parse(resumeDump());
  const out = {rid, was, greyed: fw().classList.contains('off'),
    mine: (doc1.resumes.find((r) => r.id === rid).hidden || '').split(',').includes('phone'),
    fullList: doc1.profile.hidden === doc0.profile.hidden,
    others: doc0.resumes.every((r) => (doc1.resumes.find((x) => x.id === r.id) || {}).hidden === r.hidden)};
  await press(openCard());
  out.closedShown = !fw().classList.contains('off');
  return out;
""", wait_ready=False)
check("a personal detail hidden in a version stays shown in the full list and other versions",
      eyes["rid"] and not eyes["was"] and eyes["greyed"] and eyes["mine"] and eyes["fullList"]
      and eyes["others"] and eyes["closedShown"], eyes)

# ---- 26. the issue 12 steps: the downloaded PDF is the template on screen --------------------
# Choose Double column and save a version, switch to Plain ATS, download. There is no save over:
# the switch is already in the version. PDFs are never byte identical, but one render is always
# the same length, so the download is compared with the render of the screen.
same = run(CLOSED + """
  await pick('.look select[name="key"]', 'double');
  const rid = await saveVersion('Check Issue 12');
  await pick('.look select[name="key"]', 'ats');
  const got = [];
  const real = window.download;
  window.download = (name, type, b64) => got.push(atob(b64).length);
  document.querySelector('.vaulthead button[onclick^="pdfOpen"]').click();
  await wait(300);
  document.querySelector('#pdfbox form').requestSubmit();
  await wait(1500);
  document.getElementById('genbox').close();
  // and the download button on the version in the list gives the same file
  document.querySelector('.vaultitem.open button[onclick^="pdfOpen"]').click();
  await wait(300);
  document.querySelector('#pdfbox form').requestSubmit();
  await wait(1500);
  document.getElementById('genbox').close();
  window.download = real;
  return {rid, got, screen: document.querySelector('.look select[name="key"]').value,
          version: resumePDF(rid).length, fullList: resumePDF('').length,
          stored: JSON.parse(resumeDump()).resumes.find((r) => r.id === rid).template};
""", wait_ready=False)
check("issue 12: the downloaded PDF is the template on screen",
      same["screen"] == "ats" and same["stored"] == "ats" and len(same["got"]) == 2
      and same["got"][0] == same["got"][1] == same["version"] != same["fullList"], same)

# ---- 27. a name and a description, edited in place on the card -----------------------------
named = run(CLOSED + """
  const rid = await saveVersion('Check Named');
  const other = JSON.parse(resumeDump()).resumes.find((r) => r.id !== rid).job_title;
  const card = () => document.querySelector(`.vaultitem[data-id="${rid}"]`);
  const stored = () => JSON.parse(resumeDump()).resumes.find((r) => r.id === rid);
  const key = (box, k) => box.dispatchEvent(new KeyboardEvent('keydown', {key: k, bubbles: true}));
  const out = {};
  // the name: a name in use is refused with the box still open, and Escape puts it back
  card().querySelector('button.vname').click();
  await wait(150);
  let box = card().querySelector('input.vedit');
  out.box = !!box && document.activeElement === box && box.value === 'Check Named';
  box.value = other;
  key(box, 'Enter');
  await wait(300);
  out.refused = (card().querySelector('.vaulterr') || {}).textContent || '';
  out.stillOpen = !!card().querySelector('input.vedit');
  out.kept = stored().job_title;
  key(box, 'Escape');
  await wait(150);
  out.escaped = card().querySelector('button.vname').textContent.trim();
  // a new name, kept by leaving the box
  card().querySelector('button.vname').click();
  await wait(150);
  box = card().querySelector('input.vedit');
  box.value = 'Check Renamed';
  box.blur();
  await wait(300);
  out.renamed = [stored().job_title, card().querySelector('button.vname').textContent.trim()];
  // the description, kept with Enter, and put back with Escape
  card().querySelector('button.vdesc').click();
  await wait(150);
  box = card().querySelector('textarea.vedit');
  box.value = 'Education first, for the internship';
  key(box, 'Enter');
  await wait(300);
  out.described = [stored().description, card().querySelector('button.vdesc').textContent.trim()];
  card().querySelector('button.vdesc').click();
  await wait(150);
  box = card().querySelector('textarea.vedit');
  box.value = 'Thrown away';
  key(box, 'Escape');
  await wait(200);
  out.cancelled = [stored().description, card().querySelector('button.vdesc').textContent.trim()];
  // two lines: the name with the date, smaller, at its right, then the description with the buttons
  const c = card(), el = (sel) => c.querySelector(sel).getBoundingClientRect();
  const size = (sel) => parseFloat(getComputedStyle(c.querySelector(sel)).fontSize);
  out.layout = [Math.abs(el('.vname').top - el('.when').top) < 8, el('.when').left >= el('.vname').right - 1,
    Math.abs(el('.when').right - el('.vaulttop').right) < 2, size('.when') < size('.vname'),
    el('.vaultrow2').top >= el('.vaulttop').bottom - 1, !/Saved/.test(c.innerText),
    Math.abs(el('.vaultacts').top - el('.vdesc').top) < 12];
  const plain = document.querySelector('.vaultitem:not(.open)');
  out.highlight = parseFloat(getComputedStyle(c).borderLeftWidth) >= 3
    && (!plain || getComputedStyle(c).backgroundColor !== getComputedStyle(plain).backgroundColor);
  document.querySelector('.vaulthead button[onclick^="pdfOpen"]').click();
  await wait(300);
  out.file = document.getElementById('pdfname').value;
  dlgClose('pdfbox');
  return out;
""", wait_ready=False)
check("a version's name and description are edited in place on its card",
      named["box"] and named["renamed"] == ["Check Renamed"] * 2
      and named["described"] == ["Education first, for the internship"] * 2
      and named["cancelled"] == ["Education first, for the internship"] * 2, named)
check("a name in use is refused, the file name is still asked",
      "already a version" in named["refused"] and named["stillOpen"] and named["kept"] == "Check Named"
      and named["escaped"] == "Check Named"
      and named["file"].startswith("CV") and "Renamed" not in named["file"], named)
check("a card is two lines, the name beside its date, and the open card is highlighted",
      all(named["layout"]) and named["highlight"], named)

# ---- 28. sections move by dragging, by their buttons and by the arrow keys -------------------
moved = run(CLOSED + """
  const keys = () => [...document.querySelectorAll('.rail nav .railrow')].map((r) => r.dataset.key);
  const stored = (rid) => { const d = JSON.parse(resumeDump());
    return rid ? d.resumes.find((r) => r.id === rid).order : d.settings.order; };
  const link = (key) => document.querySelector(`.rail nav .railrow[data-key="${key}"] > a`);
  const out = {fixed: [...document.querySelectorAll('.rail nav > a')].map((a) => a.getAttribute('href').split('tab=')[1])};
  // reset the default order, so the moves below start from a known one
  resumePost('/order', 'order=experiences,education,licences,skills,activities');
  show(route());
  await wait(600);
  out.start = keys();
  // a key: education up
  link('education').focus();
  link('education').dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowUp', bubbles: true, cancelable: true}));
  await wait(400);
  out.afterKey = [keys(), stored(''), document.activeElement === link('education')];
  // a button: activities up
  document.querySelector('.rail nav .railrow[data-key="activities"] .railmove button').click();
  await wait(400);
  out.afterButton = [keys(), stored('')];
  // a drag: skills above education
  const dt = new DataTransfer();
  const ev = (type, el, y) => el.dispatchEvent(new DragEvent(type, {bubbles: true, cancelable: true,
    dataTransfer: dt, clientY: y}));
  const target = link('education').getBoundingClientRect();
  ev('dragstart', link('skills'), 0);
  ev('dragover', link('education'), target.top + 2);
  ev('drop', link('education'), target.top + 2);
  ev('dragend', link('skills'), 0);
  await wait(400);
  out.afterDrag = [keys(), stored('')];
  // in a version: its own order, and the default stays
  const rid = await saveVersion('Check Order');
  const before = stored('');
  link('licences').focus();
  link('licences').dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowUp', bubbles: true, cancelable: true}));
  await wait(400);
  out.version = [keys(), stored(rid), stored('') === before];
  return out;
""", wait_ready=False)
check("Personal details and the profile texts stay on top and do not move",
      moved["fixed"] == ["profile", "descriptions"], moved["fixed"])
check("a section moves with the arrow keys and keeps the focus",
      moved["afterKey"][0] == ["education", "experiences", "licences", "skills", "activities"]
      and moved["afterKey"][1] == "education,experiences,licences,skills,languages,activities"
      and moved["afterKey"][2], moved["afterKey"])
check("a section moves with its arrow buttons",
      moved["afterButton"][1] == "education,experiences,licences,activities,skills,languages", moved["afterButton"])
check("a section moves by dragging",
      moved["afterDrag"][1] == "skills,languages,education,experiences,licences,activities", moved["afterDrag"])
check("with a version open the order is that version's",
      moved["version"][1] == "skills,languages,education,licences,experiences,activities"
      and moved["version"][2], moved["version"])

# ---- 29. a reload while the example shows brings your own resume back ------------------------
# The example is held in memory only, so a reload, like a closed tab, can only ever find your own.
mine29 = run(CLOSED + """
  if (view === 'example') { await toggleExample(); await wait(600); }
  resumePost('/entries/skills', new URLSearchParams({name: 'Mine Before The Example'}).toString());
  await save();
  const mine = await idbGet();
  await toggleExample();
  await wait(900);
  return mine;
""", wait_ready=False)
goto(BASE + "/?tab=skills")
reloaded = run(WAIT + """
  for (let i = 0; i < 200 && !document.querySelector('.grid4'); i++) await wait(50);
  await wait(600);
  return {example: view === 'example', button: document.getElementById('examplebtn').textContent,
          mine: [...document.querySelectorAll('.sortable[data-table="skills"] .what')]
            .some((e) => e.textContent.trim() === 'Mine Before The Example'),
          stored: (await idbGet()) === %s};
""" % json.dumps(mine29), wait_ready=False)
check("issue 32: a reload while the example shows brings your own resume back",
      not reloaded["example"] and reloaded["button"] == "Show example" and reloaded["mine"]
      and reloaded["stored"], reloaded)

# ---- fixes found in review ------------------------------------------------------------------
# Each of these opens the section it is about and sets up what it needs, as stage 3 does.

# ---- 30. issue 33: a quick second edit still reaches the preview ----------------------------
# Two edits less than a second apart. The preview must end on a render made from the last saved
# state, so every render is recorded with the document it was made from, and the object on
# screen is traced back to the render it came from.
quick = run(OPEN + """
  await open('profile');
  const renders = [], made = {};
  const realPDF = window.resumePDF;
  window.resumePDF = (id) => { renders.push(resumeDump()); return realPDF(id); };
  const realURL = URL.createObjectURL.bind(URL);
  URL.createObjectURL = (b) => {
    const u = realURL(b);
    if (b.type === 'application/pdf') made[u] = renders[renders.length - 1];
    return u;
  };
  const set = (name, v) => {
    const f = document.querySelector(`[name=${name}]`);
    f.value = v;
    f.dispatchEvent(new Event('change', {bubbles: true}));
  };
  set('phone', '+31 6 1111 2222');
  set('email', 'second.edit@example.com');
  await wait(5000);
  const objs = [...document.querySelectorAll('.viewer .page object')];
  const shown = objs.length ? objs[0].getAttribute('data').split('#')[0] : '';
  return {objects: objs.length, shown: (made[shown] || '').includes('second.edit@example.com'),
          stored: (await idbGet()).includes('second.edit@example.com'), renders: renders.length};
""", wait_ready=False)
check("issue 33: a second edit within a second still reaches the preview",
      quick["objects"] == 1 and quick["shown"] and quick["stored"], quick)

# ---- 31. issue 34: what is typed in a Personal details field is not lost -------------------
# Type into LinkedIn and never leave the field. The text must be stored a moment after the last
# key, and must also survive a reload made at once, which is the page being hidden.
typed = run(OPEN + """
  await open('profile');
  const f = document.querySelector('[name=linkedin]');
  f.focus();
  f.value = 'https://www.linkedin.com/in/typed-while-waiting';
  f.dispatchEvent(new Event('input', {bubbles: true}));
  await wait(1500);
  return {stored: (await idbGet()).includes('typed-while-waiting'), focused: document.activeElement === f,
          noSave: ![...document.querySelectorAll('.editor button')].some((b) => /Save personal details/.test(b.textContent))};
""", wait_ready=False)
check("there is no Save personal details button: typing saves",
      typed["noSave"], typed)
check("issue 34: text typed in a field is stored without leaving it",
      typed["stored"] and typed["focused"], typed)
run(OPEN + """
  await open('profile');
  const f = document.querySelector('[name=linkedin]');
  f.focus();
  f.value = 'https://www.linkedin.com/in/typed-then-reloaded';
  f.dispatchEvent(new Event('input', {bubbles: true}));
  return true;
""", wait_ready=False)
goto(BASE + "/?tab=profile")
reloaded_at_once = run(WAIT + """
  for (let i = 0; i < 200 && !document.querySelector('.grid4'); i++) await wait(50);
  await wait(600);
  const f = document.querySelector('[name=linkedin]');
  return {shown: f ? f.value : null, stored: (await idbGet()).includes('typed-then-reloaded')};
""", wait_ready=False)
check("issue 34: a reload made at once keeps the text of the field being typed in",
      reloaded_at_once["shown"] == "https://www.linkedin.com/in/typed-then-reloaded"
      and reloaded_at_once["stored"], reloaded_at_once)

# ---- 32. issue 35: every button and text colour reads at 4.5 to 1 in both themes -----------
# The pairs a button or a line of text is drawn in, read from the page's own colours, in the
# dark theme and the light one. The primary buttons are also measured as drawn.
contrast = run(OPEN + """
  await open('profile');
  const w = document.getElementById('welcomebox'); if (w && w.open) w.close();
  const rgb = (c) => c.match(/[\\d.]+/g).slice(0, 3).map(Number);
  const lum = (c) => { const f = (v) => { v /= 255; return v <= .03928 ? v / 12.92 : Math.pow((v + .055) / 1.055, 2.4); };
    return .2126 * f(c[0]) + .7152 * f(c[1]) + .0722 * f(c[2]); };
  const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + .05) / (Math.min(x, y) + .05); };
  // a custom property read as the colour it computes to, by drawing it
  const probe = document.createElement('i');
  document.body.appendChild(probe);
  const tok = (name) => { probe.style.color = `var(--${name})`; return rgb(getComputedStyle(probe).color); };
  const pairs = [['on-accent', 'accent'], ['on-accent', 'accent-press'], ['warn', 'warn-soft'],
    ['warn', 'paper'], ['hole', 'paper'], ['ink', 'paper'], ['ink-soft', 'paper'], ['ink-soft', 'panel'],
    ['ink-soft', 'pill'], ['accent', 'paper'], ['accent', 'panel'], ['accent', 'accent-soft'], ['ink', 'panel']];
  // a colour read mid-transition is neither theme's
  const still = document.createElement('style');
  still.textContent = '*, *::before, *::after { transition: none !important; }';
  document.head.appendChild(still);
  const out = {};
  for (const theme of ['dark', 'light']) {
    document.documentElement.dataset.theme = theme;
    await wait(100);
    out[theme] = pairs.map(([f, b]) => [f + ' on ' + b, +ratio(tok(f), tok(b)).toFixed(2)]).filter((p) => p[1] < 4.5);
    const drawn = [...document.querySelectorAll('button.primary')].filter((b) => b.offsetWidth);
    out[theme + 'Buttons'] = drawn.length;
    for (const b of drawn) {
      const r = ratio(rgb(getComputedStyle(b).color), rgb(getComputedStyle(b).backgroundColor));
      if (r < 4.5) out[theme].push([b.textContent.trim() + ' button', +r.toFixed(2)]);
    }
  }
  return out;
""", wait_ready=False)
check("issue 35: text and button colours read at 4.5 to 1 in the dark theme",
      contrast["dark"] == [] and contrast["darkButtons"] > 0, contrast)
check("issue 35: and in the light theme",
      contrast["light"] == [] and contrast["lightButtons"] > 0, contrast)

# ---- 33. issue 24: an uploaded picture can be removed ---------------------------------------
# Upload one, press Change picture and then Remove picture in the picture window, and find it
# gone from the browser copy and the export, with
# no image in the PDF the preview shows.
removed = run(OPEN + """
  const c = document.createElement('canvas');
  c.width = c.height = 64;
  const g = c.getContext('2d');
  g.fillStyle = '#1f4e79'; g.fillRect(0, 0, 64, 64);
  g.fillStyle = '#e8e8e9'; g.fillRect(16, 8, 32, 32);
  const up = resumePost('/profile/photo', new URLSearchParams({photo: c.toDataURL('image/png').split(',')[1],
    zoom: '1', offx: '0.5', offy: '0.28'}).toString());
  if (!up.ok) throw new Error(up.text);
  resumePost('/photo', 'on=1');
  await save();
  await open('skills');
  await open('profile');
  const image = () => new TextDecoder('latin1').decode(resumePDF('')).includes('/Subtype /Image');
  const photoOf = (text) => JSON.parse(text).photo;
  const before = {pdf: image(), kept: photoOf(resumeDump()).length > 0};
  const change = [...document.querySelectorAll('.portrait button')].map((b) => b.textContent.trim());
  document.querySelector('.portrait button').click();
  await wait(200);
  const box = document.getElementById('cropper');
  const hint = /JPEG, PNG or GIF/.test(box.textContent);
  const btn = [...box.querySelectorAll('button')].find((b) => b.textContent.trim() === 'Remove picture');
  if (!btn) return {before, change, hint, button: false};
  // pressing it only asks: the picture is still there until the question is answered Remove
  btn.click();
  await wait(300);
  const asks = document.getElementById('picbox').open && photoOf(resumeDump()).length > 0;
  dlgClose('picbox');
  await wait(200);
  const cancelled = photoOf(resumeDump()).length > 0 && document.getElementById('cropper').open;
  btn.click();
  await wait(300);
  document.querySelector('#picbox button[type="submit"]').click();
  await wait(1200);
  return {before, change, hint, button: true, asks, cancelled, closed: !document.getElementById('cropper').open,
          dump: photoOf(resumeDump()), stored: photoOf(await idbGet()), pdf: image(),
          offered: [...document.querySelectorAll('#cropper button')].some((b) => b.textContent.trim() === 'Remove picture'),
          upload: [...document.querySelectorAll('.portrait button')].map((b) => b.textContent.trim())};
""", wait_ready=False)
check("one Change picture button, and the picture window offers Remove without the file hint",
      removed["before"]["pdf"] and removed["before"]["kept"] and removed["change"] == ["Change picture"]
      and removed["button"] and not removed["hint"], removed)
check("issue 115: Remove picture asks first, and Cancel keeps the picture",
      removed.get("asks") and removed.get("cancelled"), removed)
check("issue 24: removing it clears the browser copy, the export and the PDF",
      removed.get("dump") == "" and removed.get("stored") == "" and removed.get("pdf") is False
      and removed.get("offered") is False and removed.get("upload") == ["Change picture"]
      and removed.get("closed"), removed)

# ---- 34. issue 37: a refused import says why in plain words ------------------------------------
# What the person sees is one sentence: the file is not an export and nothing was changed. The
# parser's own message, "invalid character 'h'" and the like, is not part of it.
words = run("""
  const alerts = [];
  window.alert = (m) => alerts.push(String(m));
  const before = resumeDump();
  for (const text of ['this is plain text, not an export', '{"hello":1}', '', '<html>']) {
    const dt = new DataTransfer();
    dt.items.add(new File([text], 'not-an-export.txt'));
    importDoc({files: dt.files, value: 'x'});
    await new Promise(r => setTimeout(r, 500));
  }
  return {alerts, same: resumeDump() === before};
""", wait_ready=False)
want_words = "That file is not an OffGridResume export, so nothing was changed."
check("issue 37: a refused file gets one plain sentence and changes nothing",
      len(words["alerts"]) == 4 and all(a == want_words for a in words["alerts"]) and words["same"], words)

# ---- 35. sidebar names on one line, the buttons under the title, languages in their own words --
# The widest names are Licences & certificates and Skills & languages. A label that wraps is
# taller than one line. The sidebar is forced open, because below 1280 pixels it starts thin.
side = run(OPEN + """
  localStorage.setItem('offgridresume.rail', 'open');
  railApply();
  await wait(300);
  const rows = [...document.querySelectorAll('.rail nav a .lbl')].map((l) => {
    const line = parseFloat(getComputedStyle(l).lineHeight);
    return [l.textContent.trim(), l.getBoundingClientRect().height <= line * 1.2];
  });
  // under the name, one row of round buttons: theme, help, collapse
  const word = document.querySelector('.brand .wordmark').getBoundingClientRect();
  const btns = [...document.querySelectorAll('.brandbtns button')].map((b) => {
    const r = b.getBoundingClientRect();
    return {what: b.getAttribute('aria-label'), top: Math.round(r.top), left: r.left, below: r.top >= word.bottom};
  });
  // the theme button is a circle that moves round light, dark and the system's, three presses
  // bring it back, and the drawing, the words, the colours and the stored choice follow
  const tb = () => document.querySelector('.themebtn');
  const cycle = [];
  for (let i = 0; i < 3; i++) {
    tb().click();
    await wait(500);
    cycle.push({mode: tb().dataset.mode, label: tb().getAttribute('aria-label'), title: tb().title,
      theme: document.documentElement.dataset.theme, stored: JSON.parse(resumeDump()).settings.theme || '',
      shown: [...tb().querySelectorAll('svg')].filter((g) => getComputedStyle(g).display !== 'none').map((g) => g.getAttribute('class')),
      round: tb().offsetWidth === tb().offsetHeight && getComputedStyle(tb()).borderRadius === '50%'});
  }
  const system = matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  // the longest name, in bold, beside a count of three digits: whole, and nearly touching it
  await open('licences');
  const lic = document.querySelector('.rail nav a[href$="tab=licences"]');
  lic.querySelector('b').textContent = '100';
  const lbl = lic.querySelector('.lbl');
  const range = document.createRange();
  range.selectNodeContents(lbl);
  const fit = {bold: getComputedStyle(lic).fontWeight >= 600, size: parseFloat(getComputedStyle(lic).fontSize),
    text: range.getBoundingClientRect().width, room: lbl.clientWidth, whole: lbl.scrollWidth <= lbl.clientWidth};
  const out = {rows, wrapped: rows.filter((r) => !r[1]).map((r) => r[0]), btns, fit, cycle, system,
    titleSize: parseFloat(getComputedStyle(document.querySelector('.brand .wordmark')).fontSize),
    footGone: !document.querySelector('.rail .railfoot'),
    langs: [...document.querySelectorAll('.look select[name="lang"] option')].map((o) => o.textContent.trim())};
  localStorage.removeItem('offgridresume.rail');
  railApply();
  return out;
""")
check("every sidebar name is on one line", not side["wrapped"] and len(side["rows"]) >= 6, side)
check("the longest section name, bold beside a count of 100, fits and nearly reaches it",
      side["fit"]["bold"] and side["fit"]["whole"] and side["fit"]["size"] >= 13
      and side["fit"]["room"] - side["fit"]["text"] < 12, side["fit"])
check("a large title, then theme, help and collapse in one row under it",
      side["titleSize"] >= 28 and side["footGone"] and len(side["btns"]) == 3
      and all(b["below"] and b["top"] == side["btns"][0]["top"] for b in side["btns"])
      and [b["left"] for b in side["btns"]] == sorted(b["left"] for b in side["btns"])
      and side["btns"][0]["what"].startswith("Theme: ") and side["btns"][1]["what"] == "Help"
      and "sidebar" in side["btns"][2]["what"], side["btns"])
THEME_ORDER = ["light", "dark", "system"]
THEME_ICON = {"light": "sun", "dark": "moon", "system": "monitor"}
cyc = side["cycle"]
check("the round theme button moves round light, dark and system and says which",
      len(cyc) == 3 and all(
          THEME_ORDER[(THEME_ORDER.index(cyc[i - 1]["mode"]) + 1) % 3] == c["mode"] for i, c in enumerate(cyc) if i)
      and all(c["label"] == c["title"] == "Theme: " + c["mode"] and c["shown"] == [THEME_ICON[c["mode"]]]
              and c["theme"] == (side["system"] if c["mode"] == "system" else c["mode"])
              and c["stored"] == ("" if c["mode"] == "system" else c["mode"]) and c["round"] for c in cyc), cyc)
check("the CV languages start with their own name, English plain",
      "English" in side["langs"] and "Nederlands (Dutch)" in side["langs"] and "Deutsch (German)" in side["langs"], side)

# ---- 36. rows move by the grip, lists keep their own rows, own fields are named in place ----
# A drag is pressed, moved and let go on the grip, the way a mouse does it. A language dropped on
# the skills goes back where it was and says so. An own field is added at the foot of the
# Personal details box, named by pressing its name, and prints its value alone.
moves = run(OPEN + """
  const pe = (type, x, y, el) => (el || document).dispatchEvent(new PointerEvent(type,
    {bubbles: true, cancelable: true, clientX: x, clientY: y, button: 0, pointerId: 1}));
  const ids = (t) => [...document.querySelectorAll(`.group .sortable[data-table="${t}"] > .record`)].map((r) => r.dataset.id);
  const row = (t, i) => document.querySelectorAll(`.group .sortable[data-table="${t}"] > .record`)[i];
  await open('skills');
  document.querySelector('.editor').scrollTop = 0;
  const out = {};
  // drag the first skill below the third
  let start = ids('skills');
  let g = row('skills', 0).querySelector('.grip').getBoundingClientRect();
  let to = row('skills', 2).getBoundingClientRect();
  pe('pointerdown', g.x + 4, g.y + 4, row('skills', 0).querySelector('.grip'));
  pe('pointermove', g.x + 4, to.bottom - 3);
  pe('pointerup', g.x + 4, to.bottom - 3);
  await wait(400);
  out.dragged = ids('skills').join(',') === [start[1], start[2], start[0], ...start.slice(3)].join(',');
  out.stored = JSON.parse(resumeDump()).tables.skills.sort((a, b) => a.pos - b.pos).map((s) => s.id).join(',') === ids('skills').join(',');
  // Up on the grip moves it back one place and keeps the focus on the grip
  const grip = row('skills', 2).querySelector('.grip');
  grip.focus();
  grip.dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowUp', bubbles: true, cancelable: true}));
  await wait(300);
  out.keyed = ids('skills')[1] === start[0] && document.activeElement.classList.contains('grip');
  // a language dropped on the skills goes back, with a line that says why
  start = ids('languages');
  const skillsBefore = ids('skills').join(',');
  const lg = row('languages', 0).querySelector('.grip');
  g = lg.getBoundingClientRect();
  to = row('skills', 1).getBoundingClientRect();
  pe('pointerdown', g.x + 4, g.y + 4, lg);
  pe('pointermove', g.x + 4, to.top + 8);
  out.marked = document.querySelector('.group[data-table="skills"]').classList.contains('nope');
  pe('pointerup', g.x + 4, to.top + 8);
  await wait(300);
  out.back = ids('languages').join(',') === start.join(',') && ids('skills').join(',') === skillsBefore;
  out.message = document.querySelector('.group[data-table="languages"] .nopemsg').textContent;
  // an own field: added at the foot of the box, named, then filled in
  await open('profile');
  document.querySelector('.pcard .addfield').click();
  await wait(200);
  out.naming = document.activeElement.classList.contains('lblin');
  document.activeElement.value = 'Check Field';
  document.activeElement.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true, cancelable: true}));
  await wait(200);
  out.toValue = document.activeElement.classList.contains('ownvalue');
  await type(document.activeElement, 'Check Value');
  const own = JSON.parse(resumeDump()).tables.extra_lines.find((r) => r.label === 'Check Field') || {};
  out.own = [own.label, own.value];
  // renamed by pressing its name
  const fw = [...document.querySelectorAll('.ownlist > .fw.own')].find((f) => f.dataset.label === 'Check Field');
  fw.querySelector('.lblbtn').click();
  await wait(100);
  document.activeElement.value = 'Check Renamed';
  document.activeElement.blur();
  await wait(300);
  out.renamed = (JSON.parse(resumeDump()).tables.extra_lines.find((r) => r.id === own.id) || {}).label;
  out.linkFree = !document.querySelector('.ownlist a');
  // own fields move by their grip too: a second one goes up a place with the key, then the
  // first is dragged past the last
  document.querySelector('.pcard .addfield').click();
  await wait(200);
  document.activeElement.value = 'Check Second';
  document.activeElement.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true, cancelable: true}));
  await wait(200);
  await type(document.activeElement, 'Second Value');
  const ownIds = () => [...document.querySelectorAll('.ownlist > .fw.own')].map((f) => f.dataset.id);
  const storedOwn = () => JSON.parse(resumeDump()).tables.extra_lines
    .sort((a, b) => a.pos - b.pos || a.id - b.id).map((r) => r.id).join(',');
  let was = ownIds();
  const lastGrip = document.querySelector('.ownlist > .fw.own:last-child .grip');
  lastGrip.focus();
  lastGrip.dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowUp', bubbles: true, cancelable: true}));
  await wait(300);
  out.ownKeyed = was.length >= 2 && ownIds()[was.length - 2] === was[was.length - 1]
    && storedOwn() === ownIds().join(',') && document.activeElement === lastGrip;
  was = ownIds();
  const firstGrip = document.querySelector('.ownlist > .fw.own .grip');
  g = firstGrip.getBoundingClientRect();
  to = document.querySelector('.ownlist > .fw.own:last-child').getBoundingClientRect();
  pe('pointerdown', g.x + 4, g.y + 4, firstGrip);
  pe('pointermove', to.right - 4, to.bottom - 2);
  pe('pointerup', to.right - 4, to.bottom - 2);
  await wait(400);
  out.ownDragged = ownIds()[was.length - 1] === was[0] && storedOwn() === ownIds().join(',');
  return out;
""", wait_ready=False)
check("a row moves by dragging its grip and with Up on the grip",
      moves["dragged"] and moves["stored"] and moves["keyed"], moves)
check("a language dropped on the skills goes back and says why",
      moves["marked"] and moves["back"] and "cannot go into skills" in moves["message"], moves)
check("an own field is added, named in place and filled in",
      moves["naming"] and moves["toValue"] and moves["own"] == ["Check Field", "Check Value"]
      and moves["renamed"] == "Check Renamed" and moves["linkFree"], moves)
check("own fields move by their grip, with the keys and by dragging",
      moves["ownKeyed"] and moves["ownDragged"], moves)

# ---- 37. the form above the list is an area of its own, and the editor reads at 16px ---------
# Measured at the narrowest editor, the 27rem it never goes below: no text under 12px, nothing
# that should stay on one line wraps, and a date line keeps whole month names.
area = run(OPEN + """
  await open('experiences');
  const pane = document.querySelector('.editpane');
  const cs = getComputedStyle(pane), ed = document.querySelector('.editor');
  const px = (el) => el ? parseFloat(getComputedStyle(el).fontSize) : 0;
  const entry = openEntry();
  const out = {heading: pane.querySelector('.editing').textContent.replace(/\\s+/g, ' ').trim(),
    name: (document.querySelector('.record.sel .what') || {}).textContent,
    top: parseFloat(cs.borderTopWidth), own: cs.backgroundColor !== getComputedStyle(ed).backgroundColor,
    above: pane.getBoundingClientRect().bottom <= document.querySelector('.editor .group').getBoundingClientRect().top,
    title: px(document.querySelector('.record .what')), meta: px(document.querySelector('.record .l2')),
    label: px(entry.querySelector('.f > span')), input: px(entry.querySelector('input[type=text], textarea'))};
  // the narrowest editor next: the sidebar open on a small window
  localStorage.setItem('offgridresume.rail', 'open');
  railApply();
  return out;
""")
send("Emulation.setDeviceMetricsOverride", width=1024, height=768, deviceScaleFactor=1, mobile=False)
area.update(run(OPEN + """
  await wait(500);
  const ed = document.querySelector('.editor');
  const px = (el) => el ? parseFloat(getComputedStyle(el).fontSize) : 0;
  const out = {width: Math.round(ed.getBoundingClientRect().width)};
  const small = [];
  for (const key of ['experiences', 'education', 'activities', 'skills', 'profile']) {
    await open(key);
    const ed = document.querySelector('.editor'); // a new one each time a section opens
    for (const el of ed.querySelectorAll('*')) {
      if (!el.offsetParent || ![...el.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim())) continue;
      if (px(el) < 12) small.push(key + ' ' + el.className + ' ' + px(el));
    }
    for (const el of ed.querySelectorAll('.record .what, .f > span:not(.monthyear), .lblrow label')) {
      if (el.offsetParent && el.getBoundingClientRect().height > parseFloat(getComputedStyle(el).lineHeight) * 1.3) small.push(key + ' wraps: ' + el.textContent.trim());
    }
    for (const sel of ed.querySelectorAll('.editpane > .entry:not([hidden]) .dateline select')) {
      // a current entry hides its end date, which has no width to cut
      if (sel.offsetParent && (sel.scrollWidth > sel.clientWidth + 1 || sel.clientWidth < 70)) small.push(key + ' month cut ' + sel.clientWidth);
    }
  }
  out.bad = small;
  localStorage.removeItem('offgridresume.rail');
  railApply();
  return out;
""", wait_ready=False))
send("Emulation.setDeviceMetricsOverride", width=1920, height=1080, deviceScaleFactor=1, mobile=False)
check("the form sits above the list on its own surface headed Editing: and the entry",
      area["heading"] == "Editing: " + (area["name"] or "").strip() and area["top"] >= 3 and area["own"]
      and area["above"], area)
check("list names 17px, labels 13px, fields 16px",
      area["title"] >= 17 and area["meta"] >= 13 and area["label"] >= 13 and area["input"] >= 16, area)
check("at the narrowest editor nothing is under 12px, wraps or cuts a month", area["width"] <= 440 and not area["bad"], area)

# ---- 38. a download points down into its tray, and the heading of the versions -------------
icons = run(OPEN + """
  const arrow = (b) => { const d = [...b.querySelectorAll('svg path')].map((p) => p.getAttribute('d')).join(' ');
    return d.includes('M12 3v12') ? 'down' : d.includes('M12 15V3') ? 'up' : ''; };
  const all = (sel) => [...document.querySelectorAll(sel)];
  return {down: all('button[onclick^="pdfOpen"], button[onclick^="exportDoc"], #pdfbox button[type="submit"]').map(arrow),
          up: all('button[onclick*="importfile"]').map(arrow)};
""", wait_ready=False)
heading = run(OPEN + """
  const head = document.querySelector('.vaulthead');
  const save = head.querySelector('button[aria-label="Save as a version"]');
  const out = {title: head.querySelector('h2').firstChild.textContent.trim(), saveTitle: save && save.title,
    oneLine: save && Math.abs(save.getBoundingClientRect().top - head.querySelector('h2').getBoundingClientRect().top) < 12,
    icon: save && !!save.querySelector('svg') && save.textContent.trim() === ''};
  const dl = head.querySelector('button[onclick^="pdfOpen"]');
  out.download = dl && [dl.title, dl.getAttribute('aria-label'), dl.textContent.trim(),
    Math.abs(dl.getBoundingClientRect().top - save.getBoundingClientRect().top) < 2,
    dl.getBoundingClientRect().left > save.getBoundingClientRect().left];
  out.noTopButton = !document.querySelector('.vaultsave') && ![...document.querySelectorAll('.vault button')]
    .some((b) => /Download PDF/.test(b.textContent));
  save.click();
  await wait(200);
  out.opens = document.getElementById('saver').open;
  dlgClose('saver');
  return out;
""", wait_ready=False)
check("the heading reads Versions, with a save icon button on its line",
      heading["title"] == "Versions" and heading["saveTitle"] == "Save as a version" and heading["oneLine"]
      and heading["icon"] and heading["opens"], heading)
check("beside the save, a download of what is on screen, and no Download PDF button above the Look",
      heading["download"] == ["Download PDF of what is on screen"] * 2 + ["", True, True] and heading["noTopButton"], heading)
check("every download points down into its tray, the import points up",
      len(icons["down"]) >= 4 and set(icons["down"]) == {"down"} and icons["up"] == ["up"], icons)

# ---- 39. issue 98: a typed name is saved as it is typed ----------------------------------------
# The name of an own field and the name of a version card are stored by the keys alone, with no
# Enter and no leaving the box, so a reload or a closed tab loses nothing.
named_live = run(CLOSED + """
  const inp = (el, text) => { el.value = text; el.dispatchEvent(new Event('input', {bubbles: true})); };
  const key = (box, k) => box.dispatchEvent(new KeyboardEvent('keydown', {key: k, bubbles: true, cancelable: true}));
  const out = {};
  await open('profile');
  document.querySelector('.pcard .addfield').click();
  await wait(200);
  inp(document.activeElement, 'Typed Field');
  await wait(1200);
  const own = () => JSON.parse(resumeDump()).tables.extra_lines.find((r) => r.label === 'Typed Field');
  out.ownStored = !!own() && (await idbGet()).includes('Typed Field');
  const id = (own() || {}).id;
  key(document.activeElement, 'Enter');
  await wait(200);
  const fw = document.querySelector(`.ownlist > .fw.own[data-id="${id}"]`);
  fw.querySelector('.lblbtn').click();
  await wait(150);
  inp(document.activeElement, 'Typed Field Two');
  await wait(400);
  out.ownRenamed = (JSON.parse(resumeDump()).tables.extra_lines.find((r) => r.id === id) || {}).label;
  key(document.activeElement, 'Escape');
  await wait(300);
  out.ownEscaped = (JSON.parse(resumeDump()).tables.extra_lines.find((r) => r.id === id) || {}).label;
  // the version card
  await open('skills');
  const rid = await saveVersion('Check Live');
  const card = () => document.querySelector(`.vaultitem[data-id="${rid}"]`);
  const stored = () => JSON.parse(resumeDump()).resumes.find((r) => r.id === rid);
  card().querySelector('button.vname').click();
  await wait(150);
  let box = card().querySelector('input.vedit');
  inp(box, 'Check Live Two');
  await wait(300);
  out.verName = [stored().job_title, !!card().querySelector('input.vedit')];
  inp(box, '');
  await wait(300);
  out.verEmpty = [stored().job_title, !card().querySelector('.vaulterr')];
  inp(box, 'Check Live Three');
  await wait(300);
  out.verThree = stored().job_title;
  key(box, 'Escape');
  await wait(300);
  out.verEscaped = [stored().job_title, card().querySelector('button.vname').textContent.trim()];
  card().querySelector('button.vdesc').click();
  await wait(150);
  box = card().querySelector('textarea.vedit');
  inp(box, 'Typed description');
  await wait(300);
  out.verDesc = stored().description;
  return out;
""", wait_ready=False)
check("an own field's name is stored as it is typed, and Escape puts the old name back",
      named_live["ownStored"] and named_live["ownRenamed"] == "Typed Field Two"
      and named_live["ownEscaped"] == "Typed Field", named_live)
check("a version's name and description are stored as they are typed",
      named_live["verName"] == ["Check Live Two", True] and named_live["verEmpty"] == ["Check Live Two", True]
      and named_live["verThree"] == "Check Live Three" and named_live["verEscaped"] == ["Check Live"] * 2 and named_live["verDesc"] == "Typed description",
      named_live)

# ---- 40. issue 101: emptying a bullet point asks to delete it --------------------------------
emptied = run(OPEN + """
  await open('experiences');
  const jobs = [...document.querySelectorAll('.sortable[data-table="experiences"] > .record')];
  for (const j of jobs) {
    j.click();
    await wait(200);
    if (document.querySelector('.editpane > .entry:not([hidden]) textarea.bulletbody')) break;
  }
  const count = () => JSON.parse(resumeDump()).tables.bullets.length;
  const box = () => document.querySelector('.editpane > .entry:not([hidden]) textarea.bulletbody');
  const emptyIt = async () => {
    const b = box();
    b.focus();
    b.value = '';
    b.dispatchEvent(new Event('input', {bubbles: true}));
    b.dispatchEvent(new Event('change', {bubbles: true}));
    await wait(300);
    return b;
  };
  const out = {before: count()};
  const text = box().value;
  const id = box().closest('.record').dataset.id;
  await emptyIt();
  const dlg = document.getElementById('delbox');
  out.asked = dlg.open && document.getElementById('delwhat').textContent === text.trim();
  out.keptWhileAsking = count() === out.before;
  dlgClose('delbox');
  await wait(300);
  out.restored = box().value === text && count() === out.before;
  await emptyIt();
  document.getElementById('delform').requestSubmit();
  await wait(900);
  out.deleted = count() === out.before - 1
    && !document.querySelector(`.bulletblock .record[data-id="${id}"]`);
  return out;
""", wait_ready=False)
check("emptying a bullet point asks first, cancel puts the text back, confirm deletes it",
      emptied["asked"] and emptied["keptWhileAsking"] and emptied["restored"] and emptied["deleted"], emptied)

# ---- 41. issue 108: only one profile text is shown ---------------------------------------------
# Showing a profile text hides the others, on screen and in the stored document, and the
# screen has no button to show them all.
one_text = run(CLOSED + """
  await open('descriptions');
  const eyes = () => [...document.querySelectorAll('.sortable[data-table="descriptions"] > .record button.eye')];
  const shown = () => eyes().map((e) => e.getAttribute('aria-pressed') === 'true');
  const stored = () => JSON.parse(resumeDump()).tables.descriptions.filter((r) => r.archived !== '1').map((r) => r.id);
  const out = {rows: eyes().length, start: shown().filter(Boolean).length, startStored: stored().length};
  if (eyes().length < 2) return out;
  const was = shown().indexOf(true);
  const target = was === 0 ? 1 : 0;
  eyes()[target].click();
  await wait(500);
  out.after = shown().map((on, i) => (on ? i : -1)).filter((i) => i >= 0);
  out.target = target;
  out.afterStored = stored();
  out.tickAll = !!document.querySelector('form.tickallform[action="/entries/descriptions/visible-all"]');
  eyes()[target].click();
  await wait(500);
  out.none = [shown().filter(Boolean).length, stored().length];
  return out;
""", wait_ready=False)
check("showing a profile text hides the others, and nothing offers to show them all",
      one_text["rows"] >= 2 and one_text["start"] == 1 and one_text["startStored"] == 1
      and one_text["after"] == [one_text["target"]] and len(one_text["afterStored"]) == 1
      and not one_text["tickAll"] and one_text["none"] == [0, 0], one_text)

# ---- 41b. the headline is typed in each profile text, above its text, and not in Personal details ----
# Two texts get their own headline, the boxes sit between the label and the text, the stored
# document keeps each with its text and none in the profile, and a reload still has them.
head = run(OPEN + """
  const out = {};
  await open('profile');
  out.inDetails = !!document.querySelector('[name="headline"]') || !!document.querySelector('.fw[data-field="headline"]');
  await open('descriptions');
  const names = () => [...document.querySelectorAll('.sortable[data-table="descriptions"] > .record .what')];
  out.rows = names().length;
  if (out.rows < 2) return out;
  const typed = ['Headline One', 'Headline Two'];
  out.boxes = [];
  for (let i = 0; i < 2; i++) {
    names()[i].click();
    await wait(300);
    const form = openEntry().querySelector('form.entryform');
    const label = form.querySelector('[name="label"]'), box = form.querySelector('[name="headline"]'),
          body = form.querySelector('[name="body"]');
    out.boxes.push(!!box && !!(label.compareDocumentPosition(box) & Node.DOCUMENT_POSITION_FOLLOWING)
                   && !!(box.compareDocumentPosition(body) & Node.DOCUMENT_POSITION_FOLLOWING));
    await type(box, typed[i]);
    await wait(400);
  }
  await save();
  const doc = JSON.parse(resumeDump());
  out.stored = doc.tables.descriptions.slice(0, 2).map((r) => r.headline);
  out.profileKey = 'headline' in doc.profile;
  return out;
""", wait_ready=False)
check("a headline typed in a profile text is stored with it, not in Personal details",
      head["rows"] >= 2 and not head["inDetails"] and head["boxes"] == [True, True]
      and head["stored"] == ["Headline One", "Headline Two"] and not head["profileKey"], head)
goto(BASE + "/?tab=descriptions")
again = run(OPEN + """
  const doc = JSON.parse(resumeDump());
  return doc.tables.descriptions.slice(0, 2).map((r) => r.headline);
""")
check("the headlines of the profile texts survive a reload", again == ["Headline One", "Headline Two"], again)

# ---- 42. issue 116: the words of an emptied profile text and of deleting a job --------------------
words = run(OPEN + """
  const out = {};
  await open('experiences');
  document.querySelector('.sortable[data-table="experiences"] > .record [data-del]').click();
  await wait(200);
  const kids = document.getElementById('delkids');
  out.jobAsks = document.getElementById('delbox').open && !kids.hidden && /bullet points/.test(kids.textContent);
  dlgClose('delbox');
  await open('skills');
  document.querySelector('.sortable[data-table="skills"] > .record [data-del]').click();
  await wait(200);
  out.skillAsks = document.getElementById('delbox').open && kids.hidden;
  dlgClose('delbox');
  await open('descriptions');
  const text = document.querySelector('.editpane > .entry:not([hidden]) textarea[name="body"]');
  text.value = '';
  text.dispatchEvent(new Event('input', {bubbles: true}));
  text.dispatchEvent(new Event('change', {bubbles: true}));
  await wait(400);
  out.message = (document.querySelector('.editpane > .entry:not([hidden]) .formerror') || {}).textContent || '';
  return out;
""", wait_ready=False)
check("deleting a job says its bullet points go too, deleting a skill does not",
      words["jobAsks"] and words["skillAsks"], words)
check("an emptied profile text is refused in words about a profile text",
      "profile text" in words["message"] and "bullet" not in words["message"], words)
# ---- 43. a save the browser refuses is said in a banner until a save goes through ----------
# The store refuses a write the way a full disk does. The banner has to appear, stay through a
# repaint, offer the export, and go once a write is stored again.
refusedsave = run(WAIT + """
  const real = IDBObjectStore.prototype.put;
  IDBObjectStore.prototype.put = function () { throw new DOMException('full', 'QuotaExceededError'); };
  resumePost('/entries/skills', new URLSearchParams({name: 'Typed While Full'}).toString());
  await save();
  const line = () => document.getElementById('banner-notsaved');
  const out = {shown: !!line(), words: line() ? line().textContent : '',
               buttons: line() ? [...line().querySelectorAll('button')].map((b) => b.textContent) : []};
  show(route());
  await wait(300);
  out.afterPaint = !!line();
  IDBObjectStore.prototype.put = real;
  await save();
  out.gone = !line();
  out.stored = (await idbGet()).includes('Typed While Full');
  return out;
""", wait_ready=False)
check("a refused save shows a banner with Export a copy",
      refusedsave["shown"] and "Not saved: your browser refused to store this" in refusedsave["words"]
      and refusedsave["buttons"] == ["Export a copy"] and refusedsave["afterPaint"], refusedsave)
check("the banner goes once a save is stored again",
      refusedsave["gone"] and refusedsave["stored"], refusedsave)

# ---- 44. a stored document that cannot be read is kept, and the tab only shows --------------
# A number where the name should be text makes the stored document unreadable. Starting empty
# over it would let the first key press write over the only copy.
broken_text = run("""
  const doc = JSON.parse(resumeDump());
  doc.profile.full_name = 12345;
  doc.tables.skills = [{id: '1', name: 'Welding', pos: '0', archived: '0'}];
  const text = JSON.stringify(doc);
  await idbPut(text);
  return text;
""", wait_ready=False)
goto(BASE + "/?tab=profile")
broken = run(WAIT + """
  for (let i = 0; i < 200 && !document.querySelector('.grid4'); i++) await wait(50);
  await wait(500);
  const raw = %s;
  const f = document.querySelector('[name=full_name]');
  const out = {banner: document.getElementById('banner-broken')?.textContent || '', readOnly: f.readOnly};
  // a key press, a change and a write all go nowhere
  f.value = 'Typed Over It';
  f.dispatchEvent(new Event('input', {bubbles: true}));
  f.dispatchEvent(new Event('change', {bubbles: true}));
  out.refused = !resumePost('/entries/skills', new URLSearchParams({name: 'X'}).toString()).ok;
  await save();
  await wait(300);
  out.kept = (await idbGet()) === raw;
  const got = [];
  const real = window.saveFile;
  window.saveFile = (text, name) => got.push({text, name});
  exportDoc();
  window.saveFile = real;
  out.download = got.length === 1 && got[0].text === raw ? got[0].name : got.length;
  // Start fresh, chosen on purpose, is what ends it
  openFresh();
  out.warned = !document.getElementById('freshwarn').hidden;
  await doStartFresh();
  await wait(300);
  out.after = {banner: !!document.getElementById('banner-broken'),
               readOnly: document.querySelector('[name=full_name]').readOnly,
               stored: JSON.parse(await idbGet()).profile.full_name};
  return out;
""" % json.dumps(broken_text), wait_ready=False)
check("an unreadable stored document is kept and the tab only shows",
      "could not be read" in broken["banner"] and broken["readOnly"] and broken["refused"]
      and broken["kept"], broken)
check("the unreadable document is offered as a download, as stored",
      broken["download"] == "offgridresume-stored.json", broken)
check("Start fresh, chosen on purpose, ends it",
      broken["warned"] and not broken["after"]["banner"] and not broken["after"]["readOnly"]
      and broken["after"]["stored"] == "", broken)

# ---- 45. a second tab only shows, and takes over once the first has closed ------------------
# Two frames of the program on one page share the store and the lock as two tabs do, and a
# frame can be closed from the page. The page itself is not the program, so it holds no lock.
goto(BASE + "/no-such-page")
tabs = run(WAIT + """
  const open = (name) => new Promise((ok) => {
    const f = document.createElement('iframe');
    f.name = name;
    f.style.width = '1400px';
    f.style.height = '800px';
    f.src = %s;
    document.body.append(f);
    const t0 = Date.now();
    const poll = setInterval(() => {
      const w = f.contentWindow;
      const up = w && typeof w.resumeDump === 'function' && w.document.querySelector('.grid4');
      if (up || Date.now() - t0 > 30000) { clearInterval(poll); setTimeout(() => ok(f), 900); }
    }, 100);
  });
  const fa = await open('a');
  const A = fa.contentWindow;
  A.resumePost('/profile', new URLSearchParams({full_name: 'Typed In A'}).toString());
  await A.save();
  const fb = await open('b');
  const B = fb.contentWindow;
  const line = () => B.document.getElementById('banner-locked');
  const field = B.document.querySelector('[name=full_name]');
  const out = {banner: line() ? line().textContent : '', readOnly: field.readOnly, sees: field.value,
               exportOff: !!B.document.getElementById('exportbtn')?.disabled,
               importOff: !!B.document.getElementById('importbtn')?.disabled,
               freshOff: !!B.document.getElementById('startfresh')?.disabled};
  // a write in B goes nowhere, and A's work stays stored
  out.refused = !B.resumePost('/entries/skills', new URLSearchParams({name: 'Skill Typed In B'}).toString()).ok;
  await B.save();
  A.resumePost('/profile', new URLSearchParams({full_name: 'Typed In A', city: 'City In A'}).toString());
  await A.save();
  await wait(300);
  const doc = JSON.parse(await B.idbGet());
  out.stored = {name: doc.profile.full_name, city: doc.profile.city,
                skillFromB: JSON.stringify(doc.tables.skills).includes('Skill Typed In B')};
  // Edit here while A is open says so; once A is closed it takes over with A's last save
  const press = () => line()?.querySelector('button')?.click();
  press();
  await wait(400);
  out.still = line() ? line().textContent : '';
  fa.remove();
  await wait(600);
  press();
  await wait(900);
  const g = B.document.querySelector('[name=full_name]');
  out.after = {banner: !!line(), readOnly: g.readOnly, city: B.document.querySelector('[name=city]').value};
  out.after.writes = B.resumePost('/entries/skills', new URLSearchParams({name: 'Skill Typed In B'}).toString()).ok;
  await B.save();
  out.after.stored = (await B.idbGet()).includes('Skill Typed In B');
  fb.remove();
  return out;
""" % json.dumps(BASE + "/?tab=profile"), wait_ready=False)
check("a second tab says another tab is open and only shows",
      "open in another tab" in tabs["banner"] and tabs["readOnly"] and tabs["sees"] == "Typed In A"
      and tabs["exportOff"] and tabs["importOff"] and tabs["freshOff"], tabs)
check("a write in the second tab is refused and the first tab's work stays stored",
      tabs["refused"] and tabs["stored"] == {"name": "Typed In A", "city": "City In A",
                                             "skillFromB": False}, tabs)
check("Edit here waits for the other tab, then takes over with its last save",
      "still open" in tabs["still"] and not tabs["after"]["banner"] and not tabs["after"]["readOnly"]
      and tabs["after"]["city"] == "City In A" and tabs["after"]["writes"]
      and tabs["after"]["stored"], tabs)

# ---- 46. a double press shows the example once, and Your data never acts on it --------------
# The break-it steps: a quick second press while the example is still loading, then Export,
# Import and Start fresh while it shows, the way an old inline handler would call them.
goto(BASE + "/?tab=skills")
twice = run(WAIT + """
  if (view === 'example') { await toggleExample(); await wait(600); }
  // the checks before filled the store from the example, so it is given a name of its own
  resumePost('/profile', new URLSearchParams({full_name: 'Mine Not The Example'}).toString());
  resumePost('/entries/skills', new URLSearchParams({name: 'Mine Under The Example'}).toString());
  await save();
  const mine = resumeDump(), storedBefore = await idbGet();
  const got = [];
  const real = window.saveFile;
  window.saveFile = (text, name) => got.push(name);
  const btn = document.getElementById('examplebtn');
  btn.click();
  btn.click();
  await wait(1500);
  const out = {afterTwo: view, shows: JSON.parse(resumeDump()).profile.full_name !== JSON.parse(mine).profile.full_name};
  exportDoc();
  const dt = new DataTransfer();
  dt.items.add(new File([storedBefore], 'mine.json'));
  importDoc({files: dt.files, value: 'x'});
  await wait(600);
  openFresh();
  out.freshOpens = document.getElementById('freshbox').open;
  if (out.freshOpens) dlgClose('freshbox');
  await doStartFresh();
  await wait(300);
  window.saveFile = real;
  out.downloads = got;
  out.stillExample = view === 'example' && out.shows && JSON.parse(resumeDump()).profile.full_name !== '';
  out.storedSame = (await idbGet()) === storedBefore;
  await toggleExample();
  await wait(600);
  out.back = resumeDump() === mine;
  return out;
""", wait_ready=False)
check("a double press shows the example once", twice["afterTwo"] == "example" and twice["shows"], twice)
check("Export, Import and Start fresh do nothing while the example shows",
      twice["downloads"] == [] and not twice["freshOpens"] and twice["stillExample"]
      and twice["storedSame"] and twice["back"], twice)

# ---- 47. a resume an earlier version set aside behind the example is put back once ---------
# Earlier versions wrote the example into the store and kept your own under 'stash' while
# 'previewing' was '1'. Such a browser gets its own resume back, and the example it had open is
# offered as a download. A stash with the flag off is put back only when the store holds the
# example; otherwise the store holds newer work of your own and stays.
old_mine = run(WAIT + """
  if (view === 'example') { await toggleExample(); await wait(600); }
  // a name that is not the example's, as any real resume has
  resumePost('/profile', new URLSearchParams({full_name: 'Mine Not The Example'}).toString());
  await save();
  const mine = resumeDump();
  const ex = await fetch('demo.json', {cache: 'no-cache'}).then((r) => r.text());
  await idbWrite({document: ex, stash: mine, previewing: '1'});
  return mine;
""", wait_ready=False)
LOADED = WAIT + """
  for (let i = 0; i < 200 && !document.querySelector('.grid4'); i++) await wait(50);
  await wait(600);
"""
goto(BASE + "/?tab=skills")
put = run(LOADED + """
  const mine = %s;
  const got = [];
  window.saveFile = (text, name) => got.push(name);
  const line = document.getElementById('banner-putback');
  line?.querySelector('button')?.click();
  return {stored: (await idbGet()) === mine, shown: resumeDump() === mine, example: view === 'example',
          stash: await idbGet('stash'), flag: await idbGet('previewing'),
          banner: line ? line.textContent : '', download: got};
""" % json.dumps(old_mine), wait_ready=False)
check("an earlier version's stash is put back and the store keeps no flag",
      put["stored"] and put["shown"] and not put["example"] and put["stash"] == "" and put["flag"] == "", put)
check("the example it had open is offered as a download",
      "Your own resume is back" in put["banner"] and put["download"] == ["offgridresume-example.json"], put)
run("""
  const ex = await fetch('demo.json', {cache: 'no-cache'}).then((r) => r.text());
  await idbWrite({document: ex, stash: %s, previewing: ''});
  return true;
""" % json.dumps(old_mine), wait_ready=False)
goto(BASE + "/?tab=skills")
half = run(LOADED + "return (await idbGet()) === %s;" % json.dumps(old_mine), wait_ready=False)
check("a stash left by a switch closed half way is put back", half, half)
newer = run(WAIT + """
  resumePost('/entries/skills', new URLSearchParams({name: 'Newer Than The Stash'}).toString());
  await save();
  await idbSet('stash', %s);
  return resumeDump();
""" % json.dumps(old_mine), wait_ready=False)
goto(BASE + "/?tab=skills")
kept = run(LOADED + """
  return {document: (await idbGet()) === %s, stash: (await idbGet('stash')) === %s};
""" % (json.dumps(newer), json.dumps(old_mine)), wait_ready=False)
check("newer work of your own is kept over an older stash", kept["document"] and kept["stash"], kept)

# ---- 48. an import asks first and downloads a copy of what it replaces ----------------------
# The break-it file: a valid export that holds nothing, which used to wipe everything at once.
goto(BASE + "/?tab=skills")
asked = run(LOADED + """
  resumePost('/entries/skills', new URLSearchParams({name: 'Before The Import'}).toString());
  await save();
  const mine = resumeDump(), storedBefore = await idbGet();
  const got = [];
  const real = window.saveFile;
  window.saveFile = (text, name) => got.push({text, name});
  const pick = async (text) => {
    const dt = new DataTransfer();
    dt.items.add(new File([text], 'offgridresume.json'));
    importDoc({files: dt.files, value: 'x'});
    await wait(600);
  };
  const box = () => document.getElementById('importbox');
  await pick('{"format":4,"tables":{}}');
  const out = {asks: !!box()?.open, what: document.getElementById('importwhat')?.textContent || '',
               untouched: resumeDump() === mine && (await idbGet()) === storedBefore, early: got.length};
  dlgClose('importbox');
  await wait(200);
  out.cancelKeeps = resumeDump() === mine && (await idbGet()) === storedBefore;
  await pick('{"format":4,"tables":{}}');
  document.getElementById('importgo')?.click();
  await wait(900);
  out.backup = got.length === 1 && got[0].text === mine ? got[0].name : got.length;
  out.replaced = JSON.parse(await idbGet()).tables.skills.length === 0;
  // an empty browser has nothing to lose, so the file it is given is read in without a question
  await pick(mine);
  out.emptyAsks = !!box()?.open;
  out.back = resumeDump() === mine;
  window.saveFile = real;
  return out;
""", wait_ready=False)
check("an import asks first and says what it replaces, and what is not exported",
      asked["asks"] and "Here now:" in asked["what"] and "In the file: no name: 0 entries, 0 versions" in asked["what"]
      and "not in your last export" in asked["what"]
      and asked["untouched"] and asked["early"] == 0 and asked["cancelKeeps"], asked)
check("the import downloads a copy of what it replaces before it runs",
      asked["backup"] == "offgridresume.json" and asked["replaced"], asked)
check("an empty browser imports without a question", not asked["emptyAsks"] and asked["back"], asked)

# ---- 49. the word that something changed since the last export survives a reload ------------
# Start fresh, Import and leaving the page read it, so it lives in the store, not in the tab.
goto(BASE + "/?tab=skills")
run(LOADED + """
  resumePost('/entries/skills', new URLSearchParams({name: 'Not Exported Yet'}).toString());
  await save();
  return true;
""", wait_ready=False)
goto(BASE + "/?tab=skills")
unexported = run(LOADED + """
  const out = {changed};
  openFresh();
  out.warns = !document.getElementById('freshwarn').hidden && !document.getElementById('freshexport').hidden;
  dlgClose('freshbox');
  const real = window.saveFile;
  window.saveFile = () => {};
  await exportDoc();
  window.saveFile = real;
  // a download counts as an export once the user says the file saved
  document.querySelector('#banner-saved button')?.click();
  await wait(400);
  return out;
""", wait_ready=False)
goto(BASE + "/?tab=skills")
exported = run(LOADED + """
  openFresh();
  const out = {changed, warns: !document.getElementById('freshwarn').hidden};
  dlgClose('freshbox');
  return out;
""", wait_ready=False)
check("after a reload Start fresh still warns about unexported work",
      unexported["changed"] is True and unexported["warns"], unexported)
check("after an export and a reload it does not", exported == {"changed": False, "warns": False}, exported)

# ---- 50. a broken picture is left out, a null row refused, a failure inside stopped there ---
# A PNG where the JPEG belongs, as an edited export can hold, stopped every render, and the
# stored document stopped it again at every start. A null row in a file stopped the program.
goto(BASE + "/?tab=profile")
damaged = run(LOADED + """
  const tryit = (f) => { try { return f(); } catch (e) { return 'threw ' + e; } };
  const pick = async (text) => {
    const dt = new DataTransfer();
    dt.items.add(new File([text], 'offgridresume.json'));
    importDoc({files: dt.files, value: 'x'});
    await wait(600);
  };
  const c = document.createElement('canvas');
  c.width = c.height = 32;
  c.getContext('2d').fillRect(0, 0, 16, 16);
  const doc = JSON.parse(resumeDump());
  doc.photo = c.toDataURL('image/png').split(',')[1];
  doc.profile.full_name = 'Has A Broken Picture';
  const real = window.saveFile;
  window.saveFile = () => {};
  await pick(JSON.stringify(doc));
  document.getElementById('importgo')?.click();
  await wait(1500);
  window.saveFile = real;
  const now = () => tryit(() => JSON.parse(resumeDump()));
  const out = {note: document.getElementById('banner-note')?.textContent || '',
               name: now().profile?.full_name, photo: now().photo, pdf: tryit(() => !!resumePDF(''))};
  const alerts = [];
  window.alert = (m) => alerts.push(m);
  await pick('{"format":4,"tables":{},"resumes":[null]}');
  out.nullRefused = alerts.length === 1 && now().profile?.full_name === 'Has A Broken Picture';
  out.failed = tryit(() => resumePDF());
  out.failedSaid = document.getElementById('banner-failed')?.textContent || '';
  out.alive = tryit(() => !!resumePDF(''));
  return out;
""", wait_ready=False)
check("a picture that cannot be read is left out with a note, the rest loads",
      "picture in this resume could not be read" in damaged["note"] and damaged["name"] == "Has A Broken Picture"
      and damaged["photo"] == "" and damaged["pdf"] is True, damaged)
check("a file with a null row is refused and nothing changes", damaged["nullRefused"], damaged)
check("a failure inside the Go side is said and the program runs on",
      damaged["failed"] is None and "Something went wrong" in damaged["failedSaid"] and damaged["alive"] is True,
      damaged)

# ---- 51. a version name equal to another's is never stored cut short ---------------------------
# The name is stored as it is typed, so the key before the one that made it equal to another
# version's name had stored the name minus its last letter, and kept it. A name that clashes
# stores nothing and says so, and leaving the box puts back the name it opened with.
goto(BASE + "/?tab=skills")
clash = run(CLOSED + """
  await open('skills');
  await saveVersion('Clash Alpha');
  const rid = await saveVersion('Clash Bravo');
  const card = () => document.querySelector(`.vaultitem[data-id="${rid}"]`);
  const stored = () => JSON.parse(resumeDump()).resumes.find((r) => r.id === rid).job_title;
  card().querySelector('button.vname').click();
  await wait(150);
  const box = card().querySelector('input.vedit');
  const out = {seen: []};
  for (let n = 1; n <= 'Clash Alpha'.length; n++) {
    box.value = 'Clash Alpha'.slice(0, n);
    box.dispatchEvent(new Event('input', {bubbles: true}));
    await wait(80);
    out.seen.push(stored());
  }
  out.said = !!card().querySelector('.vaulterr');
  out.typed = box.value;
  box.blur();
  await wait(400);
  out.after = [stored(), card().querySelector('button.vname').textContent.trim(), !card().querySelector('input.vedit')];
  return out;
""", wait_ready=False)
check("a name that clashes stores nothing and says so",
      clash["said"] and clash["typed"] == "Clash Alpha" and clash["seen"][-1] == "Clash Bravo", clash)
check("leaving the box puts back the name it opened with",
      clash["after"] == ["Clash Bravo", "Clash Bravo", True], clash)

# ---- 52. the browser refuses a 64 megapixel picture, a cut-off picture and a BMP ------------
# The same refusals the Go side makes, made before the decoder is asked to read anything.
photo_say = run(LOADED + """
  const say = async (blob) => { try { await fitPicture(blob); return 'accepted'; } catch (e) { return e.message; } };
  const make = (type) => new Promise((done) => {
    const c = document.createElement('canvas');
    c.width = 300; c.height = 200;
    const g = c.getContext('2d');
    for (let i = 0; i < 400; i++) { g.fillStyle = `rgb(${i * 7 % 256},${i * 13 % 256},${i * 29 % 256})`; g.fillRect(i * 3 % 300, i * 5 % 200, 20, 20); }
    c.toBlob(done, type, 0.95);
  });
  const jpg = await make('image/jpeg'), png = await make('image/png');
  const bytes = (...parts) => new Blob(parts);
  const be = (n) => new Uint8Array([n >>> 24, (n >> 16) & 255, (n >> 8) & 255, n & 255]);
  const head = (w, h) => bytes(new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 13, 0x49, 0x48, 0x44, 0x52]),
    be(w), be(h), new Uint8Array([8, 6, 0, 0, 0, 0, 0, 0, 0]));
  const bmp = new Uint8Array(70);
  bmp.set([0x42, 0x4d, 70, 0, 0, 0, 0, 0, 0, 0, 54, 0, 0, 0, 40, 0, 0, 0, 2, 0, 0, 0, 2, 0, 0, 0, 1, 0, 24, 0]);
  return {
    jpeg: await say(jpg), png: await say(png),
    cutJpeg: await say(jpg.slice(0, jpg.size - 30)),
    cutPng: await say(png.slice(0, png.size - 40)),
    huge: await say(head(15000, 15000)),
    justOver: await say(head(8001, 8000)),
    bmp: await say(new Blob([bmp])),
  };
""", wait_ready=False)
READ = "This picture could not be read."
check("a whole JPEG and PNG are taken", photo_say["jpeg"] == "accepted" and photo_say["png"] == "accepted", photo_say)
check("a cut-off JPEG and PNG say they could not be read",
      photo_say["cutJpeg"] == READ and photo_say["cutPng"] == READ, photo_say)
check("a 225 megapixel header is refused as too large before any decoding, 64 and over too",
      photo_say["huge"] == photo_say["justOver"] == "This picture is too large. Use one under 64 megapixels.", photo_say)
check("a BMP is refused as a format the file filter leaves out",
      photo_say["bmp"] == "This picture format is not supported. Use JPEG, PNG or WebP.", photo_say)

# ---- 53. emptying an own field empties its stored row at once ---------------------------------
goto(BASE + "/?tab=profile")
own_clear = run(CLOSED + """
  const inp = (el, text) => { el.value = text; el.dispatchEvent(new Event('input', {bubbles: true})); };
  await open('profile');
  document.querySelector('.pcard .addfield').click();
  await wait(200);
  inp(document.activeElement, 'Gone Soon');
  await wait(300);
  const id = (JSON.parse(resumeDump()).tables.extra_lines.find((r) => r.label === 'Gone Soon') || {}).id;
  const fw = document.querySelector(`.ownlist > .fw.own[data-id="${id}"]`);
  document.activeElement.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true, cancelable: true}));
  inp(fw.querySelector('.ownvalue'), 'Something');
  await wait(300);
  const row = () => JSON.parse(resumeDump()).tables.extra_lines.find((r) => r.id === id);
  const out = {before: [row().label, row().value]};
  inp(fw.querySelector('.ownvalue'), '');
  fw.querySelector('.lblbtn').click();
  await wait(150);
  inp(document.activeElement, '');
  await wait(400);
  out.after = [row().label, row().value];
  out.box = [fw.querySelector('.ownvalue').value, fw.dataset.label];
  return out;
""", wait_ready=False)
check("a cleared own field is stored cleared at once, as the box shows it",
      own_clear["before"] == ["Gone Soon", "Something"] and own_clear["after"] == ["", ""]
      and own_clear["box"] == ["", ""], own_clear)

# ---- 54. the example's banner does not cover the foot of the editor ---------------------------
send("Emulation.setDeviceMetricsOverride", width=1440, height=900, deviceScaleFactor=1, mobile=False)
time.sleep(0.8)
goto(BASE + "/?tab=profile")
banner_room = run(CLOSED + """
  await open('profile');
  if (view !== 'example') { await toggleExample(); await wait(1200); }
  const ed = document.querySelector('.editor');
  ed.scrollTop = ed.scrollHeight;
  await wait(300);
  const ban = document.getElementById('banner-example').getBoundingClientRect();
  const fields = [...ed.querySelectorAll('*')].filter((el) => {
    const r = el.getBoundingClientRect();
    return !el.closest('dialog') && r.width > 0 && r.height > 0 && r.right > ban.left && r.left < ban.right;
  });
  const lowest = Math.max(...fields.map((el) => el.getBoundingClientRect().bottom));
  const out = {bannerTop: Math.round(ban.top), lowest: Math.round(lowest), n: fields.length};
  await toggleExample();
  await wait(900);
  return out;
""", wait_ready=False)
check("what the editor holds ends above the banner when scrolled to its foot",
      banner_room["n"] > 0 and banner_room["lowest"] <= banner_room["bannerTop"], banner_room)
send("Emulation.setDeviceMetricsOverride", width=1920, height=1080, deviceScaleFactor=1, mobile=False)
# ---- 55. an import and Start fresh keep what they replace, and Undo puts it back -----------
# A browser cannot say whether the download before an import reached the disk: a cancelled save
# dialog or a blocked download looked like a saved file, and the import went ahead. Here the
# download goes nowhere, and what was replaced has to come back by Undo, also after a reload.
goto(BASE + "/?tab=skills")
undo = run(LOADED + """
  if (view === 'example') { await toggleExample(); await wait(600); }
  resumePost('/profile', new URLSearchParams({full_name: 'Mine Before The Import'}).toString());
  resumePost('/entries/skills', new URLSearchParams({name: 'Kept Through Undo'}).toString());
  await save();
  const mine = resumeDump();
  const file = JSON.parse(mine);
  file.profile.full_name = 'From The File';
  file.tables.skills = [];
  const real = window.saveFile;
  window.saveFile = () => {};
  const dt = new DataTransfer();
  dt.items.add(new File([JSON.stringify(file)], 'offgridresume.json'));
  importDoc({files: dt.files, value: 'x'});
  await wait(600);
  document.getElementById('importgo')?.click();
  await wait(1200);
  window.saveFile = real;
  const line = document.getElementById('banner-undo');
  return {mine, stored: JSON.parse(await idbGet()).profile.full_name, line: line ? line.textContent : ''};
""", wait_ready=False)
goto(BASE + "/?tab=skills")
undone = run(LOADED + """
  const line = document.getElementById('banner-undo');
  const out = {line: line ? line.textContent : ''};
  line?.querySelector('button')?.click();
  await wait(1200);
  out.stored = await idbGet();
  out.shown = resumeDump();
  out.gone = !document.getElementById('banner-undo');
  return out;
""", wait_ready=False)
check("an import keeps what it replaces and offers Undo, also after a reload",
      undo["stored"] == "From The File" and "What was here before is kept" in undo["line"]
      and "Undo import" in undone["line"], [undo["stored"], undo["line"], undone["line"]])
check("Undo import puts back what the import replaced",
      undone["stored"] == undo["mine"] and undone["shown"] == undo["mine"] and undone["gone"],
      {k: undone[k] == undo["mine"] for k in ("stored", "shown")})
fresh = run(LOADED + """
  const mine = resumeDump();
  openFresh();
  await doStartFresh();
  await wait(600);
  const line = () => document.getElementById('banner-undo');
  const out = {empty: JSON.parse(await idbGet()).profile.full_name === '', line: line()?.textContent || ''};
  line()?.querySelector('button')?.click();
  await wait(1200);
  out.back = (await idbGet()) === mine && resumeDump() === mine;
  // closing the line ends the offer for good
  openFresh();
  await doStartFresh();
  await wait(600);
  [...(line()?.querySelectorAll('button') || [])].find((b) => b.textContent === 'Close')?.click();
  await wait(300);
  out.closed = !line() && (await idbGet('undo')) === '';
  return out;
""", wait_ready=False)
goto(BASE + "/?tab=skills")
fresh["afterReload"] = run(LOADED + "return !document.getElementById('banner-undo');", wait_ready=False)
check("Start fresh keeps what it replaces and Undo puts it back",
      fresh["empty"] and "Started fresh" in fresh["line"] and fresh["back"], fresh)
check("closing the line ends the offer, also after a reload", fresh["closed"] and fresh["afterReload"], fresh)


# ---- 56. an export counts only once the file is known to be saved --------------------------
# A cancelled save dialog or a blocked download counted as an export, so Start fresh and leaving
# the page stopped warning about work that was in no file. Where the browser saves the file
# itself, the export counts once the write is done; a download counts once the user says Yes.
goto(BASE + "/?tab=skills")
exp = run(LOADED + """
  resumePost('/entries/skills', new URLSearchParams({name: 'Not In Any File'}).toString());
  await save();
  const state = async () => ({changed, flag: await idbGet('unexported')});
  const out = {};
  const picker = window.showSaveFilePicker, real = window.saveFile;
  window.showSaveFilePicker = async () => { throw new DOMException('The user aborted a request.', 'AbortError'); };
  await exportDoc();
  out.cancelled = await state();
  let written = '';
  window.showSaveFilePicker = async () => ({createWritable: async () => ({write: async (t) => { written = t; }, close: async () => {}})});
  await exportDoc();
  await wait(300);
  out.picked = {...(await state()), written: written === resumeDump()};
  // a browser that cannot save a file itself downloads it and asks
  window.showSaveFilePicker = undefined;
  const got = [];
  window.saveFile = (text, name) => got.push(name);
  resumePost('/entries/skills', new URLSearchParams({name: 'Typed After That Export'}).toString());
  await save();
  await exportDoc();
  const line = () => document.getElementById('banner-saved');
  const press = (el, label) => [...(el?.querySelectorAll('button') || [])].find((b) => b.textContent === label)?.click();
  out.asks = line()?.textContent || '';
  press(line(), 'No');
  await wait(300);
  out.no = {...(await state()), gone: !line()};
  // the dialog of Start fresh covers that line, so its own export button asks inside it
  openFresh();
  document.getElementById('freshexport').click();
  await wait(300);
  const ask = document.getElementById('freshask');
  out.inDialog = {asks: ask?.textContent || '', warns: !document.getElementById('freshwarn').hidden};
  press(ask, 'Yes');
  await wait(400);
  out.yes = {...(await state()), warns: !document.getElementById('freshwarn').hidden,
             asks: !!document.getElementById('freshask'), line: !!line()};
  dlgClose('freshbox');
  window.saveFile = real;
  window.showSaveFilePicker = picker;
  out.downloads = got;
  return out;
""", wait_ready=False)
check("a cancelled save dialog leaves the work unexported",
      exp["cancelled"] == {"changed": True, "flag": "1"}, exp["cancelled"])
check("a save dialog that wrote the file counts as an export",
      exp["picked"] == {"changed": False, "flag": "0", "written": True}, exp["picked"])
check("a download asks whether the file saved, and No leaves it unexported",
      "Did the file save?" in exp["asks"] and exp["no"] == {"changed": True, "flag": "1", "gone": True}, exp)
check("Export a copy first in Start fresh asks there, and Yes ends the warning",
      "Did the file save?" in exp["inDialog"]["asks"] and exp["inDialog"]["warns"]
      and exp["yes"] == {"changed": False, "flag": "0", "warns": False, "asks": False, "line": False}
      and exp["downloads"] == ["offgridresume.json"] * 2, exp)

# ---- 57. without Web Locks a second tab still only shows ----------------------------------
# An address over plain http on a home network has no Web Locks, nor has an older browser, and
# there two tabs both wrote, the last save winning. The frames here are made to lack them before
# the program starts. The name of the tab that writes in localStorage shows which lock was used.
goto(BASE + "/no-such-page")
nolocks = run(WAIT + """
  const open = (name, storage = true) => new Promise((ok) => {
    const f = document.createElement('iframe');
    f.name = name;
    f.style.width = '1400px';
    f.style.height = '800px';
    f.src = %s;
    document.body.append(f);
    const t0 = Date.now();
    const poll = setInterval(() => {
      const w = f.contentWindow;
      if (w && w.location.href !== 'about:blank' && !w.bare) {
        w.bare = true;
        Object.defineProperty(w.Navigator.prototype, 'locks', {get: () => undefined, configurable: true});
        if (!storage) Object.defineProperty(w, 'localStorage', {configurable: true,
          get() { throw new DOMException('refused', 'SecurityError'); }});
      }
      const up = w && w.bare && typeof w.resumeDump === 'function' && w.document.querySelector('.grid4');
      if (up || Date.now() - t0 > 30000) { clearInterval(poll); setTimeout(() => ok(f), 1500); }
    }, 1);
  });
  const viewOf = (w) => w.document.body.dataset.view || '';
  localStorage.removeItem('offgridresume-writer');
  const fa = await open('a');
  const A = fa.contentWindow;
  A.resumePost('/profile', new URLSearchParams({full_name: 'Typed In A'}).toString());
  await A.save();
  const fb = await open('b');
  const B = fb.contentWindow;
  const out = {bare: !A.navigator.locks && !B.navigator.locks, held: !!localStorage.getItem('offgridresume-writer'),
               a: viewOf(A), b: viewOf(B), banner: B.document.getElementById('banner-locked')?.textContent || ''};
  out.refused = !B.resumePost('/profile', new URLSearchParams({city: 'Typed In B'}).toString()).ok;
  await B.save();
  A.resumePost('/profile', new URLSearchParams({full_name: 'Typed In A', city: 'City In A'}).toString());
  await A.save();
  let doc = JSON.parse(await A.idbGet());
  out.stored = [doc.profile.full_name, doc.profile.city];
  // A's beat stalls, as in a background tab, but it still answers, also a second press of Edit here
  A.eval('clearInterval(beat)');
  const heldBy = JSON.parse(localStorage.getItem('offgridresume-writer')).tab;
  localStorage.setItem('offgridresume-writer', JSON.stringify({tab: heldBy, at: Date.now() - 60000}));
  const edit = B.document.querySelector('#banner-locked button');
  edit?.click();
  edit?.click();
  await wait(1500);
  out.stalled = {a: viewOf(A), b: viewOf(B), held: JSON.parse(localStorage.getItem('offgridresume-writer')).tab === heldBy};
  // A closes, and Edit here in B takes over with A's last save
  fa.remove();
  await wait(600);
  B.document.querySelector('#banner-locked button')?.click();
  await wait(2000);
  out.takeOver = {b: viewOf(B), city: B.document.querySelector('[name=city]').value};
  // another tab takes the lock while B sleeps: B finds out, only shows, and its edit is not stored
  localStorage.setItem('offgridresume-writer', JSON.stringify({tab: 'woke-up-elsewhere', at: Date.now()}));
  await wait(1500);
  B.resumePost('/profile', new URLSearchParams({city: 'Typed After The Take Over'}).toString());
  await B.save();
  doc = JSON.parse(await B.idbGet());
  out.takenOver = {b: viewOf(B), banner: !!B.document.getElementById('banner-locked'), city: doc.profile.city};
  fb.remove();
  // no localStorage either: no way to tell, so the page says so and writes as before
  localStorage.removeItem('offgridresume-writer');
  const fd = await open('d', false);
  const D = fd.contentWindow;
  out.neither = {d: viewOf(D), line: D.document.getElementById('banner-onetab')?.textContent || ''};
  fd.remove();
  return out;
""" % json.dumps(BASE + "/?tab=profile"), wait_ready=False)
check("without Web Locks a second tab says another tab is open and only shows",
      nolocks["bare"] and nolocks["held"] and nolocks["a"] == "" and nolocks["b"] == "locked"
      and "open in another tab" in nolocks["banner"], nolocks)
check("without Web Locks a write in the second tab is refused, the first tab's work stays",
      nolocks["refused"] and nolocks["stored"] == ["Typed In A", "City In A"], nolocks)
check("without Web Locks a tab whose beat stalls still answers, also a double Edit here",
      nolocks["stalled"] == {"a": "", "b": "locked", "held": True}, nolocks["stalled"])
check("without Web Locks Edit here takes over once the first tab has closed",
      nolocks["takeOver"] == {"b": "", "city": "City In A"}, nolocks["takeOver"])
check("a tab that was taken over only shows and stores nothing",
      nolocks["takenOver"] == {"b": "locked", "banner": True, "city": "City In A"}, nolocks["takenOver"])
check("with neither, the page says to use one tab and still writes",
      nolocks["neither"]["d"] == "" and "Open this program in one tab only" in nolocks["neither"]["line"],
      nolocks["neither"])

# ---- 58. storage the browser would not read may still hold a resume ------------------------
# When the browser refused to read the store but let the program write, Start fresh did not warn
# and Import neither asked nor kept anything, so a good resume was written over. The frame's
# store is made to refuse the read of the document before the program starts.
goto(BASE + "/no-such-page")
unread = run(WAIT + """
  const open = (name, fails) => new Promise((ok) => {
    const f = document.createElement('iframe');
    f.name = name;
    f.style.width = '1400px';
    f.style.height = '800px';
    f.src = %s;
    document.body.append(f);
    const t0 = Date.now();
    const poll = setInterval(() => {
      const w = f.contentWindow;
      if (w && w.location.href !== 'about:blank' && !w.patched) {
        w.patched = true;
        w.getFails = fails;
        const get = w.IDBObjectStore.prototype.get;
        w.IDBObjectStore.prototype.get = function (key) {
          if (w.getFails && key === 'document') throw new DOMException('refused', 'UnknownError');
          return get.apply(this, arguments);
        };
      }
      const up = w && w.patched && typeof w.resumeDump === 'function' && w.document.querySelector('.grid4');
      if (up || Date.now() - t0 > 30000) { clearInterval(poll); setTimeout(() => ok(f), 1500); }
    }, 1);
  });
  const fa = await open('a', false);
  const A = fa.contentWindow;
  A.resumePost('/profile', new URLSearchParams({full_name: 'Stored But Unread'}).toString());
  A.resumePost('/entries/skills', new URLSearchParams({name: 'Kept When Unread'}).toString());
  await A.save();
  const career = A.resumeDump();
  fa.remove();
  await wait(600);
  const ff = await open('f', true);
  const F = ff.contentWindow;
  const out = {view: F.document.body.dataset.view || ''};
  F.openFresh();
  const warn = F.document.getElementById('freshwarn');
  out.fresh = {warns: !warn.hidden, words: warn.textContent, exportHidden: F.document.getElementById('freshexport').hidden};
  F.dlgClose('freshbox');
  const file = JSON.parse(career);
  file.profile.full_name = 'From The File';
  const dt = new F.DataTransfer();
  dt.items.add(new F.File([JSON.stringify(file)], 'offgridresume.json'));
  F.importDoc({files: dt.files, value: 'x'});
  await wait(800);
  out.import = {asks: !!F.document.getElementById('importbox').open, what: F.document.getElementById('importwhat').textContent};
  F.dlgClose('importbox');
  // still unreadable when Start fresh is pressed: the user is asked, and Cancel keeps it
  const asked = [];
  F.confirm = (m) => { asked.push(m); return false; };
  await F.doStartFresh();
  F.getFails = false;
  out.no = {asked, kept: (await F.idbGet()) === career, view: F.document.body.dataset.view || ''};
  // readable again when it is pressed: it is kept, and Undo puts it back
  F.openFresh();
  await F.doStartFresh();
  await wait(800);
  out.fresh2 = {view: F.document.body.dataset.view || '', empty: JSON.parse(await F.idbGet()).profile.full_name === '',
                kept: (await F.idbGet('replaced')) === career};
  F.document.querySelector('#banner-undo button')?.click();
  await wait(1500);
  out.undone = (await F.idbGet()) === career && F.resumeDump() === career;
  ff.remove();
  return out;
""" % json.dumps(BASE + "/?tab=profile"), wait_ready=False)
check("unread storage: Start fresh warns that a resume may still be there",
      unread["view"] == "broken" and unread["fresh"]["warns"] and "may still be there" in unread["fresh"]["words"]
      and unread["fresh"]["exportHidden"], unread)
check("unread storage: Import asks first and says what may be there",
      unread["import"]["asks"] and "may still be there" in unread["import"]["what"], unread["import"])
check("unread storage at the press: the user is asked, and Cancel keeps it",
      len(unread["no"]["asked"]) == 1 and unread["no"]["kept"] and unread["no"]["view"] == "broken", unread["no"])
check("readable again at the press: what is replaced is kept, and Undo puts it back",
      unread["fresh2"] == {"view": "", "empty": True, "kept": True} and unread["undone"], unread)

# ---- 59. a stash goes back only over the example ---------------------------------------------
# The flag of an earlier version alone put the stash back: an empty stash emptied the store, an
# older one replaced newer work of your own, and your own resume was then offered as the example.
goto(BASE + "/?tab=skills")
own = run(LOADED + """
  if (view === 'example') { await toggleExample(); await wait(600); }
  resumePost('/profile', new URLSearchParams({full_name: 'Own Resume In The Store'}).toString());
  await save();
  const own = resumeDump();
  await idbWrite({stash: '', previewing: '1'});
  return own;
""", wait_ready=False)
goto(BASE + "/?tab=skills")
emptystash = run(LOADED + """
  return {stored: (await idbGet()) === %s, shown: resumeDump() === %s, line: !!document.getElementById('banner-putback')};
""" % (json.dumps(own), json.dumps(own)), wait_ready=False)
newer = run(WAIT + """
  const older = JSON.parse(resumeDump());
  older.profile.full_name = 'Older Own Resume';
  resumePost('/entries/skills', new URLSearchParams({name: 'Newer Than The Stash'}).toString());
  await save();
  await idbWrite({stash: JSON.stringify(older), previewing: '1'});
  return resumeDump();
""", wait_ready=False)
goto(BASE + "/?tab=skills")
olderstash = run(LOADED + """
  const stash = await idbGet('stash');
  return {stored: (await idbGet()) === %s, stash: stash && JSON.parse(stash).profile.full_name,
          line: !!document.getElementById('banner-putback')};
""" % json.dumps(newer), wait_ready=False)
run(WAIT + """
  const ex = await fetch('demo.json', {cache: 'no-cache'}).then((r) => r.text());
  await idbWrite({document: ex, stash: %s, previewing: '1', unexported: '0'});
  return true;
""" % json.dumps(newer), wait_ready=False)
goto(BASE + "/?tab=skills")
overexample = run(LOADED + """
  const line = document.getElementById('banner-putback');
  return {stored: (await idbGet()) === %s, changed, flag: await idbGet('unexported'),
          buttons: [...(line?.querySelectorAll('button') || [])].map((b) => b.textContent)};
""" % json.dumps(newer), wait_ready=False)
check("an empty stash leaves your own resume where it is", emptystash == {"stored": True, "shown": True, "line": False},
      emptystash)
check("an older stash never replaces newer work of your own",
      olderstash == {"stored": True, "stash": "Older Own Resume", "line": False}, olderstash)
check("a stash put back over the example counts as not exported, the example is the download",
      overexample == {"stored": True, "changed": True, "flag": "1", "buttons": ["Download the example", "Close"]},
      overexample)

# ---- 60. the example is a working demo, and none of it reaches IndexedDB ---------------------
# Everything is done in the example the way a person does it: text typed, entries and bullet
# points added, deleted and moved, sections moved, eyes, template, CV language, accent colour and
# picture changed, a version saved, opened and closed, a PDF downloaded. The whole store is read
# before and after, and every write transaction in between is counted.
goto(BASE + "/?tab=skills")
demo = run(CLOSED + """
  if (view === 'example') { await toggleExample(); await wait(600); }
  resumePost('/profile', new URLSearchParams({full_name: 'Mine Not The Demo'}).toString());
  resumePost('/entries/skills', new URLSearchParams({name: 'Mine Under The Demo'}).toString());
  await save();
  const snap = async () => {
    const db = await idb();
    return new Promise((ok, no) => {
      const tx = db.transaction(STORE, 'readonly');
      const keys = tx.objectStore(STORE).getAllKeys(), vals = tx.objectStore(STORE).getAll();
      tx.oncomplete = () => ok(JSON.stringify(keys.result.map((k, i) => [k, vals.result[i]])));
      tx.onerror = () => no(tx.error);
    });
  };
  const doc = () => JSON.parse(resumeDump());
  const mine = resumeDump(), before = await snap(), changedBefore = changed;
  let writes = 0;
  const realTx = IDBDatabase.prototype.transaction;
  IDBDatabase.prototype.transaction = function (stores, mode, opts) {
    if (mode === 'readwrite') writes++;
    return realTx.call(this, stores, mode, opts);
  };
  const out = {};
  try {
    document.getElementById('examplebtn').click();
    await wait(1400);
    out.example = view === 'example';
    // text
    await open('profile');
    await type(document.querySelector('.editor [name="full_name"]'), 'Typed In The Demo');
    await wait(600);
    out.text = doc().profile.full_name === 'Typed In The Demo';
    // an entry is added, then deleted
    await open('skills');
    const skills = () => doc().tables.skills.length;
    const nSkills = skills();
    const dlg = await plus('skills');
    await type(dlg.querySelector('[name="name"]'), 'A Demo Skill');
    await wait(600);
    out.added = skills() === nSkills + 1;
    document.querySelector('.sortable[data-table="skills"] > .record [data-del]').click();
    await wait(300);
    document.getElementById('delform').requestSubmit();
    await wait(900);
    out.deleted = skills() === nSkills;
    // entries are moved by their grip
    const ids = () => [...document.querySelectorAll('.group .sortable[data-table="skills"] > .record')].map((r) => r.dataset.id).join(',');
    const order0 = ids();
    const grip = document.querySelectorAll('.group .sortable[data-table="skills"] > .record')[1].querySelector('.grip');
    grip.focus();
    grip.dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowUp', bubbles: true, cancelable: true}));
    await wait(500);
    out.movedEntry = ids() !== order0;
    // an eye
    const rec = document.querySelector('.sortable[data-table="skills"] > .record');
    const eyeBefore = resumeDump();
    rec.querySelector('.eye').click();
    await wait(500);
    out.eye = resumeDump() !== eyeBefore;
    // bullet points are added, edited and deleted
    await open('experiences');
    const bullets = () => doc().tables.bullets.length;
    const nBullets = bullets();
    const jobId = openEntry().dataset.id;
    const field = document.querySelector(`.addbullet[data-owner="experiences-${jobId}"] input[name="body"]`);
    field.value = 'A bullet typed in the demo';
    field.form.requestSubmit();
    await wait(900);
    out.bulletAdded = bullets() === nBullets + 1;
    const box = [...document.querySelectorAll('.editpane > .entry:not([hidden]) textarea.bulletbody')]
      .find((b) => b.value === 'A bullet typed in the demo');
    await type(box, 'A bullet changed in the demo');
    await wait(500);
    out.bulletEdited = doc().tables.bullets.some((b) => b.body === 'A bullet changed in the demo');
    await type(box, '');
    await wait(400);
    document.getElementById('delform').requestSubmit();
    await wait(900);
    out.bulletDeleted = bullets() === nBullets;
    // a section moves up
    const order = () => doc().settings.order;
    const orderBefore = order();
    const last = [...document.querySelectorAll('.rail nav .railrow')].pop();
    last.querySelector('.railmove button').click();
    await wait(500);
    out.sectionMoved = order() !== orderBefore;
    // the look: template, CV language, accent colour
    const pick = async (sel, value) => { const el = document.querySelector(sel); el.value = value;
      el.dispatchEvent(new Event('change', {bubbles: true})); await wait(900); };
    const other = (sel) => [...document.querySelector(sel).options].map((o) => o.value)
      .find((v) => v !== document.querySelector(sel).value);
    const tpl = other('.look select[name="key"]'), lang = other('.look select[name="lang"]');
    await pick('.look select[name="key"]', tpl);
    await pick('.look select[name="lang"]', lang);
    out.look = doc().settings.default_template === tpl && doc().settings.lang === lang;
    const swatch = [...document.querySelectorAll('.look .swatches .swatch')].find((b) => !b.classList.contains('on'));
    const want = swatch.closest('form').querySelector('[name="accent"]').value;
    swatch.click();
    await wait(900);
    out.accent = doc().settings.accent === want;
    // the picture: one is put in, and the switch for showing it turns
    const c = document.createElement('canvas');
    c.width = c.height = 64;
    const g = c.getContext('2d');
    g.fillStyle = '#1f4e79'; g.fillRect(0, 0, 64, 64);
    const photoBefore = doc().photo;
    const up = resumePost('/profile/photo', new URLSearchParams({photo: c.toDataURL('image/png').split(',')[1],
      zoom: '1', offx: '0.5', offy: '0.28'}).toString());
    out.photo = up.ok && doc().photo !== photoBefore && doc().photo.length > 0;
    const shown = doc().settings.show_photo;
    document.querySelector('.look .photobtn').click();
    await wait(900);
    out.photoSwitch = doc().settings.show_photo !== shown;
    // a version is saved, opened and closed
    const rid = await saveVersion('Demo Version', 'only in the demo');
    out.version = !!rid && doc().resumes.some((r) => r.id === rid);
    await press(openCard());
    out.versionClosed = openVersion() === '';
    await press(document.querySelector(`.vaultitem[data-id="${rid}"]`));
    out.versionOpened = openVersion() === rid;
    await press(openCard());
    // a PDF is downloaded
    const got = [];
    const real = window.download;
    window.download = (name, type, b64) => got.push({name, head: atob(b64).slice(0, 4)});
    document.querySelector('.vaulthead button[onclick^="pdfOpen"]').click();
    await wait(300);
    document.getElementById('pdfbox').querySelector('form').requestSubmit();
    await wait(2000);
    window.download = real;
    document.getElementById('genbox').close();
    out.pdf = got.length === 1 && got[0].head === '%PDF';
    // the example is still on screen, and nothing was written
    await save();
    await wait(300);
    out.still = view === 'example';
    out.writes = writes;
    out.storeSame = (await snap()) === before;
    out.changedSame = changed === changedBefore;
    out.noBanner = !document.getElementById('banner-notsaved');
  } finally {
    IDBDatabase.prototype.transaction = realTx;
  }
  // back to mine
  document.getElementById('banner-example').querySelector('button').click();
  await wait(1400);
  out.back = resumeDump() === mine && view === '';
  out.backStore = (await snap()) === before;
  out.button = document.getElementById('examplebtn').textContent;
  out.dataOn = ['exportbtn', 'importbtn', 'startfresh'].every((id) => !document.getElementById(id).disabled);
  return out;
""", wait_ready=False)
check("in the example text is typed, entries and bullet points added, deleted and moved",
      all(demo.get(k) for k in ["example", "text", "added", "deleted", "movedEntry", "eye",
                                "bulletAdded", "bulletEdited", "bulletDeleted"]), demo)
check("in the example sections, template, CV language, accent colour and picture change",
      all(demo.get(k) for k in ["sectionMoved", "look", "accent", "photo", "photoSwitch"]), demo)
check("in the example versions open and close and a PDF downloads",
      all(demo.get(k) for k in ["version", "versionClosed", "versionOpened", "pdf"]), demo)
check("none of it reaches IndexedDB: no write, the whole store the same, nothing marked changed",
      demo.get("still") and demo.get("writes") == 0 and demo.get("storeSame") and demo.get("changedSame")
      and demo.get("noBanner"), demo)
check("Back to my resume returns your data untouched and Your data works again",
      demo.get("back") and demo.get("backStore") and demo.get("button") == "Show example"
      and demo.get("dataOn"), demo)

# ---- 61. a reload drops what was changed in the example --------------------------------------
goto(BASE + "/?tab=profile")
run(CLOSED + """
  if (view === 'example') { await toggleExample(); await wait(600); }
  resumePost('/profile', new URLSearchParams({full_name: 'Mine Before The Reload'}).toString());
  await save();
  await toggleExample();
  await wait(1000);
  await open('profile');
  await type(document.querySelector('.editor [name="full_name"]'), 'Dropped By The Reload');
  await wait(800);
  return JSON.parse(resumeDump()).profile.full_name;
""", wait_ready=False)
goto(BASE + "/?tab=profile")
dropped = run(WAIT + """
  for (let i = 0; i < 200 && !document.querySelector('.grid4'); i++) await wait(50);
  await wait(600);
  return {view, name: JSON.parse(resumeDump()).profile.full_name,
          stored: JSON.parse(await idbGet()).profile.full_name,
          button: document.getElementById('examplebtn').textContent,
          gone: !(await idbGet()).includes('Dropped By The Reload')};
""", wait_ready=False)
check("a reload drops what was changed in the example and shows your own resume",
      dropped == {"view": "", "name": "Mine Before The Reload", "stored": "Mine Before The Reload",
                  "button": "Show example", "gone": True}, dropped)

# ---- 62. the preview pane shows the PDF after a load and a reload -----------------------------
# The pane is an <object>. Put on screen with the path the template wrote, it asks for it, the
# answer is a 404, and the pane then shows its fallback text until the next edit. So the pane
# is looked at without any edit, and the fallback text must have no box on screen.
PANE = """
  const pane = async () => {
    await wait(1500);
    const obj = document.querySelector('.viewer object');
    const note = document.querySelector('.viewer .noviewer');
    const base = ((obj && obj.getAttribute('data')) || '').split('#')[0];
    let head = '';
    try { head = (await (await fetch(base)).text()).slice(0, 5); } catch { /* not readable */ }
    return {objects: document.querySelectorAll('.viewer object').length, blob: base.startsWith('blob:'),
            pdf: head === '%PDF-', fallbackHidden: !note || note.offsetHeight === 0,
            stray: performance.getEntriesByType('resource').filter((e) => /\\/pdf([#?]|$)/.test(e.name)).length};
  };
"""
PANE_OK = {"objects": 1, "blob": True, "pdf": True, "fallbackHidden": True, "stray": 0}
goto(BASE + "/?tab=profile")
fresh = run(WAIT + PANE + """
  for (let i = 0; i < 200 && !document.querySelector('.grid4'); i++) await wait(50);
  return pane();
""", wait_ready=False)
check("the pane shows the PDF right after a page load", fresh == PANE_OK, fresh)
send("Page.reload")
time.sleep(2.5)
again = run(WAIT + PANE + """
  for (let i = 0; i < 200 && !document.querySelector('.grid4'); i++) await wait(50);
  return pane();
""", wait_ready=False)
check("the pane shows the PDF right after a reload", again == PANE_OK, again)

# ---- 63. the pane shows the PDF after a section switch, Show example and Back -----------------
switched = run(CLOSED + PANE + """
  if (view === 'example') { await toggleExample(); await wait(600); }
  performance.clearResourceTimings();
  await open('skills');
  const section = await pane();
  await toggleExample();
  const example = await pane();
  await open('experiences');
  const exampleSwitch = await pane();
  await toggleExample();
  const back = await pane();
  return {section, example, exampleSwitch, back, view};
""", wait_ready=False)
check("the pane shows the PDF after a section switch", switched["section"] == PANE_OK, switched)
check("the pane shows the PDF after Show example, and after a switch inside it",
      switched["example"] == PANE_OK and switched["exampleSwitch"] == PANE_OK, switched)
check("the pane shows the PDF after Back to my resume", switched["back"] == PANE_OK and not switched["view"], switched)

# ---- 64. the pane shows the PDF of a saved version, open and closed ---------------------------
versions = run(CLOSED + PANE + """
  performance.clearResourceTimings();
  const opened = await saveVersion('Pane check', '');
  const inside = await pane();
  await press(openCard());
  const closed = await pane();
  return {opened: !!opened, inside, closed};
""", wait_ready=False)
check("the pane shows the PDF of a saved version, open and closed",
      versions["opened"] and versions["inside"] == PANE_OK and versions["closed"] == PANE_OK, versions)

# ---- 65. a row dragged with a version open moves in that version only -------------------------
ORDER = """
  const pe = (type, x, y, el) => (el || document).dispatchEvent(new PointerEvent(type,
    {bubbles: true, cancelable: true, clientX: x, clientY: y, button: 0, pointerId: 1}));
  const rows = () => [...document.querySelectorAll('.group .sortable[data-table="skills"] > .record')];
  const ids = () => rows().map((r) => r.dataset.id).join(',');
"""
order = run(CLOSED + ORDER + """
  for (const name of ['Order One', 'Order Two', 'Order Three'])
    resumePost('/entries/skills', new URLSearchParams({name}).toString());
  await open('skills');
  const full = ids();
  const other = await saveVersion('Order Other', '');
  await press(openCard());
  const rid = await saveVersion('Order Mine', '');
  await open('skills');
  document.querySelector('.editor').scrollTop = 0;
  const start = ids();
  const grip = rows()[0].querySelector('.grip');
  const g = grip.getBoundingClientRect(), to = rows()[2].getBoundingClientRect();
  pe('pointerdown', g.x + 4, g.y + 4, grip);
  pe('pointermove', g.x + 4, to.bottom - 3);
  pe('pointerup', g.x + 4, to.bottom - 3);
  await wait(400);
  const mine = ids();
  await save();
  await press(openCard());
  await open('skills');
  return {full, start, mine, rid, other, fullAfter: ids()};
""", wait_ready=False)
goto(BASE + "/?tab=skills&resume=" + str(order["rid"]))
order["reloaded"] = run(OPEN + ORDER + "await open('skills'); return ids();")
goto(BASE + "/?tab=skills&resume=" + str(order["other"]))
order["otherAfter"] = run(OPEN + ORDER + "await open('skills'); return ids();")
check("a row dragged with a version open moves in that version",
      order["start"] == order["full"] and order["mine"] != order["start"]
      and order["reloaded"] == order["mine"], order)
check("and in no other version and not in the full list",
      order["fullAfter"] == order["full"] and order["otherAfter"] == order["full"], order)

# ---- 66. a hidden entry is grey and still reads at 4.5 to 1, in both themes -------------------
# Measured as drawn: the text colour with every opacity above it, on the first background behind.
hidden = run(CLOSED + """
  const rgba = (c) => { const m = c.match(/[\\d.]+/g).map(Number); return m.length < 4 ? [...m, 1] : m; };
  const lum = (c) => { const f = (v) => { v /= 255; return v <= .03928 ? v / 12.92 : Math.pow((v + .055) / 1.055, 2.4); };
    return .2126 * f(c[0]) + .7152 * f(c[1]) + .0722 * f(c[2]); };
  const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + .05) / (Math.min(x, y) + .05); };
  const drawn = (el) => {
    let seen = 1, back = null;
    for (let e = el; e; e = e.parentElement) {
      const cs = getComputedStyle(e);
      if (!back) { const b = rgba(cs.backgroundColor); if (b[3] === 1) back = b; }
      seen *= parseFloat(cs.opacity);
    }
    const ink = rgba(getComputedStyle(el).color);
    return +ratio([0, 1, 2].map((i) => ink[i] * seen + back[i] * (1 - seen)), back).toFixed(2);
  };
  const still = document.createElement('style');
  still.textContent = '*, *::before, *::after { transition: none !important; }';
  document.head.appendChild(still);
  const was = document.documentElement.dataset.theme;
  const out = {low: [], seen: 0, plain: []};
  const measure = async (where, sel) => {
    for (const theme of ['dark', 'light']) {
      document.documentElement.dataset.theme = theme;
      await wait(300);
      for (const el of document.querySelectorAll(sel)) {
        if (!el.offsetWidth || !(el.value || el.textContent).trim()) continue;
        out.seen++;
        const r = drawn(el);
        if (r < 4.5) out.low.push([where, theme, el.className, r]);
      }
    }
    document.documentElement.dataset.theme = was;
  };
  const eye = async (el) => { if (el.getAttribute('aria-pressed') === 'true') el.click(); await wait(400); };
  // the checks above leave no jobs, so the example's document is this browser's own again
  resumeLoad(await fetch('demo.json', {cache: 'no-cache'}).then((r) => r.text()));
  await save();
  show(route());
  await wait(800);
  await open('experiences');
  await eye(document.querySelector('.group .sortable > .record .eye'));
  [...document.querySelectorAll('.group .sortable > .record')].find((r) => r.querySelector('.dot')).querySelector('.what').click();
  await wait(500);
  await eye(document.querySelector('.bulletblock .record .eye'));
  const off = document.querySelector('.group .record.off .what'), on = document.querySelector('.group .record:not(.off) .what');
  out.plain = [getComputedStyle(off).fontWeight, getComputedStyle(on).fontWeight,
    getComputedStyle(off).color !== getComputedStyle(on).color];
  const row = '.record.off .what, .record.off .meta, .record.off .l2 .dates, .record.off textarea';
  await measure('experiences', row);
  await open('skills');
  await eye(document.querySelector('.group .sortable > .record .eye'));
  await measure('skills', row);
  await open('profile');
  await eye(document.querySelector('.fw .eye'));
  await measure('profile', '.fw.off label, .fw.off .lbltext, .fw.off input');
  return out;
""", wait_ready=False)
check("a hidden entry reads at 4.5 to 1 in both themes", hidden["low"] == [] and hidden["seen"] >= 12, hidden)
check("and still looks hidden", hidden["plain"] == ["400", "600", True], hidden)

chrome.kill()
print()
if fails:
    print(f"{len(fails)} check(s) failed: {', '.join(fails)}")
    sys.exit(1)
print("all browser checks pass")
