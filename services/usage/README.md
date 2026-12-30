# Hunt activity count

The owner report is in the hunt-recorder-usage Vercel project. Open Storage, choose the private hunt-recorder-activity store, then open `reports/last-30-days.json`. The activeInstallations field counts distinct opted-in installations over the 30 UTC dates shown. The daily job runs during the 00:00 UTC hour. To refresh on demand, use Run in the project's Cron Jobs settings.

The collector accepts only an installation ID and the UTC hunt date. A private Blob object keyed by date and hashed ID makes retries idempotent. The report job removes expired activity and writes the count and refresh time. Treat the count as self-reported desktop usage. It excludes people who decline and can count one person using several installations.

This directory is the deployment root. Run `npm ci` and `npm test` here. Deploy it to the existing Vercel project with the private Blob store connected and a production CRON_SECRET. Only the scheduled job and an authorized maintainer can request /api/report. Desktop clients POST to /api/activity without credentials.
