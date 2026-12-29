---
kind: added
interfaces: [cli, web, python, mcp]
---
`rotari run --save-env` and `rotari retry --save-env` save the environment a run starts in, so that `rotari continue` can restore it if the run is interrupted. You can then continue from any shell, without activating the same conda environment or passing `--accept-environment-change`. Turn it on for every run with `save-env = true` in a config. It is off by default because the values may include secrets: they are kept in a file only you can read, which the Web UI does not show, and removed when the run finishes or is unlocked. A refused `continue` names the option.
