import { createHash } from 'node:crypto';

const dayMs = 86400000;
export const utcDay = time => new Date(time).toISOString().slice(0, 10);
const firstDay = now => utcDay(now - 29 * dayMs);

export function activityPath(body, now) {
  if (!body || typeof body !== 'object' || Object.keys(body).length !== 2) return null;
  const { id, day } = body;
  if (typeof id !== 'string' || !/^[a-f0-9]{32}$/.test(id) ||
      typeof day !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(day) ||
      day < firstDay(now) || day > utcDay(now)) return null;
  const timestamp = Date.parse(day);
  if (!Number.isFinite(timestamp) || utcDay(timestamp) !== day) return null;
  const key = createHash('sha256').update(id).digest('hex');
  return `activity/${day}/${key}`;
}

export async function updateReport(store, now) {
  const from = firstDay(now), through = utcDay(now);
  const active = new Set();
  const expired = [];
  let cursor;
  do {
    const page = await store.list({ prefix: 'activity/', limit: 1000, cursor });
    for (const blob of page.blobs) {
      const [, day, key] = blob.pathname.split('/');
      if (day < from) expired.push(blob.url);
      else if (day <= through) active.add(key);
    }
    cursor = page.cursor;
  } while (cursor);
  for (let i = 0; i < expired.length; i += 500) await store.del(expired.slice(i, i + 500));
  const report = { activeInstallations: active.size, fromUTC: from, throughUTC: through,
    updatedAt: new Date(now).toISOString() };
  await store.put('reports/last-30-days.json', JSON.stringify(report, null, 2), {
    access: 'private', contentType: 'application/json', allowOverwrite: true, addRandomSuffix: false,
    cacheControlMaxAge: 0,
  });
  return report;
}
