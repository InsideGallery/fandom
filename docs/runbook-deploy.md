# Release & Deploy Runbook

Releases are image-based and fully automated: pushing a semver tag triggers `.github/workflows/deploy.yml`, which builds the Go+SPA container from `Containerfile` and pushes a version-pinned image to GHCR. There is no `latest` tag — every image is tied to a specific `vX.Y.Z` tag.

## Required repository secrets

Configure these in **Settings → Secrets and variables → Actions**:

| Secret | Required | Purpose |
|--------|----------|---------|
| `GIT_TOKEN` | **Always** | GitHub classic PAT — needs `repo` + `read:packages` scopes. Used to authenticate `go mod download` inside the build container for private `InsideGallery` and `FrogoAI` modules. Also acts as fallback GHCR login when `DEPLOY_GHCR_TOKEN` is absent, and fallback k8s-repo write token when `DEPLOY_K8S_REPO_TOKEN` is absent. |
| `DEPLOY_GHCR_TOKEN` | Recommended | GitHub classic PAT — needs `write:packages` scope. Preferred for GHCR push. If absent, `GIT_TOKEN` is used for GHCR login too (requires `write:packages` on that token). |
| `DEPLOY_K8S_REPO_TOKEN` | Recommended | GitHub classic PAT — needs `repo` (write) scope on **`InsideGallery/k8s`**. Used by the `deploy` job to push the image-tag bump commit. Falls back to `GIT_TOKEN` if absent (that token must then also carry `repo` write on `InsideGallery/k8s`). |

Create a classic PAT at **GitHub → Settings → Developer settings → Personal access tokens → Tokens (classic)**.

## How to ship a release

```bash
# 1. Ensure main is green (CI gate passes).
git checkout main
git pull

# 2. Tag with a semver version.
git tag v1.2.3
git push origin v1.2.3
```

The `push-image` workflow starts automatically, followed by `deploy`. Watch progress in the repository's **Actions** tab under the "Deploy" workflow.

## End-to-end autodeploy flow (tag → bump → ArgoCD sync)

```
git push origin v1.2.3
       │
       ▼
GitHub Actions "Deploy" workflow (triggered by semver tag)
       │
       ├── Job: push-image
       │     Builds ghcr.io/insidegallery/fandom-wiki:v1.2.3
       │     Pushes to GHCR
       │
       └── Job: deploy  (needs: push-image)
             Clones InsideGallery/k8s
             Runs update_version.sh --no-commit v1.2.3 fandom
               → writes new image.tag into services/Weavers/fandom/values.yaml
             git commit + git push → InsideGallery/k8s main
                    │
                    ▼
             ArgoCD ApplicationSet detects drift in services/Weavers/fandom/
             ArgoCD syncs: applies Deployment with updated image tag
                    │
                    ▼
             Cluster pulls ghcr.io/insidegallery/fandom-wiki:v1.2.3
             Rolling update completes — no kubectl required
```

**No manual kubectl or helm commands are needed.** ArgoCD continuously watches `InsideGallery/k8s` and applies any committed change to `services/Weavers/fandom/values.yaml` automatically.

## What the workflow does

### Job: `push-image`

1. Checks out the tagged commit.
2. Derives `RELEASE_VERSION` from the tag ref (`v1.2.3`).
3. Writes a `/tmp/.netrc` credential (from `GIT_TOKEN`) so `go mod download` inside the container can fetch private Go modules.
4. Logs in to `ghcr.io/insidegallery` using `DEPLOY_GHCR_TOKEN` (or `GIT_TOKEN` as fallback).
5. Runs `docker build -f Containerfile` with:
   - `--build-arg GOPRIVATE=github.com/InsideGallery,github.com/FrogoAI`
   - `--secret id=netrc` (the `.netrc` file, mounted read-only during `go mod download`)
6. Tags the image as `ghcr.io/insidegallery/fandom-wiki:v1.2.3` — no `latest`.
7. Pushes the image, then removes the local credential.

### Job: `deploy`

Runs after `push-image` succeeds, only on tag builds.

1. Clones `InsideGallery/k8s` using `DEPLOY_K8S_REPO_TOKEN` (falls back to `GIT_TOKEN`).
2. Configures the bot git identity (`github-actions[bot]`).
3. Runs `./update_version.sh --no-commit v1.2.3 fandom` — updates `services/Weavers/fandom/values.yaml` with the new image tag.
4. Commits with message `Update fandom wiki to v1.2.3` and pushes to `InsideGallery/k8s`.
5. ArgoCD detects the diff and syncs the cluster automatically.

## Verifying the image

```bash
docker pull ghcr.io/insidegallery/fandom-wiki:v1.2.3
docker image inspect ghcr.io/insidegallery/fandom-wiki:v1.2.3 | jq '.[0].Config.Labels'
```

## Deploying to Kubernetes

Deployment is fully automated via ArgoCD GitOps — **no manual kubectl or helm commands are needed**. Pushing a semver tag triggers the two-job workflow above; ArgoCD applies the committed `values.yaml` diff and the cluster rolls over to the new image.

To watch ArgoCD sync in real time: open the ArgoCD UI and navigate to the `wiki` application under the `fandom` namespace.

## Rolling back

Roll back by tagging the previous image version in `InsideGallery/k8s`:

```bash
# Option A: revert the bump commit in InsideGallery/k8s and push — ArgoCD syncs automatically.
cd k8s
git revert HEAD
git push

# Option B: re-run update_version.sh with the older tag.
./update_version.sh --no-commit v1.2.2 wiki
git add services/Weavers/fandom/values.yaml
git commit -m "Rollback fandom wiki to v1.2.2"
git push
```

ArgoCD detects the revert within its sync interval and performs the rollout.

## k8s GitOps service chart (InsideGallery/k8s)

ArgoCD's ApplicationSet auto-discovers `services/*/*/` directories and creates one Application per folder, deploying into the namespace mapped for that org prefix. The wiki lives under the `Weavers` org prefix → `fandom` namespace.

### Repository layout (InsideGallery/k8s)

```
k8s/
├── charts/
│   └── service/            # shared chart (Deployment + Service + Ingress + ConfigMap)
├── services/
│   └── Weavers/
│       └── wiki/
│           ├── Chart.yaml         # thin wrapper: dependency on file://../../../charts/service
│           ├── values.yaml        # production values (image, probes, ingress, configmap, secrets)
│           ├── migrate-job.yaml   # ArgoCD PreSync hook Job (wave 0) — runs system migrations (indexes, roles, system-author)
│           ├── import-job.yaml    # ArgoCD PreSync hook Job (wave 1) — syncs content from the baked /app/content vault
│           └── backup-cronjob.yaml# MongoDB backup CronJob + bucket-setup PostSync hook
└── argocd/
    ├── services-applicationset.yaml   # add Weavers → fandom namespace entry
    └── project.yaml                   # add fandom namespace to destinations
```

Reference copies of all four files are kept at `deploy/k8s-service/` in *this* repo so the intended manifests can be reviewed without cloning `InsideGallery/k8s`.

### What to add to `InsideGallery/k8s`

**`services/Weavers/fandom/Chart.yaml`** — same as `deploy/k8s-service/Chart.yaml` but with the correct dependency repository path:

```yaml
dependencies:
  - name: service
    version: 0.1.0
    repository: "file://../../../charts/service"
```

**`services/Weavers/fandom/values.yaml`** — identical to `deploy/k8s-service/values.yaml`.

**`services/Weavers/fandom/migrate-job.yaml`** — identical to `deploy/k8s-service/migrate-job.yaml`. ArgoCD applies this before the Deployment because of the `argocd.argoproj.io/hook: PreSync` annotation. The image tag must match `values.yaml`; see the image-tag sync note below.

**`services/Weavers/fandom/backup-cronjob.yaml`** — identical to `deploy/k8s-service/backup-cronjob.yaml`. Contains the ServiceAccount, lifecycle ConfigMap, bucket-setup PostSync hook Job, and the MongoDB backup CronJob (shipped `suspend: true`).

**`argocd/services-applicationset.yaml`** — add a namespace mapping for the `Weavers` org folder:

```yaml
# inside the generators[0].git.directories entries or namespace matrix:
- path: services/Weavers/*/*
  namespace: fandom
```

**`argocd/project.yaml`** — add `fandom` to the allowed destinations:

```yaml
spec:
  destinations:
    - namespace: fandom
      server: https://kubernetes.default.svc
```

### Image-tag sync between values.yaml and migrate-job.yaml

`update_version.sh` currently patches only `values.yaml`. Extend it (or the GitHub Actions `deploy` job) to also patch `migrate-job.yaml` so both files stay on the same image version:

```bash
sed -i "s|fandom-wiki:v[0-9][0-9.]*|fandom-wiki:${VERSION}|" \
  services/Weavers/fandom/values.yaml \
  services/Weavers/fandom/migrate-job.yaml
```

### Validating the wrapper locally

```bash
cd deploy/k8s-service
helm dependency build .
helm template wiki .
# Assertions: image ghcr.io/insidegallery/fandom-wiki, probes /startupz /livez /readyz,
# ingress host fandom.weavers.team, TLS secret fandom-weavers-team-tls.

# Validate plain manifests (requires a reachable cluster or --dry-run=client)
kubectl apply --dry-run=client -f migrate-job.yaml
kubectl apply --dry-run=client -f backup-cronjob.yaml
```

## First-time cluster bring-up

This section covers everything needed before ArgoCD can sync the wiki application successfully. Perform these steps once per environment (cluster + namespace).

### 1 — Create the namespace

```bash
kubectl create namespace fandom
```

### 2 — Create the image-pull secret

The wiki image is hosted on GHCR as a private package. Create an image-pull secret from a GitHub PAT with `read:packages` scope:

```bash
kubectl -n fandom create secret docker-registry ghcr-login-secret \
  --docker-server=ghcr.io \
  --docker-username=<github-username> \
  --docker-password=<ghcr-pat-read-packages>
```

### 3 — Create the runtime secrets

The Secret `wiki-secrets` must exist before ArgoCD syncs. The PreSync migration hook and the Deployment both reference it. Create it from values held in your secrets manager or vault — never commit real credentials:

```bash
kubectl -n fandom create secret generic wiki-secrets \
  --from-literal=WIKI_JWT_SECRET="$(openssl rand -base64 48)" \
  --from-literal=MONGO_USER="$MONGO_USER" \
  --from-literal=MONGO_PASS="$MONGO_PASS" \
  --from-literal=S3_ACCESS_KEY="$S3_ACCESS_KEY" \
  --from-literal=S3_SECRET_KEY="$S3_SECRET_KEY"
```

Grant the owner superadmin via the non-secret allowlist in the ConfigMap (no password is
stored, no account is pre-created): set `WIKI_SUPERADMIN_EMAILS` to the owner email(s). The
owner self-registers (or logs in) with that email and is promoted to superadmin automatically.

Required key reference:

| Key | Purpose |
|-----|---------|
| `WIKI_JWT_SECRET` | JWT signing secret — generate with `openssl rand -base64 48`; empty/placeholder values are rejected at startup. |
| `MONGO_USER` | MongoDB user for the `fandom` database. |
| `MONGO_PASS` | MongoDB password. |
| `S3_ACCESS_KEY` | MinIO/S3 access key for media and backups. |
| `S3_SECRET_KEY` | MinIO/S3 secret key. |
| `WIKI_BOOTSTRAP_ADMIN_EMAIL` | Email of the first superadmin; provisioned on first startup. |
| `WIKI_BOOTSTRAP_ADMIN_PASSWORD` | Password for the bootstrap superadmin; must be strong and unique per environment. |

See [`runbook-secrets.md`](runbook-secrets.md) for rotation procedure.

### 4 — Register the ArgoCD Application

Add the Weavers namespace mapping to `argocd/services-applicationset.yaml` and the `fandom` destination to `argocd/project.yaml` as shown in the section above, then commit and push to `InsideGallery/k8s`. ArgoCD detects the new Application automatically.

### 5 — First sync (migrations + content run automatically)

Migrations are **system-only** (indexes, RBAC roles, the inert `system-author` account). Page
**content** is not in migrations — it is synced from the `Костя` Obsidian vault baked into the
image at `/app/content` by the import hook. Trigger the first sync from the ArgoCD UI or CLI:

```bash
argocd app sync wiki --prune
```

ArgoCD applies resources in this order:

1. **PreSync (wave 0)** — `wiki-migrate` Job runs `/usr/local/bin/migrate --apply --path migrations/mongodb` (indexes + roles + system-author).
2. **PreSync (wave 1)** — `wiki-import` Job runs `/usr/local/bin/import -vault /app/content -published-by system-author`, publishing the vault pages. Idempotent: existing pages are skipped, so it is safe on every sync.
3. **Sync** — Deployment, Service, Ingress, ConfigMap are applied; the rolling update pulls the image.
4. **PostSync** — `wiki-backup-bucket-setup` Job creates the `wiki-backups` and `wiki-media` MinIO buckets and applies lifecycle/versioning policies.

Verify migrations + content import succeeded:

```bash
kubectl -n fandom get job wiki-migrate wiki-import
kubectl -n fandom logs job/wiki-migrate
kubectl -n fandom logs job/wiki-import
```

### 6 — Verify the application

```bash
# Check Deployment is healthy
kubectl -n fandom rollout status deployment/wiki

# Check startup/liveness via the monitor port
kubectl -n fandom port-forward svc/wiki 8011:8011 &
curl -s http://localhost:8011/healthz

# Verify the bootstrap superadmin was created
# (check app logs for "bootstrap account created" or similar)
kubectl -n fandom logs deployment/wiki | grep -i bootstrap
```

### 7 — Enable scheduled backups

The backup CronJob ships `suspend: true`. After confirming the bucket setup Job succeeded, enable it:

```bash
# Confirm the bucket setup Job completed
kubectl -n fandom get job wiki-backup-bucket-setup

# Enable the scheduled MongoDB backup
kubectl -n fandom patch cronjob wiki-mongodb-backup \
  -p '{"spec":{"suspend":false}}'

# Verify the first run (trigger manually to confirm before leaving it on schedule)
kubectl -n fandom create job --from=cronjob/wiki-mongodb-backup wiki-backup-manual-verify
kubectl -n fandom logs job/wiki-backup-manual-verify -c dump-mongodb --follow
kubectl -n fandom logs job/wiki-backup-manual-verify -c upload-backup --follow
```

See [`runbook-backup-restore.md`](runbook-backup-restore.md) for the full backup/restore procedure and operational checklist.

## Related runbooks

- [`runbook-secrets.md`](runbook-secrets.md) — rotating JWT secrets, MinIO credentials.
- [`runbook-backup-restore.md`](runbook-backup-restore.md) — MongoDB backups and restore.
