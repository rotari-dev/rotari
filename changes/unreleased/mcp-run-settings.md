---
kind: fixed
interfaces: [mcp]
---
Agent-profile runs now honor configured execution settings such as retry
counts, executor options, watched directories, and whole-array retries.
Preview shows their sources and must be repeated if they change. Configured
job selectors and actor are ignored with a warning.
