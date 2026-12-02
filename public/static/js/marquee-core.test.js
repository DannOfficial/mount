// Uji marquee-core (jalankan: node --test web/static/js/).
const test = require('node:test');
const assert = require('node:assert');
const core = require('./marquee-core.js');

test('computeSets: set lebar -> 1 set (tanpa dobel)', () => {
  // Set 1600px >= bar 1400px -> cukup 1 set, grup = baris tunggal.
  assert.strictEqual(core.computeSets(1400, 1600, 28), 1);
});

test('computeSets: set sempit -> beberapa set sampai >= bar', () => {
  // Set 500px, bar 1400px: butuh ceil((1400+80+28)/528) = ceil(2.86) = 3.
  assert.strictEqual(core.computeSets(1400, 500, 28), 3);
  // Grup 3x500+3x28 = 1584 >= 1400.
  assert.ok(core.groupWidth(500, 3, 28) >= 1400);
});

test('computeSets: input tidak valid -> aman minimal 1', () => {
  assert.strictEqual(core.computeSets(0, 500, 28), 1);
  assert.strictEqual(core.computeSets(1400, -5, 28), 1);
  assert.strictEqual(core.computeSets(NaN, 500, 28), 1);
});

test('groupWidth konsisten dengan gap CSS', () => {
  // [A][gap][A][gap] -> 2 set + 2 gap (termasuk gap sebelum salinan loop).
  assert.strictEqual(core.groupWidth(100, 2, 28), 256);
});

test('durationSeconds: tempo per set tetap', () => {
  // speed 28 detik/set, 3 set -> total 84 detik.
  assert.strictEqual(core.durationSeconds(28, 3), 84);
  // speed tak valid -> default 28.
  assert.strictEqual(core.durationSeconds('abc', 1), 28);
  assert.strictEqual(core.durationSeconds(1, 1), 28);
  // speed valid kecil tetap dipakai apa adanya.
  assert.strictEqual(core.durationSeconds(6, 1), 6);
});

test('jaminan anti-dobel: grup selalu >= lebar bar', () => {
  [360, 390, 768, 1024, 1280, 1440, 1920].forEach((bar) => {
    [220, 400, 700, 1200, 2600].forEach((setWidth) => {
      const sets = core.computeSets(bar, setWidth, 28);
      assert.ok(
        core.groupWidth(setWidth, sets, 28) >= bar,
        `bar=${bar} set=${setWidth} sets=${sets} grup=${core.groupWidth(setWidth, sets, 28)}`
      );
    });
  });
});
