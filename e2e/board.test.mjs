// Browser tests for board size, free cells, reset and templates in web/index.html.
// Run with: npm run e2e (builds the Go server and starts one per test).
import { test, before, after, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { mkdtempSync, readFileSync, writeFileSync, rmSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { chromium } from 'playwright';

const root = new URL('..', import.meta.url).pathname;
const [TEST] = JSON.parse(readFileSync(join(root, 'internal/tokens/testdata/vectors.json'), 'utf8'));
let dir, bin, browser, srv, base;

before(async () => {
  dir = mkdtempSync(join(tmpdir(), 'gt-e2e-'));
  bin = join(dir, 'goaltracker');
  execFileSync('go', ['build', '-o', bin, './cmd/goaltracker'], { cwd: root, stdio: 'inherit' });
  writeFileSync(join(dir, 'tokens.txt'), `${TEST.hash}  Test\n`);
  browser = await chromium.launch();
});
after(async () => { await browser?.close(); rmSync(dir, { recursive: true, force: true }); });
const freePort = () => new Promise((ok) => { const s = createServer().listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => ok(p)); }); });
beforeEach(async () => {
  const port = await freePort();
  srv = spawn(bin, [], { env: { ...process.env, GOALTRACKER_VERSION: 'v0.5.2', GOALTRACKER_PORT: String(port), GOALTRACKER_DB_PATH: join(dir, `db-${port}.sqlite`), GOALTRACKER_TOKENS_FILE: join(dir, 'tokens.txt') }, stdio: ['ignore', 'ignore', 'pipe'] });
  srv.logs = ''; srv.stderr.on('data', (d) => { srv.logs += d; });
  base = `http://127.0.0.1:${port}`;
  for (let i = 0; i < 100; i++) { try { if ((await fetch(base + '/api/health')).ok) return; } catch { /* not up yet */ } await new Promise((r) => setTimeout(r, 50)); }
  throw new Error('server did not start: ' + srv.logs);
});
afterEach(() => { srv?.kill(); });

async function device() { const ctx = await browser.newContext({ acceptDownloads: true }); const page = await ctx.newPage(); await page.goto(base + '/'); return page; }
// A fresh board in setup with n goals on the first free slots.
const goals = (page, n) => page.evaluate((n) => {
  const y = thisYear(), b = board(); S.year = y;
  slotsOf(b).slice(0, n).forEach((p, i) => { const id = 'goal' + String(i).padStart(2, '0') + 'aa'; b.goals[id] = { id, pos: p, name: 'Ziel ' + i, unit: '', step: 1, target: 3, color: i % 6, icon: 'star', at: Date.now() }; });
  save(); render();
}, n);
const state = (page) => page.evaluate(() => { const b = board(); return { size: b.size, free: b.free, goals: live(b).map((g) => g.pos).sort((x, y) => x - y), entries: Object.values(b.entries).filter((e) => !e.gone).length, setup: !!document.querySelector('main.setup') }; });
const pick = async (page, open, file) => { const [fc] = await Promise.all([page.waitForEvent('filechooser'), open()]); await fc.setFiles(file); await page.locator('dialog[open]').waitFor(); };
const cells = (page) => page.locator('.grid > *').count();

test('size can change before the first entry and keeps the goals in order', async () => {
  const page = await device();
  await goals(page, 7);
  await page.locator('[data-k=sz4]').click();
  assert.deepEqual(await state(page), { size: 4, free: [], goals: [0, 1, 2, 3, 4, 5, 6], entries: 0, setup: true });
  assert.equal(await cells(page), 16);
  assert.match(await page.locator('.s-t').textContent(), /7 von 16 Feldern/);
  await page.locator('[data-k=sz3]').click();
  assert.deepEqual(await state(page), { size: 3, free: [4], goals: [0, 1, 2, 3, 5, 6, 7], entries: 0, setup: true });
  assert.equal(await cells(page), 9);
  await goals(page, 0);
  await page.evaluate(() => { const b = board(); b.goals.goal07aa = { id: 'goal07aa', pos: 8, name: 'Neun', unit: '', step: 1, target: 1, color: 0, icon: 'star', at: Date.now() }; render(); });
  assert.equal(await page.locator('[data-k=sz3]').isDisabled(), false, 'current size stays selectable');
  await page.locator('[data-k=sz5]').click();
  assert.deepEqual((await state(page)).free, [12]);
  await page.locator('[data-k=go]').click();
  await page.evaluate(() => { addEntry(live(board())[0].id, today()); S.setup = true; render(); });
  assert.equal(await page.locator('[data-k=sz3]').count(), 0, 'no size control after the first entry');
  assert.match(await page.locator('main.setup').textContent(), /nur vor dem ersten Eintrag/);
});

test('a full grid without free cell is allowed when the goals need it', async () => {
  const page = await device();
  await goals(page, 9);
  assert.equal(await page.locator('[data-k=sz3]').isDisabled(), false, '9 goals fit a 3x3 grid without free cell');
  await page.locator('[data-k=sz3]').click();
  assert.deepEqual(await state(page), { size: 3, free: [], goals: [0, 1, 2, 3, 4, 5, 6, 7, 8], entries: 0, setup: true });
  assert.match(await page.locator('.s-t').textContent(), /9 von 9 Feldern/);
  await page.locator('[data-k=sz5]').click();
  assert.deepEqual((await state(page)).free, [12], 'the centre star comes back when there is room');
  await goals(page, 0);
  await page.evaluate(() => { const b = board(); b.goals.goal09aa = { id: 'goal09aa', pos: 10, name: 'Zehn', unit: '', step: 1, target: 1, color: 0, icon: 'star', at: Date.now() }; render(); });
  assert.equal(await page.locator('[data-k=sz3]').isDisabled(), true, '10 goals do not fit 3x3');
});

test('free cells are chosen freely, one cell always stays for a goal', async () => {
  const page = await device();
  await page.locator('[data-k=sz3]').click();
  await page.locator('[data-k=freemode]').click();
  await page.locator('[data-p="0"]').click();
  await page.locator('[data-p="8"]').click();
  await page.locator('[data-p="4"]').click(); // the centre star becomes a cell again
  assert.deepEqual((await state(page)).free, [0, 8]);
  assert.match(await page.locator('.s-t').textContent(), /0 von 7 Feldern/);
  for (const p of [1, 2, 3, 4, 5, 6]) await page.locator(`[data-p="${p}"]`).click();
  await page.locator('[data-p="7"]').click();
  assert.deepEqual((await state(page)).free, [0, 1, 2, 3, 4, 5, 6, 8], 'the last cell cannot become free');
  await page.locator('[data-k=freemode]').click();
  await page.locator('[data-p="7"]').click();
  assert.equal(await page.locator('dialog[open]').count(), 1, 'the remaining cell opens the goal editor');
});

test('reset entries keeps goals, reset all empties the board, both undo', async () => {
  const page = await device();
  await goals(page, 3);
  await page.locator('[data-k=go]').click();
  await page.evaluate(() => { for (const g of live(board())) { addEntry(g.id, today()); addEntry(g.id, today()); } S.tab = 'mehr'; render(); });
  await page.locator('[data-k=rse]').click();
  await page.locator('dialog[open]').getByRole('button', { name: 'Einträge löschen' }).click();
  assert.deepEqual(await state(page), { size: 5, free: [12], goals: [0, 1, 2], entries: 0, setup: false });
  await page.locator('.toast button').click();
  assert.equal((await state(page)).entries, 6);

  await page.evaluate(() => { S.tab = 'mehr'; render(); });
  await page.locator('[data-k=rsa]').click();
  assert.match(await page.locator('dialog[open]').textContent(), /3 Ziele und 6 Einträge/);
  await page.locator('dialog[open]').getByRole('button', { name: 'Neu anfangen' }).click();
  assert.deepEqual(await state(page), { size: 5, free: [12], goals: [], entries: 0, setup: true });
  await page.locator('.toast button').click();
  const s = await state(page);
  assert.deepEqual([s.goals, s.entries, s.setup], [[0, 1, 2], 6, false]);
});

test('reset reaches the other device through the sync', async () => {
  const a = await device(), b = await device();
  await goals(a, 2);
  await a.evaluate(() => { board().started = true; S.setup = false; for (const g of live(board())) addEntry(g.id, today()); S.tab = 'mehr'; render(); });
  for (const p of [a, b]) {
    await p.evaluate((t) => { location.hash = 'sync=' + t; }, TEST.token);
    await p.locator('dialog[open]').getByRole('button', { name: 'Verbinden' }).click();
    await p.waitForFunction(() => !SY.busy && SY.st === 'ok');
  }
  assert.equal((await state(b)).entries, 2);
  await a.evaluate(() => { S.setup = false; S.tab = 'mehr'; render(); });
  await a.locator('[data-k=rse]').click();
  await a.locator('dialog[open]').getByRole('button', { name: 'Einträge löschen' }).click();
  const sync = (p) => p.evaluate(async () => { while (SY.busy) await new Promise((r) => setTimeout(r, 20)); clearTimeout(SY.timer); await syncNow(); while (SY.busy) await new Promise((r) => setTimeout(r, 20)); return SY.st; });
  assert.equal(await sync(a), 'ok');
  assert.equal(await sync(b), 'ok');
  const s = await state(b);
  assert.deepEqual([s.goals, s.entries], [[0, 1], 0]);
});

test('a template carries layout and goals without entries and seeds a new board', async () => {
  const a = await device();
  await a.locator('[data-k=sz4]').click();
  await a.locator('[data-k=freemode]').click();
  await a.locator('[data-p="15"]').click();
  await a.locator('[data-k=freemode]').click();
  await goals(a, 3);
  await a.evaluate(() => { const b = board(); b.title = 'Familie ' + thisYear(); b.pal = 2; b.quick = ['goal01aa']; live(b).forEach((g) => { addEntry(g.id, today()); }); b.started = true; S.setup = false; S.tab = 'mehr'; render(); });
  const [dl] = await Promise.all([a.waitForEvent('download'), a.evaluate(() => { navigator.share = undefined; }).then(() => a.locator('[data-k=tpl]').click())]);
  const file = join(dir, 'vorlage.json');
  await dl.saveAs(file);
  const tpl = JSON.parse(readFileSync(file, 'utf8'));
  assert.equal(tpl.kind, 'template');
  assert.equal(tpl.boards, undefined);
  assert.doesNotMatch(readFileSync(file, 'utf8'), /entries|goal0\daa|"d":/, 'no entries and no ids in the template');
  assert.deepEqual([tpl.template.size, tpl.template.free, tpl.template.goals.length, tpl.template.quick], [4, [15], 3, [1]]);

  // A board with entries refuses the template.
  await a.evaluate(() => { S.tab = 'mehr'; render(); });
  await pick(a, () => a.evaluate(() => pickFile()), file);
  assert.match(await a.locator('dialog[open]').textContent(), /schon Einträge/);
  await a.locator('dialog[open]').getByRole('button', { name: 'Verstanden' }).click();

  // A fresh device loads it as its new board.
  const b = await device();
  await pick(b, () => b.getByRole('button', { name: 'Bingo oder Vorlage importieren' }).click(), file);
  assert.match(await b.locator('dialog[open]').textContent(), /4×4, 3 Ziele, 1 Freifeld/);
  await b.locator('dialog[open]').getByRole('button', { name: 'Vorlage laden' }).click();
  const s = await state(b);
  assert.deepEqual(s, { size: 4, free: [15], goals: [0, 1, 2], entries: 0, setup: true });
  const meta = await b.evaluate(() => { const b = board(); return { title: b.title, pal: b.pal, quick: b.quick.map((id) => b.goals[id].name), own: live(b).every((g) => !/^goal0\daa$/.test(g.id)) }; });
  assert.deepEqual(meta, { title: 'Familie ' + new Date().getFullYear(), pal: 2, quick: ['Ziel 1'], own: true });
});

// Shared by the two sync tests below.
async function pair() {
  const a = await device(), b = await device();
  await goals(a, 4);
  await a.evaluate(() => { board().started = true; S.setup = false; save(); render(); });
  for (const p of [a, b]) {
    await p.evaluate((t) => { location.hash = 'sync=' + t; }, TEST.token);
    await p.locator('dialog[open]').getByRole('button', { name: 'Verbinden' }).click();
    await p.waitForFunction(() => !SY.busy && SY.st === 'ok');
  }
  return [a, b];
}
const syncOnce = (p) => p.evaluate(async () => { const idle = async () => { while (SY.busy) await new Promise((r) => setTimeout(r, 20)); }; await idle(); clearTimeout(SY.timer); SY.hold = 0; await syncNow(); await idle(); return SY.st; });
const more = (p) => p.evaluate(() => { const b = board(); for (let i = 4; i < 12; i++) { const id = 'goal' + String(i).padStart(2, '0') + 'aa'; b.goals[id] = { id, pos: i, name: 'Ziel ' + i, unit: '', step: 1, target: 3, color: 0, icon: 'star', at: Date.now() }; } for (const g of live(b)) addEntry(g.id, today()); });

test('a smaller grid from a device behind never removes goals', async () => {
  for (const change of ['size', 'free']) {
    const [a, b] = await pair();
    await more(a); // A now has 12 goals with entries, B still sees 4 without entries
    assert.equal(await syncOnce(a), 'ok');
    await b.evaluate((change) => {
      SY.hold = Date.now() + 60000;
      if (change === 'size') setSize(board(), 3);
      else { const bb = board(); bb.free = [5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18]; bb.layoutAt = Date.now(); touch(); }
    }, change);
    assert.equal(await syncOnce(b), 'ok');
    assert.equal(await syncOnce(a), 'ok');
    for (const p of [a, b]) {
      const s = await state(p);
      assert.equal(s.goals.length, 12, change + ': all goals stay');
      assert.equal(s.entries, 12, change + ': all entries stay');
      assert.ok(s.size * s.size - s.free.length >= 12, change + ': the grid fits all goals');
    }
    assert.deepEqual(await state(a), await state(b), change + ': both devices agree');
    await a.context().close(); await b.context().close();
    srv.kill(); srv = null;
    // fresh server for the second round
    const port = await freePort();
    srv = spawn(bin, [], { env: { ...process.env, GOALTRACKER_VERSION: 'v0.5.2', GOALTRACKER_PORT: String(port), GOALTRACKER_DB_PATH: join(dir, `db-${port}.sqlite`), GOALTRACKER_TOKENS_FILE: join(dir, 'tokens.txt') }, stdio: 'ignore' });
    base = `http://127.0.0.1:${port}`;
    for (let i = 0; i < 100; i++) { try { if ((await fetch(base + '/api/health')).ok) break; } catch { /* not up yet */ } await new Promise((r) => setTimeout(r, 50)); }
  }
});

test('the own bingo can replace a different one on the server', async () => {
  const a = await device(), b = await device();
  for (const [p, name] of [[a, 'Von A'], [b, 'Von B']]) {
    await p.evaluate((name) => { const bb = board(); bb.goals.goal00aa = { id: 'goal' + name.slice(-1).toLowerCase() + '0aaaa', pos: 0, name, unit: '', step: 1, target: 3, color: 0, icon: 'star', at: Date.now() }; bb.goals = { [bb.goals.goal00aa.id]: bb.goals.goal00aa }; bb.started = true; S.setup = false; save(); render(); }, name);
  }
  await a.evaluate((t) => { location.hash = 'sync=' + t; }, TEST.token);
  await a.locator('dialog[open]').getByRole('button', { name: 'Verbinden' }).click();
  await a.waitForFunction(() => !SY.busy && SY.st === 'ok');
  await b.evaluate((t) => { location.hash = 'sync=' + t; }, TEST.token);
  await b.locator('dialog[open]').getByRole('button', { name: 'Verbinden' }).click();
  await b.locator('dialog[open]', { hasText: 'Anderes Bingo auf dem Server' }).getByRole('button', { name: 'Mein Bingo behalten' }).click();
  await b.waitForFunction(() => !SY.busy && SY.st === 'ok');
  assert.deepEqual(await b.evaluate(() => live(board()).map((g) => g.name)), ['Von B']);
  // A now finds B's bingo on the server and gets the same three choices.
  const st = a.evaluate(async () => { clearTimeout(SY.timer); await syncNow(); return SY.st; });
  await a.locator('dialog[open]', { hasText: 'Anderes Bingo auf dem Server' }).getByRole('button', { name: 'Stand vom Server übernehmen' }).click();
  await st;
  assert.deepEqual(await a.evaluate(() => live(board()).map((g) => g.name)), ['Von B']);
});

test('a newer version on the server is announced, an older one is not', async () => {
  const ctx = await browser.newContext(), page = await ctx.newPage();
  let served = 'v0.5.3';
  await page.route('**/api/health', (r) => r.fulfill({ contentType: 'application/json', body: JSON.stringify({ status: 'ok', version: served }) }));
  await page.goto(base + '/');
  await goals(page, 1);
  await page.evaluate(() => { board().started = true; S.setup = false; render(); });
  const note = page.locator('[data-k=newver]');
  await note.waitFor();
  assert.match(await note.textContent(), /neue Version des Goaltrackers \(v0\.5\.3\)/);
  await page.evaluate(() => { S.tab = 'mehr'; render(); });
  assert.match(await page.locator('.ver').textContent(), /Version v0\.5\.2, auf dem Server v0\.5\.3/);

  served = 'v0.5.2';
  await Promise.all([page.waitForEvent('load'), page.locator('[data-k=newver2]').click()]);
  await page.waitForFunction(() => versionAt > 0);
  await page.waitForTimeout(300);
  assert.equal(await page.locator('[data-k=newver]').count(), 0, 'after the reload the versions match');

  served = 'v0.5.1';
  await page.evaluate(() => checkVersion(true));
  await page.waitForTimeout(300);
  assert.equal(await page.evaluate(() => S.newer), '', 'an older server version is no reason to reload');
  await ctx.close();
});

test('symbols are found by their search words and survive saving and reloading', async () => {
  const page = await device();
  await page.evaluate(() => openEdit(0, null));
  const search = page.locator('[data-k=q]');
  for (const [word, key, label] of [['friseur', 'hair', 'Haare'], ['kette', 'gem', 'Schmuck'], ['wolle', 'knitting', 'Stricken'], ['wiegen', 'scale', 'Waage'], ['eltern', 'family', 'Familie']]) {
    await search.fill(word);
    assert.equal(await page.locator(`[data-k=i${key}]`).getAttribute('aria-label'), label);
  }
  await page.locator('[data-k=ifamily]').click();
  await page.locator('[data-k=zn]').fill('Familientreffen');
  await page.locator('[data-k=save]').click();
  await page.reload();
  assert.deepEqual(await page.evaluate(() => live(board()).map((g) => [g.name, g.icon])), [['Familientreffen', 'family']]);
});

test('the help explains every topic and shows the pictures for phone and desktop', async () => {
  for (const [name, viewport, suffix] of [['phone', { width: 390, height: 844 }, 'phone'], ['desktop', { width: 1280, height: 800 }, 'desktop']]) {
    const ctx = await browser.newContext({ viewport }), page = await ctx.newPage();
    await page.goto(base + '/');
    await goals(page, 3);
    await page.evaluate(() => { board().started = true; S.setup = false; S.tab = 'mehr'; render(); });
    await page.locator('[data-k=faq]').click();
    const items = page.locator('details.qa');
    const n = await items.count();
    assert.ok(n >= 15, name + ': ' + n + ' questions');
    assert.equal(await page.locator('details.qa[open]').count(), 0, name + ': all closed at first');
    const missing = await page.evaluate(() => FAQ.filter((f) => !f.q || !f.a.length).map((f) => f.id));
    assert.deepEqual(missing, []);
    // Every picture loads, and the browser picks the one for its screen.
    for (const id of await page.evaluate(() => FAQ.filter((f) => f.img).map((f) => f.id))) {
      const d = page.locator('[data-k="faq-' + id + '"]');
      await d.locator('summary').click();
      const img = d.locator('img');
      await img.scrollIntoViewIfNeeded();
      await page.waitForFunction((el) => el.complete && el.naturalWidth > 0, await img.elementHandle());
      assert.match(await img.evaluate((el) => el.currentSrc), new RegExp('/faq/[a-z]+-' + suffix + '\\.webp$'), name + ' ' + id);
      assert.ok(await img.getAttribute('alt'), id + ' has alt text');
    }
    await page.locator('[data-k=faqback]').click();
    assert.equal(await page.locator('[data-k=faq]').count(), 1, name + ': back to Mehr');
    await page.locator('[data-k=faq]').click();
    await page.getByRole('button', { name: 'Bingo' }).click();
    await page.getByRole('button', { name: 'Mehr' }).click();
    assert.equal(await page.locator('details.qa').count(), 0, name + ': the tab bar leaves the help');
    await ctx.close();
  }
});

test('the help is reachable from the setup of a new bingo', async () => {
  const page = await device();
  await page.locator('[data-k=faqsetup]').click();
  assert.ok(await page.locator('details.qa').count() >= 15);
  assert.match(await page.locator('[data-k=faqback]').textContent(), /Einrichtung/);
  await page.locator('[data-k=faqback]').click();
  assert.equal(await page.locator('[data-k=go]').count(), 1, 'back in the setup');
});

test('a failed share saves the file and says why', async () => {
  const ctx = await browser.newContext({ acceptDownloads: true }), page = await ctx.newPage();
  await page.addInitScript(() => {
    navigator.canShare = () => true;
    navigator.share = () => Promise.reject(new DOMException('Permission denied', 'NotAllowedError'));
  });
  await page.goto(base + '/');
  await goals(page, 3);
  await page.evaluate(() => { board().started = true; S.setup = false; S.tab = 'mehr'; render(); });
  await page.locator('[data-k=sh]').click();
  const d = page.locator('dialog[open]');
  assert.match(await d.textContent(), /Teilen hat nicht geklappt.*NotAllowedError – Permission denied \(application\/json\)/);
  const [dl] = await Promise.all([page.waitForEvent('download'), d.getByRole('button', { name: 'Datei speichern' }).click()]);
  assert.match(dl.suggestedFilename(), /^goaltracker-.*\.json$/);
  await page.evaluate(() => { navigator.share = () => Promise.reject(new DOMException('', 'AbortError')); });
  let saved = false; page.on('download', () => { saved = true; });
  await page.locator('[data-k=sh]').click();
  await page.waitForTimeout(300);
  assert.equal(saved, false, 'cancelling the share menu saves nothing');
  await ctx.close();
});

test('on Android the export is shared as a text file, which Chrome accepts', async () => {
  const ctx = await browser.newContext({ userAgent: 'Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36' }), page = await ctx.newPage();
  await page.addInitScript(() => {
    // Like Chrome on Android: canShare says yes to everything, share refuses files outside its list.
    navigator.canShare = () => true;
    navigator.share = (d) => { window.shared = d.files.map((f) => f.name + ' ' + f.type); return /\.txt$/.test(d.files[0].name) ? Promise.resolve() : Promise.reject(new DOMException('Permission denied', 'NotAllowedError')); };
  });
  await page.goto(base + '/');
  await goals(page, 3);
  await page.evaluate(() => { board().started = true; S.setup = false; S.tab = 'mehr'; render(); });
  await page.locator('[data-k=sh]').click();
  await page.waitForFunction(() => window.shared);
  assert.match((await page.evaluate(() => window.shared))[0], /^goaltracker-.*\.txt text\/plain$/);
  assert.equal(await page.locator('dialog[open]').count(), 0, 'no error');
  // The shared text file imports like the JSON file.
  const text = await page.evaluate(() => exportText());
  const file = join(dir, 'export.txt'); writeFileSync(file, text);
  await pick(page, () => page.locator('[data-k=im]').click(), file);
  assert.doesNotMatch(await page.locator('dialog[open]').textContent(), /nicht erkannt|Fehler/i);
  await ctx.close();
});

test('another day can be chosen in the card on desktop and phone', async () => {
  for (const viewport of [{ width: 1280, height: 800 }, { width: 390, height: 844 }]) {
    const ctx = await browser.newContext({ viewport }), page = await ctx.newPage();
    await page.clock.setFixedTime(new Date('2027-03-10T12:00:00')); // on 1 January there is no other day
    await page.goto(base + '/');
    await goals(page, 1);
    await page.evaluate(() => { board().started = true; S.setup = false; render(); openCard(live(board())[0].id); });
    await page.locator('[data-k=danderer]').click();
    await page.locator('#tag').fill('2027-03-05');
    await page.locator('#tag').dispatchEvent('change');
    assert.doesNotMatch(await page.locator('body').innerText(), /\[object /);
    await page.locator('[data-k=add]').click();
    assert.deepEqual(await page.evaluate(() => Object.values(board().entries).map((e) => e.d)), ['2027-03-05'], `width ${viewport.width}`);
    await ctx.close();
  }
});

// Two counters and open one-off goals: three review cards.
const reviewBoard = (page) => page.evaluate(() => {
  const b = board(); b.started = true; S.setup = false;
  b.goals.g1aaaaaaaa = { id: 'g1aaaaaaaa', pos: 0, name: 'Laufen', unit: 'km', step: 5, target: 500, color: 0, icon: 'footprints', at: 1 };
  b.goals.g2aaaaaaaa = { id: 'g2aaaaaaaa', pos: 1, name: 'Sport', unit: '', step: 1, target: 80, color: 1, icon: 'dumbbell', at: 1 };
  for (let i = 0; i < 6; i++) b.goals['o' + i + 'aaaaaaaa'] = { id: 'o' + i + 'aaaaaaaa', pos: 2 + i, name: 'Einmal ' + i, unit: '', step: 1, target: 1, color: 2, icon: 'star', at: 1 };
  save(); S.tab = 'rueckblick'; S.rev = 0; render();
});
// A finger moving sideways over the card, as pointer events of type touch.
const wipe = (page, dx, at = '.week h2') => page.evaluate(({ dx, at }) => {
  const el = document.querySelector(at), r = el.getBoundingClientRect(), x = r.left + r.width / 2, y = r.top + r.height / 2;
  const ev = (type, px) => el.dispatchEvent(new PointerEvent(type, { bubbles: true, pointerId: 7, pointerType: 'touch', clientX: px, clientY: y }));
  ev('pointerdown', x); for (let i = 1; i <= 5; i++) ev('pointermove', x + dx * i / 5); ev('pointerup', x + dx);
}, { dx, at });

test('the review turns its cards by swiping, short moves and the last card stay', async () => {
  const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true }), page = await ctx.newPage();
  await page.goto(base + '/');
  await reviewBoard(page);
  const rev = () => page.evaluate(() => S.rev);
  await wipe(page, -120); assert.equal(await rev(), 1, 'left: next card');
  // The card sliding in and the card following the finger must not make the page wider: on Android the tab bar would jump.
  assert.equal(await page.evaluate(() => document.scrollingElement.scrollWidth), 390, 'no overflow while the next card slides in');
  assert.equal(await page.evaluate(() => {
    const el = document.querySelector('.week h2'), r = el.getBoundingClientRect(), x = r.left + 20, y = r.top + 10;
    const ev = (t, px) => el.dispatchEvent(new PointerEvent(t, { bubbles: true, pointerId: 9, pointerType: 'touch', clientX: px, clientY: y }));
    ev('pointerdown', x); ev('pointermove', x + 30); ev('pointermove', x + 60); const w = document.scrollingElement.scrollWidth; ev('pointercancel', x + 60); return w;
  }), 390, 'no overflow while dragging');
  await wipe(page, -40); assert.equal(await rev(), 1, 'a short move does not turn');
  await wipe(page, 120); assert.equal(await rev(), 0, 'right: previous card');
  await wipe(page, 120); assert.equal(await rev(), 0, 'nothing before the first card');
  await wipe(page, -120); await wipe(page, -120); assert.equal(await rev(), 2);
  await wipe(page, -120); assert.equal(await rev(), 2, 'the last card is only finished with the button');
  assert.equal(await page.evaluate(() => S.tab), 'rueckblick');
  // A swipe that ends on a button does not press it, a tap afterwards does.
  await wipe(page, 120, '[data-k=rn]'); assert.equal(await rev(), 1);
  await page.waitForTimeout(450);
  await page.locator('[data-k=rn]').click(); assert.equal(await rev(), 2);
  await ctx.close();
});

test('review cards fit the screen without scrolling', async () => {
  for (const [w, hh] of [[360, 640], [375, 667], [412, 790], [412, 870], [412, 925], [1280, 800], [1366, 650], [1440, 1000]]) {
    const ctx = await browser.newContext({ viewport: { width: w, height: hh }, isMobile: w < 900, hasTouch: w < 900 }), page = await ctx.newPage();
    await page.goto(base + '/');
    await reviewBoard(page);
    for (let k = 0; k < 3; k++) {
      const r = await page.evaluate((k) => {
        S.rev = k; render();
        // compact: no empty space that only fills the screen, at most padding and gaps.
        const c = document.querySelector('.week').getBoundingClientRect(), p = document.querySelector('.week .pair').getBoundingClientRect(), nav = document.querySelector('.nav');
        const navTop = getComputedStyle(nav).position === 'fixed' ? nav.getBoundingClientRect().top : innerHeight;
        return { over: document.scrollingElement.scrollHeight - innerHeight, buttons: p.bottom <= c.bottom, nav: c.bottom <= navTop, wide: Math.abs(c.width - document.querySelector('.wk').getBoundingClientRect().width) < 2, compact: c.height - (p.bottom - document.querySelector('.week h2').getBoundingClientRect().top) <= 70 };
      }, k);
      assert.deepEqual(r, { over: 0, buttons: true, nav: true, wide: true, compact: true }, w + 'x' + hh + ' card ' + (k + 1));
    }
    await ctx.close();
  }
});

test('the tab bar stays the same element on the phone and is not rebuilt', async () => {
  const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }), page = await ctx.newPage();
  await page.goto(base + '/');
  assert.equal(await page.locator('nav.nav').isVisible(), false, 'no tab bar in the setup of a new bingo');
  await goals(page, 3);
  await page.evaluate(() => { board().started = true; S.setup = false; render(); window.bar = document.querySelector('nav.nav'); });
  for (const tab of ['Rückblick', 'Mehr', 'Bingo']) {
    await page.locator('nav.nav').getByRole('button', { name: tab }).click();
    assert.equal(await page.locator('nav.nav [aria-current=page]').textContent(), tab);
  }
  await page.evaluate(() => { for (let i = 0; i < 5; i++) render(); });
  assert.equal(await page.evaluate(() => document.querySelectorAll('nav.nav').length === 1 && document.querySelector('nav.nav') === window.bar && window.bar.parentNode === document.body), true);
  await ctx.close();
  const pc = await browser.newContext({ viewport: { width: 1280, height: 800 } }), p2 = await pc.newPage();
  await p2.goto(base + '/'); await goals(p2, 3);
  await p2.evaluate(() => { board().started = true; S.setup = false; render(); });
  assert.equal(await p2.evaluate(() => !!document.querySelector('.top-pc nav.nav')), true, 'on the desktop the bar sits in the header');
  await p2.setViewportSize({ width: 390, height: 844 });
  await p2.waitForFunction(() => document.querySelector('nav.nav').parentNode === document.body);
  await pc.close();
});

// A started board with n goals, the first q of them in the quick list.
const quickBoard = (page, n, q) => page.evaluate(([n, q]) => {
  const b = board();
  slotsOf(b).slice(0, n).forEach((p, i) => { const id = 'goal' + String(i).padStart(2, '0') + 'aa'; b.goals[id] = { id, pos: p, name: 'Ziel ' + i, unit: '', step: 1, target: 10, color: i % 6, icon: 'star', at: Date.now() }; });
  b.quick = Object.keys(b.goals).slice(0, q); b.quickAt = Date.now(); b.started = true; S.setup = false; save(); render();
}, [n, q]);
const listState = (page) => page.evaluate(() => {
  const el = document.querySelector('.rows'), r = el.getBoundingClientRect(), nav = document.querySelector('.nav').getBoundingClientRect(), page = document.documentElement;
  return { rows: el.children.length, inner: el.scrollHeight - el.clientHeight > 1 && getComputedStyle(el).overflowY === 'auto', page: page.scrollHeight - innerHeight > 1, top: el.scrollTop, more: el.classList.contains('dn'), less: el.classList.contains('up'), aboveNav: r.bottom <= nav.top, onScreen: r.bottom <= innerHeight };
});

test('the quick list takes eight goals, the ninth is refused', async () => {
  const page = await device();
  await quickBoard(page, 9, 7);
  const open = (i) => page.evaluate((i) => { const g = board().goals[`goal0${i}aa`]; openEdit(g.pos, g); }, i);
  await open(7);
  await page.locator('[data-k=qk]').check();
  await page.locator('[data-k=save]').click();
  assert.equal(await page.evaluate(() => board().quick.length), 8);
  await open(8);
  assert.equal(await page.locator('[data-k=qk]').isDisabled(), true);
  assert.match(await page.locator('.check').textContent(), /Schnellleiste ist voll \(8 Ziele\)/);
  await page.reload();
  assert.equal(await page.evaluate(() => board().quick.length), 8, 'clean() keeps all eight');
  assert.equal(await page.evaluate(() => { const b = board(); return clean({ boards: { [b.year]: { ...b, quick: Object.keys(b.goals) } } }).boards[b.year].quick.length; }), 8, 'clean() cuts a longer list');
});

test('on the phone only the quick list scrolls and stays in place after an entry', async () => {
  const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }), page = await ctx.newPage();
  await page.goto(base + '/');
  await quickBoard(page, 9, 3);
  let s = await listState(page);
  assert.deepEqual([s.inner, s.page, s.more], [false, false, false], 'three goals fit without scrolling');
  await quickBoard(page, 9, 8);
  s = await listState(page);
  assert.deepEqual(s, { rows: 8, inner: true, page: false, top: 0, more: true, less: false, aboveNav: true, onScreen: true });
  await page.evaluate(() => { const el = document.querySelector('.rows'); el.scrollTop = el.scrollHeight; });
  await page.waitForFunction(() => document.querySelector('.rows.up:not(.dn)'));
  const before = (await listState(page)).top;
  await page.locator('[data-k=qgoal07aa]').click();
  s = await listState(page);
  assert.equal(await page.evaluate(() => countOf(board(), 'goal07aa')), 1);
  assert.equal(s.top, before, 'the list keeps its position');
  assert.deepEqual([s.more, s.less], [false, true]);
  await ctx.close();
});

test('on a small phone the whole page scrolls, also after turning the device', async () => {
  const ctx = await browser.newContext({ viewport: { width: 375, height: 667 }, isMobile: true, hasTouch: true }), page = await ctx.newPage();
  await page.goto(base + '/');
  await quickBoard(page, 9, 8);
  let s = await listState(page);
  assert.deepEqual([s.inner, s.page, s.more], [false, true, false]);
  await page.evaluate(() => scrollTo(0, 1e5));
  assert.equal((await listState(page)).aboveNav, true, 'the last row can be reached above the tab bar');
  await page.setViewportSize({ width: 390, height: 844 });
  await page.waitForFunction(() => document.querySelector('.rows.scroll'));
  s = await listState(page);
  assert.deepEqual([s.inner, s.page], [true, false]);
  await ctx.close();
});

test('on the desktop the quick list scrolls only in a low window', async () => {
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 900 } }), page = await ctx.newPage();
  await page.goto(base + '/');
  await quickBoard(page, 9, 8);
  let s = await listState(page);
  assert.deepEqual([s.rows, s.inner, s.page, s.more], [8, false, false, false]);
  await page.setViewportSize({ width: 1280, height: 620 });
  await page.waitForFunction(() => document.querySelector('.rows.dn'));
  s = await listState(page);
  assert.deepEqual([s.inner, s.page, s.onScreen], [true, false, true]);
  await page.mouse.move(1000, 400);
  await page.mouse.wheel(0, 2000);
  await page.waitForFunction(() => document.querySelector('.rows.up:not(.dn)'));
  const before = (await listState(page)).top;
  await page.locator('[data-k=ogoal07aa]').click();
  await page.locator('[data-k=cx]').click();
  assert.equal((await listState(page)).top, before, 'closing a card returns to the same position');
  await ctx.close();
});

test('a broken quick list is cleaned before it is cut to eight', async () => {
  const page = await device();
  await quickBoard(page, 10, 0);
  const res = await page.evaluate(() => {
    const b = JSON.parse(JSON.stringify(board())), ids = Object.keys(b.goals), read = (quick) => clean({ boards: { [b.year]: { ...b, quick } } }).boards[b.year].quick;
    b.goals[ids[0]] = { id: ids[0], gone: true, at: Date.now() };
    return { ids, mixed: read([ids[0], 'constructor', ids[1], ids[1], ids[1], null, 7, {}, ...ids.slice(2)]), junk: [null, 5, 'goal01aa', { 0: ids[1] }].map(read) };
  });
  assert.deepEqual(res.mixed, res.ids.slice(1, 9), 'deleted, unknown and repeated goals take no place');
  assert.deepEqual(res.junk, [[], [], [], []]);
});

test('a template carries a long quick list', async () => {
  const page = await device();
  await quickBoard(page, 9, 8);
  assert.equal(await page.evaluate(() => readTemplate(JSON.parse(templateText(board()))).quick.length), 8);
});

test('turning the phone to landscape and back keeps the position in the quick list', async () => {
  const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }), page = await ctx.newPage();
  await page.goto(base + '/');
  await quickBoard(page, 9, 8);
  await page.evaluate(() => { document.querySelector('.rows').scrollTop = 120; });
  await page.waitForFunction(() => S.rows === 120);
  await page.setViewportSize({ width: 844, height: 390 });
  await page.waitForFunction(() => !document.querySelector('.rows.scroll'));
  await page.waitForTimeout(200); // a late scroll event must not reset the position
  const s = await listState(page);
  assert.deepEqual([s.inner, s.page], [false, true]);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.waitForFunction(() => document.querySelector('.rows.scroll'));
  assert.equal((await listState(page)).top, 120);
  await ctx.close();
});

test('the scroll rules leave the dialog for a full bingo alone', async () => {
  const page = await device();
  await quickBoard(page, 9, 0);
  await page.evaluate(() => { showWin(); render(); });
  assert.equal(await page.locator('dialog.win .rows').getAttribute('class'), 'rows');
});

test('a dialog opened right after another one stays open', async () => {
  const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }), page = await ctx.newPage();
  await page.goto(base + '/');
  await quickBoard(page, 2, 0);
  // The browser reports the close of the first dialog only after the second one is open.
  await page.evaluate(() => { const [x, y] = live(board()); openEdit(x.pos, x); endEdit(); openEdit(y.pos, y); });
  await page.waitForTimeout(300);
  assert.equal(await page.locator('dialog[open] #zname').count(), 1, 'goal editor');
  assert.equal(await page.locator('#zname').inputValue(), 'Ziel 1');
  await page.evaluate(() => endEdit());
  await page.waitForTimeout(300);
  await page.evaluate(() => { const [x, y] = live(board()); openCard(x.id); closeCard(); openCard(y.id); });
  await page.waitForTimeout(300);
  assert.equal(await page.locator('dialog[open]').getAttribute('aria-label', { timeout: 2000 }), 'Ziel 1', 'goal card');
  await ctx.close();
});
