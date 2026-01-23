# Dead Jobs Runbook

## Symptoms

- Files stuck in `error` state
- `GET /v1/jobs/dead` returns rows
- Alert `ShieldlyDeadJobsGrowing` firing

## Immediate checks

1. Inspect worker logs for `job_dead` entries
2. Check database health (connections, locks)
3. Verify policies are valid JSON

## Requeue workflow

1. List dead jobs:

```bash
curl -H "X-API-Key: <admin>" "http://localhost:8080/v1/jobs/dead?limit=50"
```

2. Replay specific jobs:

```bash
curl -X POST -H "X-API-Key: <admin>" -H "Content-Type: application/json" \
  -d '{"job_ids":["<job-id>"]}' \
  http://localhost:8080/v1/jobs/dead/replay
```

3. Confirm file status updates and new audit entries (`dead_jobs_requeued`).

## Escalation

- If dead jobs continue to grow, pause ingestion and inspect the policy engine.
- Increase worker capacity only after DB health is verified.
