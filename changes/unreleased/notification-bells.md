---
kind: changed
interfaces: [cli, web]
---
Every project in the Web UI's sidebar now has a notification bell, as basedirs do, and a bell that is off stops all its notifications: the inbox, desktop, Webhook, and notification command, and `rotari notifications`. Before, a basedir's bell only chose what the inbox and desktop showed, always included the basedir on the page, and was forgotten when `rotari web` restarted. Bells are now kept in the master directory, so they last and are the same in every browser. A scheduled queue's or node probe's bell is also on the **Scheduled** page.
