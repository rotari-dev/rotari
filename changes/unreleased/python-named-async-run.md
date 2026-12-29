---
kind: fixed
interfaces: [python]
---
The Python client's `run(run_name=..., async_=True)` and `retry(...)` return the started run again. They started it but then raised `ValueError: rotari run did not report a run ID`.
