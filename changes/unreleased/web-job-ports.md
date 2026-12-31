---
kind: added
interfaces: [cli, web]
---
The web page of a running job on another host, such as Jupyter or vLLM on a compute node, opens from its log in a tab of the Web UI: click its address, then **Open**. `rotari web` connects with your own `ssh`, only when you ask and only to a port that is yours there, and closes the page when the job ends; **Ports** lists it until then. Nothing needs forwarding by hand. It needs the terminal, and `rotari web --terminal-job-ports=false` turns it off.
