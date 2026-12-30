import test from 'node:test';
import assert from 'node:assert/strict';
import { activityPath, updateReport } from './usage.js';

test('accept only an installation ID and a real date in the 30-day UTC window', () => {
  const now = Date.parse('2026-03-01T11:00:00Z');
  const id = 'ac'.repeat(16);
  for (const day of ['2026-01-31', '2026-03-01']) assert.ok(activityPath({ id, day }, now));
  for (const day of ['2026-01-30', '2026-03-02', '2026-02-31']) assert.equal(activityPath({ id, day }, now), null);
  assert.equal(activityPath({ id, day: '2026-03-01', quest: 'extra' }, now), null);
  assert.equal(activityPath({ id: 'bad', day: '2026-03-01' }, now), null);
});

test('deduplicate installations across pages and dates, remove expired activity', async () => {
  const entries = [
    ['activity/2026-01-30/old', 'activity/2026-01-31/a'],
    ['activity/2026-02-10/b', 'activity/2026-03-01/a'],
  ];
  const store = {
    list: async ({ cursor }) => ({ blobs: entries[cursor || 0].map(pathname => ({pathname, url: pathname})),
      cursor: cursor ? undefined : '1' }),
    del: async urls => assert.deepEqual(urls, ['activity/2026-01-30/old']),
    put: async (name, body, options) => {
      assert.equal(name, 'reports/last-30-days.json'); assert.equal(options.access, 'private');
      assert.equal(JSON.parse(body).activeInstallations, 2);
    }
  };
  const r = await updateReport(store, Date.parse('2026-03-01T23:59:00Z'));
  assert.equal(r.fromUTC, '2026-01-31');
});
