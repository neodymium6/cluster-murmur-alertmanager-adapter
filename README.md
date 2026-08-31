# Cluster Murmur Alertmanager Adapter

Cluster Murmur Alertmanager Adapter is a narrow bridge from the Alertmanager
webhook format to the normalized external-event API introduced by Cluster
Murmur `v0.2.0-alpha.13`.

It is deliberately not a generic webhook transformer. The server accepts one
fixed authenticated HTTPS route, selects only explicitly mapped alert names,
constructs bounded facts from operator-owned static configuration, and submits
events only to Cluster Murmur on IPv4 loopback. Raw annotations, arbitrary
labels, prompts, personas, tools, routes, credentials, and caller-selected
destinations are never forwarded.

## Runtime shape

The intended deployment is a sidecar in the same Pod as Cluster Murmur:

```text
Alertmanager
    |
    | HTTPS + Bearer
    v
adapter POST /api/v1/alerts
    |
    | HTTP loopback + dedicated Bearer
    v
Cluster Murmur POST /v1/events
```

The adapter also exposes value-free `GET /livez` and `GET /readyz` probes on
the same TLS listener.

## Configuration

The exact JSON configuration is operator-owned. See
[`examples/config.example.json`](examples/config.example.json). Each alert name
maps to one portable Cluster Murmur subject, one existing event group, one
static bounded summary, and the accepted severities. Unknown alerts and
non-accepted severities are acknowledged but dropped.

Start the server with mounted files:

```text
cluster-murmur-alertmanager-adapter serve \
  --config /etc/adapter/config.json \
  --listen-port 18443 \
  --tls-cert-file /run/secrets/server/tls.crt \
  --tls-key-file /run/secrets/server/tls.key \
  --inbound-token-file /run/secrets/server/webhook-token \
  --murmur-port 18081 \
  --murmur-token-file /run/secrets/ingestion/token
```

The destination is always `http://127.0.0.1:<port>/v1/events`; no proxy or
arbitrary destination URL is supported.

## Event identity

One event is produced for each mapped alert. Its idempotency key is derived
from the Alertmanager fingerprint, original `startsAt` value, and per-alert
status. Repeated firing notifications therefore remain exact retries, while a
resolved notification becomes a separate event. Cluster Murmur remains the
owner of durable deduplication, trigger matching, cooldowns, conversation
budgets, generation, and publication.

## Development

Enter the pinned development environment and run the complete gate:

```text
nix develop
just check
```

## Status

This project is prerelease software. Pin an immutable OCI digest and review the
exact private configuration, TLS boundary, mounted Secrets, NetworkPolicy, and
Alertmanager receiver before deployment.
