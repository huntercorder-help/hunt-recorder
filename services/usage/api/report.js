import * as blob from '@vercel/blob';
import { updateReport } from '../usage.js';

export default async function handler(req, res) {
  res.setHeader('Cache-Control', 'private, no-store');
  if (req.method !== 'GET') return res.setHeader('Allow', 'GET').status(405).end();
  const secret = process.env.CRON_SECRET;
  if (!secret || req.headers.authorization !== 'Bearer ' + secret) return res.status(401).end();
  return res.status(200).json(await updateReport(blob, Date.now()));
}
