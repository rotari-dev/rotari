---
kind: fixed
interfaces: [python]
---
`Rotari()` uses the executable installed with the package when `rotari` is not on `PATH`, as when a virtual environment's Python runs without activation; it raised `FileNotFoundError`. `add()` refuses a string as the command instead of splitting it into letters, and its error for an unknown option such as `partition=` points to `executor_options`.
