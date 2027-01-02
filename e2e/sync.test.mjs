// Browser tests for the sync in web/index.html: key derivation, encryption, merging, conflicts,
// error handling and the threats T2, T4 and T7 from docs/threat-model.md.
// Run with: npm run e2e (builds the Go server and starts one per test).
import { test, before, after, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { mkdtempSync, readFileSync, writeFileSync, rmSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { chromium } from 'playwright';
import jsQR from 'jsqr';

const root = new URL('..', import.meta.url).pathname;
const vectors = JSON.parse(readFileSync(join(root, 'internal/tokens/testdata/vectors.json'), 'utf8'));
const [TEST, OTHER, UNLISTED] = vectors; // UNLISTED is not in the token file: the server answers 401

let dir, bin, browser, srv, base;

before(async () => {
  dir = mkdtempSync(join(tmpdir(), 'gt-e2e-'));
  bin = join(dir, 'goaltracker');
  execFileSync('go', ['build', '-o', bin, './cmd/goaltracker'], { cwd: root, stdio: 'inherit' });
  writeFileSync(join(dir, 'tokens.txt'), `${TEST.hash}  Test\n${OTHER.hash}  Zweiter\n`);
  browser = await chromium.launch();
});
after(async () => { await browser?.close(); rmSync(dir, { recursive: true, force: true }); });

const freePort = () => new Promise((ok) => { const s = createServer().listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => ok(p)); }); });
beforeEach(async () => {
  const port = await freePort(), db = join(dir, `db-${port}.sqlite`);
  srv = spawn(bin, [], { env: { ...process.env, GOALTRACKER_PORT: String(port), GOALTRACKER_DB_PATH: db, GOALTRACKER_TOKENS_FILE: join(dir, 'tokens.txt') }, stdio: ['ignore', 'ignore', 'pipe'] });
  srv.logs = ''; srv.stderr.on('data', (d) => { srv.logs += d; });
  base = `http://127.0.0.1:${port}`;
  for (let i = 0; i < 100; i++) { try { if ((await fetch(base + '/api/health')).ok) return; } catch { /* not up yet */ } await new Promise((r) => setTimeout(r, 50)); }
  throw new Error('server did not start: ' + srv.logs);
});
afterEach(() => { srv.kill(); });

// One device: a fresh browser context with its own localStorage.
async function device() { const ctx = await browser.newContext(); const page = await ctx.newPage(); await page.goto(base + '/'); return page; }
async function seed(page, name, n) {
  await page.evaluate(({ name, n }) => {
    const y = thisYear(); S.year = y; S.setup = false; db.boards[y] = newBoard(y); const b = db.boards[y]; b.started = true;
    b.goals.goal01aa = { id: 'goal01aa', pos: 0, name, unit: '', step: 1, target: 50, color: 0, icon: 'star', at: Date.now() };
    save(); for (let i = 0; i < n; i++) addEntry('goal01aa', today()); render();
  }, { name, n });
}
const add = (page, n) => page.evaluate((n) => { for (let i = 0; i < n; i++) addEntry('goal01aa', today()); }, n);
const count = (page) => page.evaluate(() => Object.values(board().entries).filter((e) => !e.gone).length);
const ids = (page) => page.evaluate(() => Object.keys(board().entries).sort().join());
// Runs one sync to the end, independent of timers the app has started itself.
const sync = (page) => page.evaluate(async () => {
  const idle = async () => { while (SY.busy) await new Promise((r) => setTimeout(r, 20)); };
  await idle(); clearTimeout(SY.timer); SY.pending = false; await syncNow(); await idle(); return SY.st;
});
async function connect(page, token) {
  await page.evaluate((t) => { location.hash = 'sync=' + t; }, token);
  await page.locator('dialog[open]').getByRole('button', { name: 'Verbinden' }).click();
  await page.waitForFunction(() => !SY.busy && SY.st !== '' && SY.st !== 'busy');
}
const serverGet = (v) => fetch(base + '/api/v1/store', { headers: { Authorization: 'Bearer ' + v.bearer } });

test('key derivation and AES-GCM match the shared vectors', async () => {
  const page = await device();
  const res = await page.evaluate(async (vs) => {
    const un64 = (s) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));
    const out = [];
    for (const v of vs) {
      const k = await deriveKeys(v.token);
      const plain = new TextDecoder().decode(await aesOpen(k.enc, un64(v.blob)));
      const bad = un64(v.blob); bad[bad.length - 1] ^= 1;
      const tampered = await aesOpen(k.enc, bad).then(() => 'opened', () => 'refused');
      const a = await aesSeal(k.enc, TE.encode('x')), b = await aesSeal(k.enc, TE.encode('x'));
      const back = new TextDecoder().decode(await aesOpen(k.enc, a));
      out.push({ bearer: k.bearer, plain, tampered, ivDiffers: a.slice(1, 13).join() !== b.slice(1, 13).join(), back, version: a[0], len: a.length });
    }
    return out;
  }, vectors);
  res.forEach((r, i) => {
    assert.equal(r.bearer, vectors[i].bearer);
    assert.equal(r.plain, vectors[i].plain);
    assert.equal(r.tampered, 'refused');
    assert.ok(r.ivDiffers, 'every encryption needs a fresh IV');
    assert.equal(r.back, 'x'); assert.equal(r.version, 1); assert.equal(r.len, 1 + 12 + 1 + 16);
  });
});

// T2: the token only lives in the fragment, leaves the address bar at once and never reaches the server.
test('link setup keeps the token out of every request', async () => {
  const ctx = await browser.newContext(), page = await ctx.newPage(), seen = [];
  page.on('request', async (r) => { seen.push({ url: r.url().split('#')[0], headers: await r.allHeaders(), body: r.postDataBuffer() }); });
  await page.goto(base + '/#sync=' + TEST.token);
  assert.equal(await page.evaluate(() => location.href), base + '/');
  const dialog = await page.locator('dialog[open]').textContent();
  assert.match(dialog, /Jeder mit diesem Schlüssel kann dein Bingo lesen und ändern, auch die Person, von der du den Link oder den Schlüssel hast\. Verbinde nur, wenn du ihr vertraust\./);
  await page.locator('dialog[open]').getByRole('button', { name: 'Verbinden' }).click();
  await page.waitForFunction(() => SY.st === 'ok');
  assert.equal((await serverGet(TEST)).status, 200);
  assert.ok(seen.some((s) => s.headers.authorization === 'Bearer ' + TEST.bearer));
  for (const s of seen) {
    const all = s.url + JSON.stringify(s.headers) + (s.body ? s.body.toString('latin1') : '');
    assert.ok(!all.includes(TEST.token) && !all.includes(TEST.token.replace(/-/g, '')), 'token sent in ' + s.url);
    assert.ok(!s.url.includes(TEST.bearer), 'bearer in URL ' + s.url);
  }
  assert.equal(await page.evaluate(() => location.hash), '');
  assert.ok(!srv.logs.includes(TEST.token) && !srv.logs.includes(TEST.bearer));
});

test('two devices merge offline changes without duplicates', async () => {
  const a = await device(), b = await device();
  await seed(a, 'Laufen', 3);
  await connect(a, TEST.token);
  await connect(b, TEST.token);
  assert.equal(await count(b), 3, 'second device gets the board');
  await a.context().setOffline(true); await b.context().setOffline(true);
  await add(a, 2); await add(b, 4);
  assert.equal(await sync(a), 'offline');
  assert.match(await a.evaluate(() => syncText()), /nicht erreichbar/);
  await a.context().setOffline(false); await b.context().setOffline(false);
  assert.equal(await sync(a), 'ok'); assert.equal(await sync(b), 'ok'); assert.equal(await sync(a), 'ok');
  assert.equal(await count(a), 9); assert.equal(await count(b), 9);
  assert.equal(await ids(a), await ids(b));
});

// T9 in the browser: a write on an old revision gets 412, the app reloads, merges and uploads again.
test('412 leads to reload, merge and a second upload', async () => {
  const a = await device(), b = await device();
  await seed(a, 'Lesen', 1);
  await connect(a, TEST.token); await connect(b, TEST.token);
  await add(a, 2); await add(b, 3);
  const codes = []; let held = false;
  a.on('response', (r) => { if (r.url().endsWith('/api/v1/store')) codes.push(r.request().method() + ' ' + r.status()); });
  await a.route('**/api/v1/store', async (route) => {
    if (route.request().method() === 'PUT' && !held) { held = true; assert.equal(await sync(b), 'ok'); }
    await route.continue();
  });
  assert.equal(await sync(a), 'ok');
  assert.ok(codes.includes('PUT 412'), codes.join());
  assert.equal(await sync(b), 'ok');
  assert.equal(await count(a), 6); assert.equal(await count(b), 6);
  assert.equal(await ids(a), await ids(b));
});

test('after DELETE the next device creates the state again with If-None-Match', async () => {
  const a = await device(), b = await device();
  await seed(a, 'Schwimmen', 2);
  await connect(a, TEST.token); await connect(b, TEST.token);
  await a.evaluate(() => { S.tab = 'mehr'; render(); });
  await a.getByRole('button', { name: 'Server-Speicherung beenden' }).click();
  await a.locator('dialog[open]').getByRole('button', { name: 'Stand auf dem Server löschen' }).click();
  await a.waitForFunction(() => !SY.t);
  assert.equal((await serverGet(TEST)).status, 404);
  assert.equal(await count(a), 2, 'local data stays');
  const puts = [];
  b.on('request', (r) => { if (r.method() === 'PUT') puts.push(r.headers()['if-none-match']); });
  await add(b, 1);
  assert.equal(await sync(b), 'ok');
  assert.deepEqual(puts, ['*']);
  assert.equal((await serverGet(TEST)).status, 200);
});

test('401 means the key is not accepted, 429 only means later', async () => {
  const a = await device();
  await seed(a, 'Gitarre', 1);
  await connect(a, UNLISTED.token);
  assert.equal(await a.evaluate(() => SY.st), 'invalid');
  assert.match(await a.evaluate(() => syncText()), /nimmt diesen Schlüssel nicht an/);
  const b = await device();
  await seed(b, 'Gitarre', 1);
  await b.route('**/api/v1/store', (route) => route.fulfill({ status: 429, headers: { 'Retry-After': '60' }, contentType: 'application/json', body: '{"error":"too many failed attempts"}' }));
  await connect(b, TEST.token);
  assert.equal(await b.evaluate(() => SY.st), 'pause');
  const text = await b.evaluate(() => syncText());
  assert.match(text, /später noch einmal/);
  assert.doesNotMatch(text, /Schlüssel|gesperrt/);
  assert.equal(await b.evaluate(() => SY.t), TEST.token, 'the key stays after 429');
  assert.ok(await b.evaluate(() => SY.pending === false && !!SY.timer), 'a retry is scheduled');
  // During the pause neither changes nor returning to the app ask the server before Retry-After.
  let asked = 0;
  b.on('request', (r) => { if (r.url().endsWith('/api/v1/store')) asked++; });
  await add(b, 1);
  await b.evaluate(() => { syncSoon(0); window.dispatchEvent(new Event('online')); document.dispatchEvent(new Event('visibilitychange')); });
  await b.waitForTimeout(3600);
  assert.equal(asked, 0, 'no request during the pause');
  await b.getByRole('button', { name: 'Jetzt abgleichen' }).click();
  await b.waitForFunction(() => !SY.busy && SY.st === 'pause');
  assert.ok(asked > 0, 'the button may ask earlier');
});

test('undo after an import also holds with sync', async () => {
  const a = await device();
  await seed(a, 'Malen', 2);
  await connect(a, TEST.token);
  const importMore = () => a.evaluate(async () => {
    const data = JSON.parse(exportText()), b = data.boards[thisYear()];
    for (const id of ['imp001aa', 'imp002aa']) b.entries[id] = { id, g: 'goal01aa', d: today(), n: 'Import', m: 1, at: Date.now() };
    const done = importFile(new File([JSON.stringify(data)], 'x.json'));
    await new Promise((r) => setTimeout(r, 100));
    [...document.querySelectorAll('dialog[open] button')].find((x) => x.textContent === 'Zusammenführen').click();
    await done;
  });
  await importMore();
  assert.equal(await count(a), 4);
  await sync(a);
  await a.locator('.toast').getByRole('button', { name: 'Rückgängig' }).click();
  assert.equal(await count(a), 2);
  assert.equal(await sync(a), 'ok');
  assert.equal(await count(a), 2, 'the sync must not bring the import back');
  const b = await device();
  await connect(b, TEST.token);
  assert.equal(await count(b), 2, 'the server never saw the import');
  await importMore();
  await a.evaluate(() => { SY.hold = 0; });
  assert.equal(await sync(a), 'ok');
  assert.equal(await sync(b), 'ok');
  assert.equal(await count(b), 4, 'without undo the import reaches the server');
});

test('a state from a newer version is neither taken nor overwritten', async () => {
  const a = await device();
  await seed(a, 'Singen', 2);
  await connect(a, TEST.token);
  const blob = await a.evaluate(async () => {
    const k = await deriveKeys(SY.t), y = thisYear();
    const future = { app: 'goaltracker', v: STATE_V + 1, boards: { [y]: Object.assign(newBoard(y), { started: true, title: 'Von morgen' }) }, reminders: { daily: '08:00' } };
    return Array.from(await aesSeal(k.enc, await gzip(TE.encode(JSON.stringify(future)))));
  });
  const puts = [];
  await a.route('**/api/v1/store', (route) => {
    if (route.request().method() === 'PUT') { puts.push(1); return route.continue(); }
    return route.fulfill({ status: 200, headers: { ETag: '"7"' }, contentType: 'application/octet-stream', body: Buffer.from(blob) });
  });
  await add(a, 1);
  assert.equal(await sync(a), 'old');
  assert.equal(puts.length, 0);
  assert.equal(await count(a), 3);
  assert.equal(await a.evaluate(() => board().title), 'Mein ' + new Date().getFullYear());
  assert.match(await a.evaluate(() => syncText()), /Bitte lade die Seite neu, dein Goaltracker ist veraltet/);
});

test('changing the key during a sync ends it without a false error', async () => {
  const a = await device();
  await seed(a, 'Nähen', 1);
  await connect(a, TEST.token);
  await a.route('**/api/v1/store', async (route) => { await new Promise((r) => setTimeout(r, 400)); await route.continue(); });
  const st = await a.evaluate(async (other) => {
    clearTimeout(SY.timer); const run = syncNow();
    await new Promise((r) => setTimeout(r, 100));
    SY.t = other; SY.keys = null; syncSave();
    await run;
    return SY.st;
  }, OTHER.token);
  assert.notEqual(st, 'broken');
  assert.equal(await sync(a), 'ok', 'the new key syncs normally');
  assert.equal((await serverGet(OTHER)).status, 200);
});

// T4: a manipulated blob is refused, the local state stays and nothing gets overwritten.
test('a manipulated state on the server is refused', async () => {
  const a = await device();
  await seed(a, 'Yoga', 2);
  await connect(a, TEST.token);
  await add(a, 1);
  const puts = [];
  await a.route('**/api/v1/store', async (route) => {
    if (route.request().method() === 'PUT') { puts.push(1); return route.continue(); }
    const res = await route.fetch(), body = Buffer.from(await res.body());
    body[body.length - 1] ^= 1;
    await route.fulfill({ response: res, body });
  });
  assert.equal(await sync(a), 'broken');
  assert.equal(puts.length, 0, 'nothing uploaded over the unreadable state');
  assert.equal(await count(a), 3);
  assert.match(await a.evaluate(() => syncText()), /lässt sich mit diesem Schlüssel nicht lesen/);
});

// T7: goal names are never interpreted as HTML, and the CSP blocks scripts added later.
test('goal names do not run as HTML and injected scripts are blocked', async () => {
  const a = await device();
  await seed(a, '<img src=x onerror="window.__xss=1">', 1);
  await a.evaluate(() => { openCard('goal01aa'); });
  await a.waitForTimeout(300);
  assert.equal(await a.evaluate(() => window.__xss), undefined);
  assert.ok(await a.evaluate(() => document.getElementById('app').textContent.includes('<img src=x onerror="window.__xss=1">')), 'name shown as text');
  assert.equal(await a.evaluate(() => document.querySelectorAll('#app img[src="x"]').length), 0);
  const csp = (await a.request.get(base + '/')).headers()['content-security-policy'];
  assert.match(csp, /script-src 'sha256-[A-Za-z0-9+/]+=*' 'self';/);
  await a.evaluate(() => { const s = document.createElement('script'); s.textContent = 'window.__inj = 1'; document.body.append(s); });
  await a.waitForTimeout(100);
  assert.equal(await a.evaluate(() => window.__inj), undefined);
});

test('the QR code decodes to the link', async () => {
  const a = await device();
  for (const text of ['x', base + '/#sync=' + TEST.token, 'https://gt.tim.j6n.eu/#sync=' + OTHER.token, 'a'.repeat(150), 'ü'.repeat(100)]) {
    const m = await a.evaluate((t) => qrMatrix(t), text), q = 4, s = 4, n = (m.length + 2 * q) * s;
    const px = new Uint8ClampedArray(n * n * 4).fill(255);
    m.forEach((row, y) => row.forEach((dark, x) => {
      if (!dark) return;
      for (let dy = 0; dy < s; dy++) for (let dx = 0; dx < s; dx++) { const i = (((y + q) * s + dy) * n + (x + q) * s + dx) * 4; px[i] = px[i + 1] = px[i + 2] = 0; }
    }));
    const r = jsQR(px, n, n);
    assert.ok(r, 'no QR code found for ' + text.slice(0, 20));
    assert.equal(r.data, text);
  }
  await seed(a, 'Tanzen', 0);
  await connect(a, TEST.token);
  await a.getByRole('button', { name: 'Schlüssel für ein anderes Gerät' }).click();
  assert.ok(await a.locator('dialog[open] .qr svg path').isVisible());
  assert.equal(await a.locator('dialog[open] .keytxt').textContent(), TEST.token);
});

test('the sync section only appears when the server answers', async () => {
  const ctx = await browser.newContext(), page = await ctx.newPage();
  await page.route('**/api/health', (route) => route.abort());
  await page.goto(base + '/');
  await seed(page, 'Kochen', 0);
  await page.evaluate(() => { S.tab = 'mehr'; render(); });
  assert.equal(await page.getByRole('heading', { name: 'Server-Speicherung' }).count(), 0);
  const p2 = await device();
  await seed(p2, 'Kochen', 0);
  await p2.evaluate(() => { S.tab = 'mehr'; render(); });
  await p2.getByLabel('Schlüssel oder Link').fill('Hier: ' + base + '/#sync=' + OTHER.token);
  await p2.getByRole('button', { name: 'Verbinden', exact: true }).click();
  await p2.locator('dialog[open]').getByRole('button', { name: 'Verbinden' }).click();
  await p2.waitForFunction(() => SY.st === 'ok');
  assert.equal((await serverGet(OTHER)).status, 200);
});

test('a long quick list reaches the other device and survives its changes', async () => {
  const a = await device(), b = await device();
  await seed(a, 'Laufen', 1);
  await a.evaluate(() => {
    const bo = board(), t = Date.now();
    for (let i = 2; i <= 8; i++) { const id = `goal0${i}aa`; bo.goals[id] = { id, pos: i, name: 'Ziel ' + i, unit: '', step: 1, target: 10, color: 0, icon: 'star', at: t }; }
    bo.quick = Object.keys(bo.goals); bo.quickAt = t; touch(); render();
  });
  await connect(a, TEST.token);
  await connect(b, TEST.token);
  const quick = (page) => page.evaluate(() => board().quick);
  const all = await quick(a);
  assert.equal(all.length, 8);
  assert.deepEqual(await quick(b), all);
  await add(b, 1);
  assert.equal(await sync(b), 'ok');
  assert.equal(await sync(a), 'ok');
  assert.deepEqual(await quick(a), all);
  assert.equal(await count(a), 2);
});

test('quick lists with the same time end up equal on both devices', async () => {
  const a = await device(), b = await device();
  await seed(a, 'Laufen', 1);
  await a.evaluate(() => {
    const bo = board(), t = Date.now();
    for (let i = 2; i <= 8; i++) { const id = `goal0${i}aa`; bo.goals[id] = { id, pos: i, name: 'Ziel ' + i, unit: '', step: 1, target: 10, color: 0, icon: 'star', at: t }; }
    bo.quick = Object.keys(bo.goals); bo.quickAt = t; touch(); render();
  });
  await connect(a, TEST.token);
  await connect(b, TEST.token);
  const quick = (page) => page.evaluate(() => board().quick), all = await quick(a);
  // An old page in a second tab cuts the list to three and leaves quickAt as it was.
  await b.evaluate(() => { board().quick = board().quick.slice(0, 3); save(); });
  await add(b, 1);
  await sync(b); await sync(a); await sync(b);
  assert.deepEqual(await quick(a), all);
  assert.deepEqual(await quick(b), all);
  // Same time and length, different order: the result must not depend on who merges.
  const both = await a.evaluate(() => {
    const copy = () => JSON.parse(JSON.stringify(board())), x = copy(), y = copy(); y.quick.reverse();
    const x2 = JSON.parse(JSON.stringify(x)), y2 = JSON.parse(JSON.stringify(y));
    mergeBoard(x, y); mergeBoard(y2, x2); return [x.quick, y2.quick];
  });
  assert.deepEqual(both[0], both[1]);
  // Changes on both devices at once: the later one wins everywhere.
  await a.evaluate(() => { const q = board(); q.quick = q.quick.slice(0, 2); q.quickAt = Date.now() + 1000; touch(); });
  await b.evaluate(() => { const q = board(); q.quick = q.quick.slice(3, 8); q.quickAt = Date.now() + 5000; touch(); });
  await sync(a); await sync(b); await sync(a);
  assert.deepEqual(await quick(a), all.slice(3, 8));
  assert.deepEqual(await quick(b), all.slice(3, 8));
});
