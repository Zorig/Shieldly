# Alert Routing

This project ships example alert rules in `observability/alerts.yml`. Alerts should be routed to the on-call rotation and linked to runbooks.

## Suggested routing

- Warning alerts -> on-call Slack channel with runbook link
- Critical alerts -> pager escalation

## Runbook links

- Dead jobs: `docs/runbooks/dead-jobs.md`
- API key rotation: `docs/runbooks/api-key-rotation.md`
- Audit export: `docs/runbooks/audit-export.md`

## Escalation policy

- Page on sustained error rate or sustained dead-job growth
- Escalate to engineering lead if unresolved after 30 minutes

## Alertmanager example

```yaml
route:
  receiver: oncall-slack
  routes:
    - match:
        severity: warning
      receiver: oncall-slack
    - match:
        severity: critical
      receiver: oncall-pager

receivers:
  - name: oncall-slack
    slack_configs:
      - channel: "#oncall"
        send_resolved: true
  - name: oncall-pager
    webhook_configs:
      - url: "https://pager.example.com/ingest"
        send_resolved: true
```
