-- Used by credentials/ops/disk-alert.sh (host cron job) to email root-disk alerts.
INSERT INTO "EmailType" ("Id", "Subject", "HtmlTemplate")
VALUES (
    'disk_alert',
    '[qex host] Disk usage alert',
    '<html><body><p><b>{{.Status}}</b>: root disk on host <b>{{.Host}}</b> is at <b>{{.UsedPct}}%</b> (threshold {{.Threshold}}%).</p><p>Used {{.Used}} of {{.Size}}, {{.Avail}} free. Checked at {{.CheckedAt}}.</p><p>Elasticsearch blocks shard allocation at 85%, relocates at 90% and makes indices read-only (Kibana login fails) at 95%.</p><p>Largest consumers:</p><pre>{{.TopUsage}}</pre><p>See /root/workspace/incidents/2026-12-21-kibana-login-failed-metricbeat-no-retention.md</p></body></html>'
)
ON CONFLICT ("Id") DO NOTHING;
