# Release & Deploy Runbook

Releases are image-based and fully automated: pushing a semver tag triggers `.github/workflows/deploy.yml`, which builds the Go+SPA container from `Containerfile` and pushes a version-pinned image to GHCR. There is no `latest` tag — every image is tied to a specific `vX.Y.Z` tag.

## Required repository secrets

Configure these in **Settings → Secrets and variables → Actions**:

| Secret | Required | Purpose |
|--------|----------|---------|
| `GIT_TOKEN` | **Always** | GitHub classic PAT — needs `repo` + `read:packages` scopes. Used to authenticate `go mod download` inside the build container for private `InsideGallery` and `FrogoAI` modules. Also acts as fallback GHCR login when `DEPLOY_GHCR_TOKEN` is absent. |
| `DEPLOY_GHCR_TOKEN` | Recommended | GitHub classic PAT — needs `write:packages` scope. Preferred for GHCR push. If absent, `GIT_TOKEN` is used for GHCR login too (requires `write:packages` on that token). |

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

The `push-image` workflow starts automatically. Watch progress in the repository's **Actions** tab under the "Deploy" workflow.

## What the workflow does

1. Checks out the tagged commit.
2. Derives `RELEASE_VERSION` from the tag ref (`v1.2.3`).
3. Writes a `/tmp/.netrc` credential (from `GIT_TOKEN`) so `go mod download` inside the container can fetch private Go modules.
4. Logs in to `ghcr.io/insidegallery` using `DEPLOY_GHCR_TOKEN` (or `GIT_TOKEN` as fallback).
5. Runs `docker build -f Containerfile` with:
   - `--build-arg GOPRIVATE=github.com/InsideGallery,github.com/FrogoAI`
   - `--secret id=netrc` (the `.netrc` file, mounted read-only during `go mod download`)
6. Tags the image as `ghcr.io/insidegallery/fandom-wiki:v1.2.3` — no `latest`.
7. Pushes the image, then removes the local credential.

## Verifying the image

```bash
docker pull ghcr.io/insidegallery/fandom-wiki:v1.2.3
docker image inspect ghcr.io/insidegallery/fandom-wiki:v1.2.3 | jq '.[0].Config.Labels'
```

## Deploying to Kubernetes

Update the image tag in the Helm release:

```bash
helm upgrade ackordion-wiki deploy/helm \
  --set-string app.host=wiki.ackordion.com \
  --set-string secret.name=ackordion-wiki-runtime \
  --set-string image.tag=v1.2.3
```

Or update `deploy/helm/values.yaml` and commit the bump before cutting the tag.

## Rolling back

```bash
helm rollback ackordion-wiki
# or pin an older image tag:
helm upgrade ackordion-wiki deploy/helm \
  --set-string app.host=wiki.ackordion.com \
  --set-string secret.name=ackordion-wiki-runtime \
  --set-string image.tag=v1.2.2
```

## Related runbooks

- [`runbook-secrets.md`](runbook-secrets.md) — rotating JWT secrets, MinIO credentials.
- [`runbook-backup-restore.md`](runbook-backup-restore.md) — MongoDB backups and restore.
