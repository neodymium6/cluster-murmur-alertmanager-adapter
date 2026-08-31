# Security Policy

## Supported versions

Only the latest prerelease receives best-effort security fixes while the
project remains pre-1.0.

Deployments must pin an immutable image digest and review the exact adapter
configuration, TLS certificate, credential projection, Cluster Murmur release,
NetworkPolicy, and Alertmanager receiver.

## Security boundary

The adapter accepts only one bounded Alertmanager webhook over authenticated
TLS and emits only normalized allowlisted events to Cluster Murmur on IPv4
loopback. Generic HTTP forwarding, arbitrary destinations, raw annotation
forwarding, command execution, and infrastructure access are out of scope.

Runtime credentials and real mappings do not belong in this repository. Logs
must not contain request bodies, alert names, labels, annotations, facts,
fingerprints, endpoints, or credentials.

## Reporting a vulnerability

Use the private security-advisory feature of the repository. Do not include
credentials, private infrastructure output, or personal data in a public issue.
