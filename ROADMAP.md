# Roadmap

Open items, not yet scheduled.

## Backup to S3

- Encrypt backups before upload. Today the bucket receives the same files as a local backup, including the password hash, the licence and the TLS key.
- Decide which editions include backup to S3.
- Decide whether to back up the archive directory as well.
- Decide whether to take a backup as soon as traffic66 starts. Today the first backup runs after one interval.
- Translate the "Backup to S3 while running" paragraph of the manual into the other 14 languages (English and Chinese are done).
