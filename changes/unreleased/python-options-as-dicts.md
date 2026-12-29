---
kind: added
interfaces: [python]
---
Options of `KEY=VALUE` pairs take a dict in the Python client, as in `add(..., env={"LR": 0.1})`: `env`, `set_env`, `smoke_env`, `tag`, `filter_tag`, `require_free`, and `tag_concurrency`. A dict for any other option raises `TypeError`.
