# Service SLOs and Capacity Targets

## SLOs

- HTTP p95 latency: < 500ms for `/v1/*`
- HTTP error rate: < 1% sustained over 10 minutes
- Job processing: < 2% failed jobs in 15 minutes

## Capacity targets

- Default worker count: 4
- Target ingestion rate: 50 req/s per tenant (tune with rate limits)
- DB connections: at least 2x worker count

## Alert thresholds

- High error rate > 5% for 10 minutes
- p95 latency > 1s for 10 minutes
- Job failures > 10 in 15 minutes
