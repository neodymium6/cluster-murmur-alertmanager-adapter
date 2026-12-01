# Design

## Trust boundary

The adapter is trusted to interpret one Alertmanager payload and supply facts
to Cluster Murmur. It therefore minimizes interpretation rather than acting as
a general transformation language.

Alert names must exist in the static mapping. The mapping supplies the event
subject, group, and human-readable summary. Only `alert_name`, `state`, and the
static `summary` enter event facts. Alert labels select only `alertname` and
`severity`; annotations and all other labels are validated for boundedness but
are not forwarded.

## Transport boundary

The inbound listener requires TLS 1.2 or newer and one Bearer credential before
the request body is read. It accepts only `POST /api/v1/alerts`, a known body
length, JSON media type, one request per connection, and a bounded Alertmanager
version 4 document, including Alertmanager's bounded `routeLabels` and `notification_reason`
fields. Both are validated but never forwarded. Header, body,
connection, concurrency, and time limits are fixed in code.

The outbound client can connect only to IPv4 loopback and the configured port.
It disables environment proxies and redirects. Each mapped alert is submitted
sequentially. If a later submission fails, Alertmanager may retry the whole
webhook; Cluster Murmur's idempotency contract makes already accepted events
safe duplicates.

## Failure behavior

Authentication, malformed input, unsupported schema, and input bounds fail
closed. Unknown but valid alert names are intentionally dropped with a
successful response so that operator allowlisting does not make unrelated
Alertmanager integrations fail. Any failed mapped-event submission makes the
webhook request fail and eligible for Alertmanager retry.

Logs contain only fixed outcomes, stable error classes, and aggregate mapped
or dropped counts. Payloads, labels, annotations, facts, fingerprints,
credentials, endpoints, and alert names are excluded.
