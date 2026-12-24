---
kind: added
interfaces: [cli, web]
---
`rotari probe-hosts --partition` takes several partitions, comma-separated, such as `--partition gpu,cpu`: a node in more than one is probed once, submitted to the first that lists it. `--exclude-hosts HOST,...` leaves hosts out, and a scheduled probe takes the same as `partition = "gpu,cpu"` and `exclude_hosts = [...]`. On the Host report page, Scheduled probes now sits above Failures over time, folded until opened with +; its Add schedule form picks the state directory and executor from lists, and describes each field with an example.
