# Deploying to GKE (phase 1: pilot)

One tracker pod with a small disk, behind an HTTPS load balancer. It is
the same program as the laptop version. Phase 2 swaps the disk for
BigQuery and runs 2 or more pods.

```
laptops ──HTTPS──► load balancer (HOSTNAME, managed cert)
                     └─► Service ─► pod "tracker" :4318 ─► disk /data (5 GiB)
cluster probes ─► GET /healthz (no token)
```

## What is in this folder

| File | What it does |
|---|---|
| `kustomization.yaml` | Lists the files, sets the namespace and the image |
| `namespace.yaml` | Namespace `claudetrack` |
| `pvc.yaml` | 5 GiB disk for the daily row files |
| `deployment.yaml` | One pod, non-root, read-only filesystem, probes on `/healthz` |
| `service.yaml` | Internal address; the load balancer sends traffic straight to the pod |
| `backendconfig.yaml` | Load balancer health check on `/healthz`, 30 s timeout |
| `managed-cert.yaml` | Google-managed HTTPS certificate |
| `ingress.yaml` | The public HTTPS address; plain HTTP is off |
| `networkpolicy.yaml` | Only Google's load balancer can reach the pod |

## Steps

Placeholders to replace: `PROJECT/REPO` in `kustomization.yaml`, and
`HOSTNAME` in `ingress.yaml` and `managed-cert.yaml`.

1. **Build and push the image** (from `tracker/`):
   ```bash
   docker buildx build --platform linux/amd64 -t asia-south1-docker.pkg.dev/PROJECT/REPO/claudetrack:0.1.0 --load .
   docker push asia-south1-docker.pkg.dev/PROJECT/REPO/claudetrack:0.1.0
   ```
   In CI this is GitHub Actions with Workload Identity Federation.

2. **Create the token secret.** It is never stored in git. Keep a copy;
   the laptops need the same value.
   ```bash
   kubectl create namespace claudetrack
   kubectl -n claudetrack create secret generic claudetrack-token \
     --from-literal=token="$(openssl rand -hex 32)"
   # Optional chat alerts for blocked keys:
   #   --from-literal=alert-webhook='https://chat.googleapis.com/...'
   ```

3. **Apply.** On our cluster this goes through the GitOps repo and
   ArgoCD, not by hand. The command shows what ArgoCD will do:
   ```bash
   kubectl apply -k deploy/k8s
   ```

4. **DNS.** Point `HOSTNAME` at the ingress IP
   (`kubectl -n claudetrack get ingress claudetrack`). The certificate turns
   Active within about an hour
   (`kubectl -n claudetrack get managedcertificate`).

5. **Check:**
   ```bash
   curl -s https://HOSTNAME/healthz                     # ok
   curl -s -o /dev/null -w '%{http_code}\n' -X POST https://HOSTNAME/v1/metrics   # 401
   ```

6. **Point the pilot laptops at it.** In `~/.claude/settings.json`, change
   `OTEL_EXPORTER_OTLP_ENDPOINT` to `https://HOSTNAME`, and put the token
   from step 2 in `~/.config/claudetrack/token`. Restart Claude Code.
   For the whole company, the same two values go into the admin console's
   managed settings instead.

## Reading the pilot data

The image has no shell, so copy the files out with a temporary debug
container, then run the usual report on your laptop:

```bash
POD=$(kubectl -n claudetrack get pod -l app.kubernetes.io/name=claudetrack -o name)
kubectl -n claudetrack debug "$POD" --image=busybox:1.36 --target=tracker \
  --profile=general -c copy -- sleep 300
kubectl -n claudetrack exec "${POD#pod/}" -c copy -- \
  tar -C /proc/1/root/data -cf - . | (mkdir -p pilot-data && tar -xf - -C pilot-data)
./report.sh pilot-data 7
```

`pilot-data/` holds work emails: keep it local and delete it after use.

## Things to confirm with the Cloud admin

- Ingress: a new load balancer as here, or a host rule on an existing one?
- NetworkPolicy only works with Dataplane V2 or Calico.
- Storage class `standard-rwo` exists on the cluster (GKE default).
- Cloud Armor policy name, if any (`backendconfig.yaml`).

## Copying the numbers to Cloud SQL for Wohlig One (optional)

Wohlig One's Claude usage pages read two tables in its own database (shared
Cloud SQL, schema `hrhub`). Wohlig One creates them; the tracker fills them
every 15 minutes with each person's daily totals and seat notes (counts and
costs only, never what anyone typed):

| Table | One row per |
|---|---|
| `claude_usage_daily` | person and IST day with any use: requests, cost, and the day's totals as JSON |
| `claude_usage_people` | person: seat type, seat fit, active days, last active, last-30-day notes |

1. The database admin makes a login that can only write these two tables:
   ```sql
   CREATE ROLE claudetrack LOGIN PASSWORD '...';
   GRANT USAGE ON SCHEMA hrhub TO claudetrack;
   GRANT SELECT, INSERT, UPDATE ON hrhub.claude_usage_daily, hrhub.claude_usage_people TO claudetrack;
   ```
2. Add its address to the secret (private IP of the Cloud SQL instance; the
   `search_path` puts the writes in Wohlig One's schema):
   ```bash
   kubectl -n claudetrack patch secret claudetrack-token -p \
     '{"stringData":{"database-url":"postgres://claudetrack:PASSWORD@CLOUDSQL_PRIVATE_IP:5432/DBNAME?sslmode=require&search_path=hrhub"}}'
   kubectl -n claudetrack rollout restart deploy/claudetrack
   ```
   If the cluster reaches Cloud SQL through the Cloud SQL Auth Proxy instead,
   run it as a sidecar and use `127.0.0.1:5432` with `sslmode=disable`.
3. Check: the log shows `cloud sql export people=N days=M` every 15 minutes.
   A failed run is logged and the next one writes the whole 90 days again.
