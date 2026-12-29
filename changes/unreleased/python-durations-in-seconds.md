---
kind: changed
interfaces: [python]
---
The Python client accepts a number of seconds for durations, as in `run.wait(timeout=60)` or `add(..., timeout=60)`, besides text such as `"5m"`. The number `0` as the `timeout` of `wait()` now means not to wait, as in `concurrent.futures`; it meant no limit, which `None` still does.
