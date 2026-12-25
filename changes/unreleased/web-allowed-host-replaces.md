---
kind: changed
interfaces: [web]
---
`rotari web --allowed-host` on the command line now replaces the names set in the config or `ROTARI_WEB_ALLOWED_HOST`, as every other repeated option does. Before, it added to them. To keep the configured names, give them on the command line too.
