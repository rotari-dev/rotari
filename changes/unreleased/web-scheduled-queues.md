---
kind: added
interfaces: [web]
---
`rotari web` can run a queue on a schedule, such as an evaluation every night. Fill a project's queue, open the project in the Web UI, and press **Schedule…**, or press **Schedule a queue** on the **Scheduled** page and choose the project: give a name, the directory the jobs run in, and a time of day, an interval, or a time to run once. The jobs are copied, or for a schedule that runs once leave the queue, and each round runs in a project of the schedule's own name. An empty queue can be scheduled to set the time first. A round is skipped while the one before is still running. The **Scheduled** page lists queues, node probes, and clusters in one table, and each can now run daily at a time as well as at an interval. Scheduling a queue from the page needs `--allow-terminal`. The jobs and the time are in the project's `workflow.yaml`, which you can also write by hand; see [Workflow definitions](WORKFLOW_MANIFESTS.md#workflow-definitions).
