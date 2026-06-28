# Ackordion Wiki secrets runbook

## Seeded admin credential rotation

Legacy superadmin seed migrations previously committed bcrypt password hashes. Those hashes remain in git history and must be treated as compromised. Do not reuse the old seeded passwords in any environment.

The current migrations no longer create admin credentials. Migration `202606210004_rotate_seeded_admin_credentials` makes the legacy seeded account IDs inert by clearing their password hash and demoting the role. A real superadmin is provisioned by the application bootstrap when the required environment variables are present.

Required runtime environment:

- `WIKI_JWT_SECRET`: strong random JWT signing secret; empty and `change-me*` placeholders are rejected.
- `WIKI_SUPERADMIN_EMAILS` (non-secret, may live in the ConfigMap): comma-separated allowlist of emails. Any account that registers OR logs in with a listed email is granted the superadmin role. No password is stored and no account is created from config — the owner self-registers, then is promoted automatically.

## Kubernetes Helm secret contract

The Helm chart does not ship runtime secret values. Create an external or sealed Kubernetes `Secret` before install,
then set `secret.name` to that Secret name and `app.host` to the real public host.

Required Secret keys:

- `WIKI_JWT_SECRET`
- `MONGO_USER`
- `MONGO_PASS`
- `S3_ACCESS_KEY`
- `S3_SECRET_KEY`

The default key names can be remapped with `secret.keys.*`, but the chart still renders each required environment
variable via `secretKeyRef`. `ingress.host` and `minio.publicBaseURL` derive from `app.host` when left empty.

Example:

```bash
kubectl create secret generic ackordion-wiki-runtime \
  --from-literal=WIKI_JWT_SECRET="$(openssl rand -base64 48)" \
  --from-literal=MONGO_USER="$MONGO_USER" \
  --from-literal=MONGO_PASS="$MONGO_PASS" \
  --from-literal=S3_ACCESS_KEY="$S3_ACCESS_KEY" \
  --from-literal=S3_SECRET_KEY="$S3_SECRET_KEY"

helm install ackordion-wiki ./deploy/helm \
  --set-string app.host=wiki.example.org \
  --set-string secret.name=ackordion-wiki-runtime
```

Rotation procedure for the next deploy:

1. Generate a new `WIKI_JWT_SECRET`.
2. Store `WIKI_JWT_SECRET` in the deployment secret manager; set `WIKI_SUPERADMIN_EMAILS` (non-secret) to the owner email(s).
3. Run Mongo migrations before starting the app so the legacy seeded account IDs are inert.
4. Start the app; the owner self-registers (or logs in) with an allowlisted email and is granted superadmin automatically.
5. Verify login with the bootstrap account, then remove any old seeded-account access paths from operational docs or password stores.

## System-author sentinel account

Migration `202606300003_seed_system_author_account` upserts a permanent `system-author` account used as the `published_by` reference on all seeded wiki revisions. It is intentionally inert: `password` is null (login disabled), `role_id` is `reader` (no write scopes), and `name` is `"Система"` for display in revision history. This account must never be granted any elevated role or a valid password hash.
