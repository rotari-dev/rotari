# Plan: Open the web pages of running jobs

Created: 2026-12-31
Status: Discussed with the user. Nothing is implemented. Phase 1 is next, once the
user says so.

## Purpose

Many jobs have a web page while they run: Spark, Dask, and Ray show their progress,
Jupyter and marimo are worked in, and vLLM, Gradio, and Streamlit serve a model or an
app. Others have a page on a service, such as a run on W&B. Today the user reads the
address in the log, copies it, and for a compute node builds an `ssh -L` command.

Rotari knows the job, the host it ran on, and when it ended. It can therefore lead from
the job to its page, and close the way when the job ends. That is what a general tool for
SSH tunnels cannot do, and the reason for this to be in rotari.

## What there is

| Page | Opened by | State |
| --- | --- | --- |
| Made from files that a job left: TensorBoard, MLflow, Spark History Server | The launcher, which starts the tool on an artifact | Done |
| Served by a program on the host of `rotari web` | **Ports** (WEB-101), at `http://pPORT.localhost` | Done; the user finds the address |
| Served by a job on a compute node | Nothing | Phase 2 |
| On a service, such as W&B | Nothing; the address in the log is plain text | Phase 1 |

A job's log dialog links paths of files (WEB-65), but not URLs.

## Decisions

- **Find addresses in the job's log.** It needs no change to the job, works for past
  runs, and most tools print their address. A command or option by which a job names
  its page was considered first, and is left until the log proves not to be enough.
- **Link every URL, and make buttons of few.** Logs also hold addresses of
  documentation and warnings. A button on a job or run is only for forms that surely
  are the job's own page, such as `https://wandb.ai/.../runs/...`.
- **An address of `127.0.0.1` belongs to a host.** It means the host that printed it, so
  it is compared with the attempt's recorded host before it becomes a link.
- **`spark_cluster()`, `dask_cluster()`, and `ray_cluster()` print their page's address in
  the workers' logs**, with its host: `Spark's page: http://127.0.0.1:4040 on login01`.
  The page is on the host of the user's script, which is not a job and has no log in
  rotari. The workers can learn the address from the directory in which they already
  find the cluster's key.
- **The cluster's policy is not rotari's to judge.** Rotari connects only when the user
  asks, as the user, with the user's own `ssh`. If the site refuses, its message is
  shown, and rotari tries no other way.
- **Extend Ports rather than add a page for tunnels.** An entry gains a host and the job
  it belongs to.
- **Only ports of rotari's jobs.** Forwarding to any server is what `~/.ssh/config` and
  other tools do without rotari.
- **Nothing in the guides of Spark, Dask, and Ray about opening pages.** That is a feature
  of the Web UI, and `docs/WEB.md` describes it.

## Phases

### 1. Addresses in logs

1. In the log dialog, `http://` and `https://` URLs are links that open in a browser tab.
   They must work where paths are not links: without an editor, and in a static export.
2. A loopback address opens through Ports, if the attempt ran on the host of
   `rotari web` and the port is open to this user (WEB-101 decides).
3. For a job that is running on another host, the dialog shows the address with its
   host, and a command to copy, for the user's own computer:

   ```sh
   ssh -J LOGIN_HOST -L 8888:127.0.0.1:8888 gpu-03
   ```

   The command must not be one to run on the login node: `ssh -L` there opens the port to
   every user of that node.
4. The three clusters print their page's address, from `WorkerCluster`.

Then, if it proves useful, buttons for a few services, W&B first.

### 2. Ports of compute nodes

| Name | Where | Job | State |
| --- | --- | --- | --- |
| Spark | this host :4040 | - | open |
| Jupyter | gpu-03 :8888 | `notebook`, running | connected, **Disconnect** |
| vLLM | gpu-07 :8000 | `serve`, ended | closed with the job |

- **A click connects**, and nothing connects by itself.
- **Nothing listens on the host of `rotari web`.** The connection goes through the input
  and output of `ssh`, as with `ssh -W`, not through a forwarded port that others on that
  host could use.
- **The port must be this user's on the node**, looked up once before connecting:

  1. `ssh NODE 'id -u; cat /proc/net/tcp /proc/net/tcp6'` gives the user's number there,
     which can differ from the one on this host, and the listening sockets with the
     number of the user of each. Any user can read them.
  2. The host of `rotari web` judges the answer, with the parser that Ports uses
     ([find_linux.go](../../internal/portlistener/find_linux.go)), which now reads only
     this host's files. As in WEB-101, every socket that could answer must be this
     user's. If one is not, or the answer cannot be read, rotari does not connect, and
     says why.
  3. `ssh -W 127.0.0.1:PORT NODE` connects.

  This protects the user, not the owner of the other program: a page taken for one's own
  Jupyter would get its token. Nothing of rotari has to run on the node.

  Between 1 and 3 the port can change hands. WEB-101 closes that gap on this host by
  looking again after connecting, which on a node would need a program of rotari's there.
  The gap is accepted: the address comes from the log of the user's own running job, so
  its program would have to end, and another user take its port, within that moment.
- **Only while the job runs.** Afterwards the number may become another user's, so the
  connections are closed when the job ends.
- **It can be turned off**, by a setting that a project's files cannot turn on.

## Open questions

- **The name of a relayed port.** `pPORT.localhost` has no place for a host. Two nodes can
  both use 8888, and each needs a site of its own.
- **Where the setting goes, and its default.** As a click is needed anyway, on may be
  acceptable.
- **`srun --overlap`** enters the user's own allocation, and may be allowed where `ssh` to
  nodes is not. It is for Slurm only, and older versions lack it. Add it if `ssh` proves
  to be refused in practice.
- **Which host name to connect to.** An attempt records its hosts, and for Slurm also the
  node's name; they can differ, and a job can have several.
- **The login host in the command to copy.** The server knows its own name, not the one by
  which the user's computer reaches it.
- **Secrets in addresses.** Jupyter prints `?token=`. The link needs it, but the list of
  ports, which is kept in a file, must not store it.
- **Whether the script's host can be named** so that it matches the host of `rotari web`,
  for the clusters' printed address.

- **How often to look the port up.** A page makes many connections, and each lookup is one
  more `ssh`. Once for each opening of the page, or an answer kept for some seconds, may
  do.
- **Jobs in containers.** A program with a network of its own is not in the node's list,
  and `ssh -W` does not reach it either. Say so rather than that nothing listens.

## Tests

- Phase 1: conformance tests for a URL, a loopback address on the same host, on another
  host, and of an ended job; links that hold characters of HTML; and a URL at the end of
  a sentence or in brackets.
- Phase 2: a second host is needed. The SSH executor's integration test is where to start;
  a cluster that refuses `ssh` to its nodes must be tried as well.
  Unit tests cover the lookup's answers: this user's port, another user's, both on one
  number, none, IPv6 only, no `tcp6` file, and an answer that is cut off.
