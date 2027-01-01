---
kind: added
interfaces: [web]
---
`rotari web` can run a queue on a schedule, such as an evaluation every night. Fill a project's queue, open the project in the Web UI, and press **Schedule…**, or press **Schedule a queue** on the **Scheduled** page and choose the project: give a name, the directory the jobs run in, and a time of day or an interval. The jobs are copied, and each round runs in a project of the schedule's own name. An empty queue can be scheduled to set the time first. A round is skipped while the one before is still running, and one round makes up for a daily time missed while the server was stopped. The **Scheduled** page lists queues, node probes, and clusters in one table, and each can now run daily at a time as well as at an interval. Scheduling a queue from the page needs `--allow-terminal`. The jobs and the time are in the project's `workflow.yaml`, which you can also write by hand; see [Workflow definitions](WORKFLOW_MANIFESTS.md#workflow-definitions).
