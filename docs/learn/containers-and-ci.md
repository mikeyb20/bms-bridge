# Containers, compose and the eval gate

## What it is

The bridge and the mock maintenance system (cmms-mock) each ship as a small container image. One command, `docker compose up`, starts them next to the eval lab's simulators so the whole system runs the same way on a laptop, in CI and in a demo. Every pull request then builds fresh images and runs the separate evals repo against them; a red eval blocks the merge.

## Where it sits

```mermaid
flowchart LR
  PR[Pull request] --> CI[ci.yml: go test, pin check, compose up]
  PR --> IMG[evals.yml: build + push images<br/>ghcr.io/.../bridge:sha-xxxx]
  IMG --> EV[run-evals.yml from bms-bridge-evals<br/>at the pinned version]
  EV --> GATE{Required check}
  GATE -->|green| MERGE[Merge to main]
  subgraph compose [docker compose up]
    B[bridge :8080] --> C[cmms-mock :8081]
    LAB[ahu-sim, elevator-sim, faultbox,<br/>webhook-tap, faultctl] -.-> B
  end
```

## How it interacts

| Piece | In | Out | On failure |
| --- | --- | --- | --- |
| `Dockerfile` | Go source | Two images (`--target bridge`, `--target cmms-mock`), static binaries on distroless | Build fails in CI; nothing is pushed |
| `healthcheck` subcommand | Listen address | Exit 0 if its own `/healthz` answers 200 | Compose marks the container unhealthy; `up --wait` fails |
| `docker-compose.yml` | Images, env, the evals pin | Running stack | `ci.yml` prints `ps` and logs |
| `.evals-version` | Michael's choice of evals version | The one version used by compose and `evals.yml` | `check-evals-pin.sh` fails if any copy disagrees |
| `evals.yml` | This commit's images | The required check `evals / bms-bridge evals` | Merge blocked |
| CODEOWNERS | Changes under `.github/`, the pin, the pin check | Michael's review required | The builder cannot weaken the gate alone |

`/healthz` answers 200 with `"status":"degraded"` when the bridge is up but its notify path is failing (design/15). The container stays "healthy" on purpose: restarting it would not fix a dead webhook target, and the problem is shown on `/status`, the console banner and the heartbeat watchdog instead.

## Why we chose it

| Option | CPU / memory | Build effort | Ops effort | Security | Verdict |
| --- | --- | --- | --- | --- | --- |
| **Static Go binary on distroless** | ~10 MB image, no runtime | One Dockerfile | Same image everywhere | No shell or package manager to exploit; runs as nonroot | Chosen |
| Alpine base | ~15 MB | Same | Same | Has a shell (handy for debugging, more attack surface) | Rejected: we don't need a shell; the healthcheck is built in |
| Binaries installed on a VM | Lowest | Install scripts per OS | Drift between machines | Depends on the host | Rejected: the demo must be one command on a clean machine (NF-10) |
| Kubernetes | Cluster overhead | Manifests, cluster | High | Good | Rejected: overkill for one site |

Why a reusable workflow from the evals repo and not a copy: the evals stay owned and versioned by the eval side. The bridge only chooses *which version* runs (the pin), and that choice needs Michael's review.

## Limits

- The required check proves the workflow ran and passed; it trusts GitHub Actions in this repo to run what the pin says. CODEOWNERS plus branch rules close that gap only if Michael's review is required on `main`.
- Until the evals repo tags `v0.0.1`, the lab services are built from source at a commit, which is slower than pulling an image.
- New GHCR packages may start private; the public demo needs them set to public once.

## How we'd improve it

- Switch the lab to the published image once tagged (faster CI, identical bits everywhere).
- Sign images and pin by digest (cosign), so the eval run provably used the image this commit built.
- Cache Go builds in CI if build time starts to matter.

## Try it

```sh
docker compose up --build --wait      # every service must report healthy
curl -s localhost:8080/healthz        # {"component":"bridge","status":"ok",...}
docker compose ps                     # STATUS column shows (healthy)
docker compose down -v
```

## Interview check

1. Why does the image have a `healthcheck` subcommand instead of using `curl`?
2. Why does `/healthz` stay 200 when the bridge is degraded, and where does "degraded" show up instead?
3. What stops a builder from pointing the eval gate at a weaker evals version?
4. What does a required status check protect against, and what does it not?
5. Why build from a pinned commit rather than "latest" of the evals repo?
