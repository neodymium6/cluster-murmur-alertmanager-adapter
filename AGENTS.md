# Project Guidance

This repository is intended for public release. Keep source, tests, examples,
documentation, and history environment-neutral.

## Safety and privacy

- Never commit credentials, private keys, access tokens, real internal domains,
  private IP addresses, cluster names, hardware identifiers, or personal
  contact details.
- Use RFC 5737 addresses, `example.com`, `example.invalid`, and clearly fake
  identifiers in examples and tests.
- Keep real deployment overlays, alert mappings, certificates, encrypted
  Secrets, and endpoints in the operator's private infrastructure repository.
- Do not deploy this project or connect it to live infrastructure without
  explicit approval for the exact environment and revision.

## Product boundary

- Accept only the fixed Alertmanager webhook contract over authenticated TLS.
- Emit only allowlisted normalized events to Cluster Murmur on IPv4 loopback.
- Do not expose generic HTTP forwarding, prompts, personas, tools, shell, or
  arbitrary destinations.
- Never forward raw annotations or unreviewed labels.
- Keep input, concurrency, time, retry, and response sizes bounded.

## Development

- Run `just check` before committing.
- Use Conventional Commit messages.
- Write code, comments, commits, and repository documentation in English.
