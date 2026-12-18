# Security Policy

## Supported versions

Only the latest published release receives security fixes.

| Version | Supported |
|---------|-----------|
| 0.5.x   | ✅ |
| < 0.5.0 | ❌ |

## Reporting a vulnerability

Please report vulnerabilities privately via
[GitHub Security Advisories](https://github.com/NPUniverseDev/npu-optimize/security/advisories/new)
("Report a vulnerability") instead of opening a public issue.

Include: affected version, OS/architecture, reproduction steps, and impact.
You can expect an acknowledgement within a few days. Fixes are released
through the normal Release Please flow (see `CHANGELOG.md`); coordinated
disclosure timing is agreed with the maintainer.

`npu-optimize` downloads the `llama-bench` binary and (in `benchmark`) a
proxy GGUF at runtime. If a download-integrity issue is found in that flow,
treat it as a security report.
