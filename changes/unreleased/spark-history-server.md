---
kind: added
interfaces: [web]
---
The Web UI can open Spark's own pages about sessions that have ended: **Spark History Server** is a new built-in service for artifacts that are directories named `spark-events`. In `launchers.toml`, the new setting `strip_prefix = true` is for services that write the base path into their links but do not serve under it.
