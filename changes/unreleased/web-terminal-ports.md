---
kind: added
interfaces: [web]
---
A program in the Web terminal that prints where it listens, such as `http://127.0.0.1:8000`, can be opened from the browser: the pane offers **Open**, and a click on the address opens it too, at `http://p8000.localhost` through the port `rotari web` already uses, so `ssh -L` needs to forward nothing else. **Ports** in the terminal's bar lists the opened ports with whether each runs now, and keeps them across restarts. Only your own programs on the host of `rotari web` open, and only while the Web UI is open as `localhost`.
