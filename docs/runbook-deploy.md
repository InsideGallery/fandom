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
             Runs update_version.sh --no-commit v1.2.3 wiki
               → writes new image.tag into services/Fandom/wiki/values.yaml
             git commit + git push → InsideGallery/k8s main
                    │
                    ▼
             ArgoCD ApplicationSet detects drift in services/Fandom/wiki/
             ArgoCD syncs: applies Deployment with updated image tag
                    │
                    ▼
             Cluster pulls ghcr.io/insidegallery/fandom-wiki:v1.2.3
             Rolling update completes — no kubectl required
```

**No manual kubectl or helm commands are needed.** ArgoCD continuously watches `InsideGallery/k8s` and applies any committed change to `services/Fandom/wiki/values.yaml` automatically.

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
3. Runs `./update_version.sh --no-commit v1.2.3 wiki` — updates `services/Fandom/wiki/values.yaml` with the new image tag.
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
git add services/Fandom/wiki/values.yaml
git commit -m "Rollback fandom wiki to v1.2.2"
git push
```

ArgoCD detects the revert within its sync interval and performs the rollout.

## k8s GitOps service chart (InsideGallery/k8s)

ArgoCD's ApplicationSet auto-discovers `services/*/*/` directories and creates one Application per folder, deploying into the namespace mapped for that org prefix. The wiki lives under the `Fandom` org prefix → `fandom` namespace.

### Repository layout (InsideGallery/k8s)

```
k8s/
├── charts/
│   └── service/            # shared chart (Deployment + Service + Ingress + ConfigMap)
├── services/
│   └── Fandom/
│       └── wiki/
│           ├── Chart.yaml  # thin wrapper: dependency on file://../../../charts/service
│           └── values.yaml # production values (image, probes, ingress, configmap, secrets)
└── argocd/
    ├── services-applicationset.yaml   # add Fandom → fandom namespace entry
    └── project.yaml                   # add fandom namespace to destinations
```

A reference copy of `Chart.yaml` and `values.yaml` is kept at `deploy/k8s-service/` in *this* repo so the intended manifest can be reviewed without cloning `InsideGallery/k8s`.

### What to add to `InsideGallery/k8s`

**`services/Fandom/wiki/Chart.yaml`** — same as `deploy/k8s-service/Chart.yaml` but with the correct dependency repository path:

```yaml
dependencies:
  - name: service
    version: 0.1.0
    repository: "file://../../../charts/service"
```

**`services/Fandom/wiki/values.yaml`** — identical to `deploy/k8s-service/values.yaml`.

**`argocd/services-applicationset.yaml`** — add a namespace mapping for the `Fandom` org folder:

```yaml
# inside the generators[0].git.directories entries or namespace matrix:
- path: services/Fandom/*/*
  namespace: fandom
```

**`argocd/project.yaml`** — add `fandom` to the allowed destinations:

```yaml
spec:
  destinations:
    - namespace: fandom
      server: https://kubernetes.default.svc
```

### Validating the wrapper locally

```bash
cd deploy/k8s-service
helm dependency build .
helm template wiki .
# Assertions: image ghcr.io/insidegallery/fandom-wiki, probes /startupz /livez /readyz,
# ingress host fandom.weavers.team, TLS secret fandom-weavers-team-tls.
```

## Related runbooks

- [`runbook-secrets.md`](runbook-secrets.md) — rotating JWT secrets, MinIO credentials.
- [`runbook-backup-restore.md`](runbook-backup-restore.md) — MongoDB backups and restore.
