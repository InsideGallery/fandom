# Ackordion Wiki backup and restore runbook

Ackordion Wiki has two value-bearing stores:

- MongoDB: pages, revisions, proposals, accounts, and moderation state.
- MinIO/S3: uploaded wiki media.

The Obsidian importer is not a backup. It is one-way seed tooling and does not contain live moderation, account, revision, or media state.

## Helm configuration

Backups are opt-in. Enable them with the chart's `backup` values:

```yaml
backup:
  enabled: true
  schedule: "17 3 * * *"
  objectStorage:
    bucket: wiki-backups
    prefix: ackordion-wiki/mongodb
    lifecycle:
      retentionDays: 30
  mediaBucket:
    versioning:
      enabled: true
    lifecycle:
      noncurrentVersionExpirationDays: 180
```

By default the chart reuses the application `S3_ACCESS_KEY` and `S3_SECRET_KEY` secret keys and the configured MinIO endpoint. Set `backup.objectStorage.endpoint` and `backup.objectStorage.region` when the dump bucket lives in a different S3-compatible store.

When enabled, Helm creates:

- A post-install/post-upgrade setup Job that creates the backup/media buckets if needed, enables versioning on the media bucket, and applies lifecycle rules.
- A Kubernetes CronJob that runs `mongodump --archive --gzip`, uploads the archive and a `.sha256` file to object storage, and relies on the bucket lifecycle rule for backup retention.

## Restore MongoDB into a scratch database

Never restore directly into `MONGO_DATABASE` first. Restore into a scratch database, inspect it, and only then plan a production cutover.

From a local machine with MongoDB Database Tools and AWS CLI installed:

```bash
export MONGO_HOSTS='127.0.0.1:27017'
export MONGO_USER='root'
export MONGO_PASS='secret'
export MONGO_DATABASE='fandom'
export S3_ENDPOINT='minio:9000'
export S3_ACCESS_KEY='minioadmin'
export S3_SECRET_KEY='minioadmin'

./scripts/restore.sh \
  --source s3://wiki-backups/ackordion-wiki/mongodb/fandom-20260621T031700Z.archive.gz \
  --target-db fandom_restore_drill
```

For a downloaded archive, pass the local file path:

```bash
./scripts/restore.sh --source ./fandom-20260621T031700Z.archive.gz --target-db fandom_restore_drill
```

After restore, inspect representative data before any production action:

```bash
mongosh 'mongodb://127.0.0.1:27017/admin' \
  --username "$MONGO_USER" \
  --password "$MONGO_PASS" \
  --eval 'db.getSiblingDB("fandom_restore_drill").pages.countDocuments()'
```

A production restore is intentionally guarded. To restore into `MONGO_DATABASE`, set `RESTORE_ALLOW_PRODUCTION=true`; do this only during a maintenance window after taking a fresh backup and stopping the app writers.

## Restore drill smoke test

The restore script includes a smoke drill for CI or manual checks. It creates a temporary source database, dumps it, restores it into a scratch database, verifies a document count, and drops both drill databases unless `RESTORE_KEEP_SMOKE_DATABASES=true`.

```bash
export MONGO_HOSTS='127.0.0.1:27017'
export MONGO_USER='root'
export MONGO_PASS='secret'
./scripts/restore.sh --smoke
```

Run the smoke drill after changing backup configuration and at least monthly for the production MongoDB version.

## Restore media from MinIO versions

The media bucket has versioning enabled by the setup Job. A bad overwrite or delete can be recovered by listing object versions and copying the wanted version back to the current key:

```bash
aws --endpoint-url "$S3_ENDPOINT_URL" s3api list-object-versions \
  --bucket wiki-media \
  --prefix media/page-id/image.png

aws --endpoint-url "$S3_ENDPOINT_URL" s3api copy-object \
  --bucket wiki-media \
  --key media/page-id/image.png \
  --copy-source 'wiki-media/media/page-id/image.png?versionId=<version-id>'
```

If the latest object is a delete marker, remove that delete marker by version ID instead of deleting all versions.

## Operational checklist

- Confirm the CronJob succeeds after each Helm release: `kubectl get cronjob,job -l app.kubernetes.io/component=backup`.
- Confirm the latest dump and `.sha256` exist in the backup bucket.
- Keep backup retention longer than the expected time to notice editorial data loss.
- Keep media noncurrent-version retention longer than the expected time to notice a bad upload or delete.
- Treat backup credentials as production secrets; they can read all dumps and media.
