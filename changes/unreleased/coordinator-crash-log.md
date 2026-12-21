---
kind: added
interfaces: [cli, server, web, mcp]
---
A run's coordinator now keeps its own output in `coordinator.log` in the run directory instead of discarding it, so a coordinator that crashes leaves its Go crash report with the run. For an interrupted run with no recorded stop, `show`, its JSON (`interruption.crash`), the Web run page, MCP, and the ending of a synchronous `run` or `wait` name the crash, for example `it crashed: panic: ...`, and `rotari bug-report` includes the end of the log.
