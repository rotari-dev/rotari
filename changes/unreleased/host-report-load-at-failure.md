---
kind: added
interfaces: [cli, web, mcp, python]
---
`rotari host-report` and the Web Host report page now show, beside each of a host's newest failures, its load and available memory as that attempt finished, such as `at failure: load 182.4 (32 CPUs), memory 3.1 of 251.0 GiB available` (`node_at_finish` in JSON). They are that moment's values, not the host's current state, and decide no cause or `--exclude` suggestion.
