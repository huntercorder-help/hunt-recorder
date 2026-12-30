import { put } from '@vercel/blob';
import { activityPath } from '../usage.js';

export default async function handler(req, res) {
  res.setHeader('Cache-Control', 'no-store');
  if (req.method !== 'POST') return res.setHeader('Allow', 'POST').status(405).end();
  if (req.headers['content-type']?.split(';')[0] !== 'application/json') return res.status(415).end();
  if (Number(req.headers['content-length']) > 256) return res.status(413).end();
  const path = activityPath(req.body, Date.now());
  if (!path) return res.status(400).end();
  await put(path, '1', { access: 'private', allowOverwrite: true, addRandomSuffix: false });
  return res.status(204).end();
}
