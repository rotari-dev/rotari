---
kind: added
interfaces: [cli, web, mcp, python]
---
`rotari host-report` and the Web Host report page now show what the newest probe with requirements found on each host, those not met first, such as `NOT MET writable /data: write timed out` (`probe.checked` in JSON). Before, a host whose probe had just failed showed only its driver, memory, and free space.
