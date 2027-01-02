// Creates the screenshots for "Fragen und Antworten" in web/faq/ from a test installation:
// a local server with the test token from secrets.local/tokens.txt, a fresh database and a demo bingo.
// Every picture exists twice, for phones (-phone.webp) and large screens (-desktop.webp).
// Run with: npm run faq-shots
import { execFileSync, spawn } from 'node:child_process';
import { existsSync, mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { chromium } from 'playwright';

const root = new URL('..', import.meta.url).pathname;
const out = join(root, 'web/faq');
const TOKEN = '00000000-0000-4000-8000-000000000000'; // test token, valid only without GOALTRACKER_HOST
const NOW = new Date('2027-03-17T10:00:00+01:00');

const NAMES = ['einrichten', 'ziel', 'eintragen', 'schnell', 'rueckblick', 'sichern', 'vorlage', 'bild', 'server', 'schluessel'];
const KINDS = ['phone', 'desktop'];
// go:embed needs the files before the build. On the first run they start out empty.
mkdirSync(out, { recursive: true });
for (const n of NAMES) for (const k of KINDS) if (!existsSync(join(out, `${n}-${k}.webp`))) writeFileSync(join(out, `${n}-${k}.webp`), '');

const dir = mkdtempSync(join(tmpdir(), 'gt-faq-'));
const bin = join(dir, 'goaltracker');
execFileSync('go', ['build', '-o', bin, './cmd/goaltracker'], { cwd: root, stdio: 'inherit' });
const port = await new Promise((ok) => { const s = createServer().listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => ok(p)); }); });
const srv = spawn(bin, [], { env: { ...process.env, GOALTRACKER_PORT: String(port), GOALTRACKER_DB_PATH: join(dir, 'faq.db'), GOALTRACKER_TOKENS_FILE: join(root, 'secrets.local/tokens.txt') }, stdio: 'ignore' });
const base = `http://127.0.0.1:${port}/`;
for (let i = 0; i < 100; i++) { try { if ((await fetch(base + 'api/health')).ok) break; } catch { /* not up yet */ } await new Promise((r) => setTimeout(r, 50)); }

// The demo bingo: 24 goals, entries from January to the fixed date, the weeks reviewed.
function seed() {
  const G = [
    ['Laufen', 'footprints', 'km', 5, 500], ['Sport', 'dumbbell', '', 1, 80], ['Bücher lesen', 'book-open', '', 1, 24], ['Roadtrip Norwegen', 'car', '', 1, 1],
    ['Gitarre üben', 'guitar', '', 1, 50], ['Spanisch lernen', 'languages', '', 1, 100], ['Wandern', 'mountain', '', 1, 12], ['Sparen', 'piggy-bank', '€', 50, 1200],
    ['Konzert', 'music', '', 1, 1], ['Radfahren', 'bike', 'km', 10, 1000], ['Neue Rezepte', 'cooking-pot', '', 1, 20], ['Freunde treffen', 'users', '', 1, 40],
    null,
    ['Museum', 'landmark', '', 1, 6], ['Zelten', 'tent', '', 1, 1], ['Früh aufstehen', 'sunrise', '', 1, 60], ['Schwimmen', 'waves', '', 1, 30],
    ['Fotobuch', 'camera', '', 1, 1], ['Garten', 'sprout', '', 1, 15], ['Briefe schreiben', 'mail', '', 1, 12], ['Theater', 'drama', '', 1, 4],
    ['Handyfreier Tag', 'smartphone', '', 1, 52], ['Schal stricken', 'knitting', '', 1, 1], ['Aufräumen', 'broom-sparkles', '', 1, 12], ['Kino', 'clapperboard', '', 1, 10],
  ];
  const share = [0.24, 0.3, 0.25, 0, 0.36, 0.28, 0.17, 0.33, 1, 0.12, 0.3, 0.27, 0, 1, 0, 0.35, 0.2, 0, 0.13, 0.33, 0.5, 0.25, 0, 0.33, 0.4];
  let r = 7; const rnd = () => ((r = (r * 16807) % 2147483647) / 2147483647);
  const y = 2027, b = newBoard(y), t = Date.now(), last = today();
  b.title = 'Mein 2027'; b.titleAt = t; b.started = true; b.born = new Date(y, 0, 1).getTime();
  G.forEach((g, pos) => {
    if (!g) return;
    const [name, icon, unit, step, target] = g, id = 'demo' + String(pos).padStart(2, '0') + 'aa';
    b.goals[id] = { id, pos, name, icon, unit, step, target, color: pos % 6, at: t };
    const want = Math.round(target * share[pos]);
    if (target === 1) { if (want) b.entries['e' + id] = { id: 'e' + id, g: id, d: y + '-02-21', n: pos === 8 ? 'Mit Lena in Hamburg' : '', m: 1, at: t }; return; }
    let sum = 0, k = 0;
    while (sum < want) {
      const d = add(y + '-01-01', Math.floor(rnd() * 75)), m = unit ? Math.min(want - sum, step * (1 + Math.floor(rnd() * 3))) : 1;
      if (d > last) continue;
      const eid = 'x' + String(pos).padStart(2, '0') + String(k++).padStart(4, '0');
      b.entries[eid] = { id: eid, g: id, d, n: k === 1 && pos === 0 ? 'Runde am See' : '', m, at: t };
      sum += m;
    }
  });
  b.quick = ['demo00aa', 'demo01aa', 'demo05aa', 'demo07aa', 'demo02aa', 'demo04aa']; b.quickAt = t;
  for (let w = monday(y + '-01-04'); w < monday(last); w = add(w, 7)) b.weeks[w] = t;
  db.boards = { [y]: b }; db.lastExport = t - 3 * 864e5; db.changed = 0; save();
}

const shots = [
  // Shown before the first entry, so size and free cells can be changed. Only in memory: the next reload brings the entries back.
  ['einrichten', async (p) => { await p.evaluate(() => { const b = board(); b.entries = {}; b.started = false; S.setup = true; render(); scrollTo(0, 0); }); }],
  ['ziel', async (p) => { await p.evaluate(() => { const g = board().goals.demo00aa; openEdit(g.pos, g); }); }],
  ['eintragen', async (p) => { await p.evaluate(() => openCard('demo00aa')); }],
  ['schnell', async (p, pc) => { if (!pc) await p.evaluate(() => { const e = document.querySelector('h2.sub'); scrollTo(0, e.getBoundingClientRect().top + scrollY - 330); }); }],
  ['rueckblick', async (p) => { await p.evaluate(() => { S.tab = 'rueckblick'; render(); scrollTo(0, 0); }); }],
  ['sichern', async (p) => { await more(p, 'Übertragen und sichern'); }],
  ['vorlage', async (p) => { await more(p, 'Dein Bingo'); }],
  ['bild', async (p) => { await p.evaluate(() => openPic()); await p.locator('dialog[open] img').waitFor(); await p.waitForFunction(() => { const i = document.querySelector('dialog[open] img'); return i && i.complete && i.naturalWidth > 0; }); }],
  ['server', async (p) => { await connect(p); await more(p, 'Server-Speicherung'); }],
  ['schluessel', async (p) => { await connect(p); await p.evaluate(() => { S.tab = 'mehr'; render(); }); await p.evaluate(() => showKey()); await p.locator('dialog[open] svg').first().waitFor(); }],
];
async function more(p, title) {
  await p.evaluate((title) => { S.tab = 'mehr'; render(); const h2 = [...document.querySelectorAll('.sec h2')].find((e) => e.textContent === title); scrollTo(0, h2.closest('.sec').getBoundingClientRect().top + scrollY - 16); }, title);
}
async function connect(p) {
  if (await p.evaluate(() => !!SY.t)) return;
  const done = p.evaluate((t) => connect(tokenFrom('#sync=' + t)), TOKEN);
  await p.locator('dialog[open]').getByRole('button', { name: 'Verbinden', exact: true }).click();
  await done;
  await p.waitForFunction(() => !SY.busy && SY.st && SY.st !== 'busy');
  const st = await p.evaluate(() => SY.st); if (st !== 'ok') throw new Error('sync: ' + st);
  await p.evaluate(() => { document.querySelectorAll('.toast').forEach((e) => e.remove()); });
}

const browser = await chromium.launch();
const conv = await browser.newPage();
async function webp(png, width, file) {
  const data = await conv.evaluate(async ({ src, width }) => {
    const img = new Image(); img.src = src; await img.decode();
    const c = document.createElement('canvas'); c.width = width; c.height = Math.round(img.height * width / img.width);
    const x = c.getContext('2d'); x.imageSmoothingQuality = 'high'; x.drawImage(img, 0, 0, c.width, c.height);
    return c.toDataURL('image/webp', 0.82).split(',')[1];
  }, { src: 'data:image/png;base64,' + png.toString('base64'), width });
  writeFileSync(file, Buffer.from(data, 'base64'));
}

const kinds = [
  ['phone', { viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true }, 600],
  ['desktop', { viewport: { width: 1280, height: 800 }, deviceScaleFactor: 1 }, 1280],
];
if (shots.map((x) => x[0]).join() !== NAMES.join() || kinds.map((x) => x[0]).join() !== KINDS.join()) throw new Error('NAMES and KINDS must match shots and kinds');
try {
  for (const [kind, opts, width] of kinds) {
    const ctx = await browser.newContext({ ...opts, locale: 'de-DE', timezoneId: 'Europe/Berlin', colorScheme: 'light' });
    const page = await ctx.newPage();
    await page.clock.setFixedTime(NOW);
    await page.goto(base);
    await page.evaluate(seed);
    for (const [name, prepare] of shots) {
      await page.reload();
      await page.evaluate(() => { S.setup = false; S.tab = 'bingo'; render(); });
      await prepare(page, kind === 'desktop');
      await page.evaluate(() => { document.activeElement?.blur(); document.querySelectorAll('.toast').forEach((e) => e.remove()); return document.fonts.ready; });
      await page.waitForTimeout(400);
      await webp(await page.screenshot(), width, join(out, `${name}-${kind}.webp`));
      console.log(`web/faq/${name}-${kind}.webp`);
    }
    await ctx.close();
  }
} finally {
  await browser.close(); srv.kill(); rmSync(dir, { recursive: true, force: true });
}
