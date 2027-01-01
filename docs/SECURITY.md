# Security model

Rotari assumes a trusted single-user or HPC/lab environment. The Web UI token
provides HTTP authentication, not encryption.

## State-file permissions

`--basedir/-b`, `--masterdir`, and their contents (queues, metadata, locks,
job output and status, wrapper scripts) default to shared `0755`/`0644`
permissions, because colleagues on the same cluster commonly share a job's
log path directly.

Set `ROTARI_PRIVATE_STATE=true` for owner-only `0700`/`0600` permissions to
keep job commands, working directories, and output private. This affects only
newly created paths, which are not re-chmodded later, and applies to the whole
`--basedir/-b`.

## Supervisor

A run's supervisor opens no socket or port. Only the `run` command that
started it talks to it over inherited pipes. This works where Unix sockets are
blocked and with base directories of any length.

While it runs, the supervisor holds
`<basedir>/projects/<project>/supervisors/<instance-id>/server.lock`
and records its PID in `server.pid`
next to it. A failed start is recorded in `<basedir>/server.log`.

## Web UI authentication and transport

With job control, which is on by default, `rotari web` always requires a
token, even on `127.0.0.1`: other users of a shared host can reach loopback
ports, and a job-control request can change what runs, including the command
rotari runs when a run ends. Without `ROTARI_WEB_AUTH_TOKEN` or
`--auth-token`, it generates one and prints, once, on stderr, a URL that signs
in with it (`/_auth/login?token=TOKEN`); opening it starts a session and
redirects to a URL without the token, with no `Referer`. A token you set is
never printed. Only `--allow-control=false` serves without a token; bind such
a read-only server to `127.0.0.1`.

Browser login and session cookies work over plain
HTTP only on a direct loopback connection: a browser on the same host opening
`http://localhost` or `http://127.0.0.1`, with no proxy headers. Everywhere
else, use HTTPS through a trusted reverse proxy; browser login is refused over
other plain HTTP. API token credentials are also unencrypted over HTTP, so use them only on a
trusted network or over HTTPS. Prefer the environment variable so the token
does not appear in the process list.

### Requests from other sites

A browser sends a page's requests to any address, loopback included, and a
form or simple request from another site needs no CORS preflight. So every
request that is not `GET` or `HEAD` must, whatever the flags:

- name a `Host` of `localhost`, `127.0.0.1`, `[::1]`, a specific `--host`, or
  an `--allowed-host` name, against DNS rebinding (else `421`);
- carry an `Origin` equal to its own scheme and host, or, without `Origin`,
  authenticate with `X-Rotari-Token` or a bearer token, which a browser never
  adds by itself (else `403`);
- for `/api/` and `/_server/`, be `Content-Type: application/json`, which a
  page on another site cannot send without a preflight the server never grants
  (else `415`).

These checks come before the token and before any handler reads the body.

`rotari run --save-env` writes the values of the run's environment, secrets
included, to `saved_environment.json` in the run's directory until the run
finishes or is unlocked. Only its owner can read it (`0600`), but a backup or
an administrator can hold a copy. It is off by default.

Environment variable values are never exposed over HTTP. Project and run
pages do show raw global/workspace/basedir/project config sources and saved
merged run file-config snapshots, which may contain secrets. Static exports
include those contents as well; share them only with trusted readers. A
run's `notifications.toml` snapshot is the exception: it, the run's
`/api/config?run_id=`, and static exports show the notification command's
`argv` and the Webhook URL as `<redacted>`, also for runs started before this
rule. The whole file is kept as `notifications.private.toml` in the run
directory with mode 0600, and `notify-command.log` names the program
without its arguments. A notification command never receives
`ROTARI_WEB_AUTH_TOKEN` or `ROTARI_WEBHOOK_URL`, and a failed Webhook is
reported without its URL.

The notification settings UI visually masks a saved webhook URL and does not
return it from its read API. This does not encrypt the connection: a
replacement URL is sent to the Web server when saved. Use HTTPS through a
trusted reverse proxy whenever the browser-to-server network is not trusted.

### Why the session cookie has no `Secure` on direct localhost

The session cookie carries `Secure` over HTTPS and through an HTTPS proxy, but not on a
plain HTTP connection directly to `localhost`. This is deliberate, and is often mistaken
for a weakness, so here is the reasoning.

`Secure` is an instruction to the browser: use this cookie only over HTTPS. It exists to keep
a cookie from being read in transit, and traffic to `localhost` does not leave the machine.
It says nothing about who may connect. Rotari itself decides that on every request: a browser
session is accepted only over HTTPS or a direct loopback connection, whatever the cookie says.

Browsers differ here. Chrome and Firefox treat `localhost` as secure and accept a `Secure`
cookie over plain HTTP. Safari does not: it discards the cookie, so correct credentials return
to the sign-in form with no error, and we know of no Safari setting that changes this. Omitting `Secure` on
direct loopback makes Safari work, and leaves those browsers' behavior as it already was.

What this does not change:

- Another machine opening the server over plain HTTP is still refused.
- Another user of a shared host who connects to the server's loopback port still needs the
  token.

What to keep in mind: a browser's cookies do not distinguish ports, so a cookie for `localhost`
also goes to other services the same browser opens on `localhost`, as it already does in
Chrome and Firefox. With SSH forwarding, `localhost` means the machine running the browser, not
the server, so other users of the server are out of reach unless you forward a port of theirs
and open it. Do not open a service you do not trust on the same host name, or use HTTPS.

### Web event history

Live `rotari web` and `rotari tableview` servers append startup and
authentication outcomes to `<masterdir>/web-events.jsonl`. The file is mode
`0600`, rotates at 1 MiB, and is collected by `rotari bug-report`. It records
the server executable's identity and listener settings, and enough about a
sign-in decision to distinguish an accepted cookie from an absent, unknown,
expired, or transport-refused session.

The history never contains the Web token or submitted password, a session or
launch cookie value, the submitted user name, URLs or query strings, proxy
header values, client addresses, or artifact-root paths. It does include a
user agent cut to 256 bytes, the listener host and port, process ID, executable
SHA-256 and modification time, and counts of registered basedirs and artifact
roots. Anyone who can read the master directory can read this operational
metadata. Static exports write no event history.

## Script on Web UI pages

Live Web UI and Table viewer pages send a `Content-Security-Policy` that runs only
their own scripts and limits requests to the same origin, as a second line of
defense if a stored value ever became markup. It does not cover a static export,
which has no response headers, or a launched service, which serves its own pages
on the same origin.

Viewers and launched services are shown in frames of the page at `/_views/`, which
opens only addresses of the same server. Live pages, and the sign-in page, which a
tab shows once a session has ended, can be framed by the same origin only.

## Artifact files and static exports

`rotari run` reads the configuration files, shell scripts, and Python files a
job names, as the user running it, to find the paths the job uses. It records
only those paths in each attempt's `artifacts.json`, never the files'
contents.

The live Web UI serves the contents of recorded files and directories under
each job's working directory and under the directory holding its basedir.
Anyone who can open the Web UI can read them; with job control enabled, they
can also add a job that names another file there. The Web server reads files
as the user running it, whoever views the page.

Whoever can write a project's state decides what its jobs record. Therefore,
for a basedir another user can write (group-writable, or owned by someone
else), neither the working directory nor the basedir's parent is served; only
`--artifact-root` is served. Paths outside the allowed roots, and symlinks
leading out of them, are not served unless `rotari web --artifact-root DIR`
allows them. Keep such roots narrow. With `--allow-terminal`, over HTTPS or a
direct loopback connection, symlinks are followed wherever they lead, since
whoever can make such a request could read the target from a shell; which
recorded paths can be named does not change, and a static export never
follows them. SVG files are shown only as images, so
their scripts do not run.

A document in a note ([Documents in notes](WEB.md#documents-in-notes)) is shown to
everyone who can open the Web UI, whatever directory it was copied from. Its HTML
may run scripts, in a sandbox with an origin of its own: they cannot read the
Web UI, use its session, or call its API, and the page's policy lets them load
and send nothing over the network. A browser sends no session cookie from such a
page, so its files have addresses that hold a random ticket. Whoever has such an
address can read that one document without signing in, for at most 12 hours,
until the server stops or someone signs out.

A static export contains only paths unless it is made with
`--static-artifact-contents`, which copies files into the export. Anyone who
can read the export, such as a published site, can then read those files. The
command reports how many files and bytes it copied.

**Open in VS Code**, or the editor chosen in Settings, makes the browser open a URL
of one of four fixed editors, such as `vscode://`; the server runs
nothing. For an artifact, the server answers its path only where it would serve
its contents, and for a path in a job's log, whether it is a file only under the
same directories, unless the terminal is on, where any path may be asked about as
in a shell. The SSH host in the URL comes from the browser's storage, which a
launched service, on the same origin, can write; the page refuses one that is
not a plain `[USER@]HOST`, such as one `ssh` would read as an option. A service
could still make it another host's name, which the editor would connect to, or
choose another of the four editors.

`rotari tableview --static-dir` likewise copies the table's rows and the
image, audio, video, and PDF files its cells name into the snapshot, and
reports how many it copied.

## Launching services and commands

Launching is on by default since rotari v0.1.37 (`--allow-exec=false` turns
it off). `rotari web --allow-exec` lets anyone who can
sign in run the built-in services (TensorBoard, Jupyter Lab, MLflow, Aim,
Streamlit, Datasette, marimo, Panel, Gradio, VS Code for the Web, Spark History Server) and commands registered in your global `launchers.toml`, as you,
against the job artifacts the Web UI may serve. See
[Launching commands](WEB.md#launching-commands).

The browser and API only name a registered command and an artifact, or, with
`--allow-terminal` as well, a running shell, whose directory now the server looks
up; that runs nothing the shell could not run itself, as the same user. Command
text, working directories, and modes come only from `launchers.toml` and, for
an app, from its note (below). rotari reads `launchers.toml`
only if no other user can write or replace it. The listed
artifact roots limit what can be selected, not what a command does: a command
has all your file permissions, and a path can change between the check and
the command opening it.

`--allow-exec` also lets `rotari web` submit
[scheduled probes](RUNNING.md#scheduled-probes) as you: only `rotari probe`
with the checks in a state directory's `probe-hosts.toml`, which rotari reads
only when you own it and no one else can write it. It also logs in, with your
own `ssh`, to the clusters in the global `clusters.toml`, read under the rule
for `launchers.toml`, and runs `rotari continue --all` there
([Continue runs of a cluster](RECOVERING.md#continue-runs-of-a-cluster-automatically)).
Whoever holds the Web token of a server with job control can edit that list.
It also runs your [scheduled queues](SCHEDULES.md),
whose files are read under the same rule as `probe-hosts.toml`. They hold any
command, so the page makes one or changes its jobs only when the server also
has `--allow-terminal`, which gives a shell anyway; without it, the page can
still turn one on or off, move it, or delete it.

Launching needs job control, so it always has a token. With launching enabled,
`rotari web` applies the `Host` check to every request, `GET` included, and
the `Origin` check to WebSocket handshakes as well as to every request that is
not `GET` or `HEAD` (see [Requests from other sites](#requests-from-other-sites)).
Launched commands get neither the Web token nor stdin.

A launched service is served from the Web UI's own origin under `/_launch/ID/`,
behind the same token. Requests reach it without the `Authorization` or
`X-Rotari-Token` header. Its pages, however, run with the Web UI's origin and
can call the rotari API as the signed-in browser. Treat a registered service
as trusted code, like the command itself.

An app in a note ([Apps in notes](WEB.md#apps-in-notes)) is the one command
that `launchers.toml` does not name. Whoever can run `rotari notes` as you, such
as an AI agent, can put one in a note; it runs only when someone signed in to the
Web UI presses **Start app**, below its whole command. The Web API cannot add an
app or change one, and a start names the revision that was shown, so a command
changed in between does not run. rotari refuses it when another OS user could
write the note, the app's directory, or a file there that the command names. It
does not check what else the app reads or the programs it runs, and the command
may name a script whose content the page does not show: start an app only if you
trust who wrote it. It runs as you and, like every launched service, its pages
have the Web UI's origin. It can require the `ROTARI_LAUNCHER_TOKEN` that the
proxy sends it as `X-Rotari-Launcher-Token`, to refuse other users of the host.

The proxy connects only to the launch's own `127.0.0.1` port. Before each new
connection, it checks that the listening process belongs to the launch
(through `/proc` on Linux, `/usr/sbin/lsof` on macOS).

A launched service also listens on that loopback port, which other users of
the host can reach directly without rotari's token. A service that can require
a secret should use the launch's `ROTARI_LAUNCHER_TOKEN`, which the proxy
presents through `proxy_headers`, as is or as HTTP Basic credentials, and can
read it from the private `ROTARI_LAUNCHER_TOKEN_FILE`. The built-in Jupyter Lab, marimo, and VS Code for the Web do use the token, so
what runs code serves only through the proxy. VS Code for the Web also puts the token in a
browser cookie that its page reads, which other pages from the same rotari
address may be able to read. TensorBoard, MLflow, Aim, Streamlit,
Datasette, Panel, Gradio, and Spark History Server cannot, so another user who finds their port can read what they show.
No built-in passes the token in a process's arguments, which other users can
read.
WebSocket handshakes, used by services such as Jupyter and Streamlit, need
the same `Origin` as other mutating requests.

Launched-command output stays in a private `0700` directory under `$TMPDIR`
until the Web server stops. A later `rotari web --allow-exec` removes
directories that a killed server left behind. `rotari web --allow-exec` does
not start when another user could replace that directory: `$TMPDIR` and every
directory above it, following symlinks, must be owned by you or root and not
writable by group or others, unless sticky like `/tmp`.

## The Web terminal

The terminal is on by default since rotari v0.1.37 (`--allow-terminal=false` turns it off; so does
`--allow-control=false`, which serves read-only without a token). `rotari web --allow-terminal` gives anyone who can sign in a shell
as you, with all your file permissions, so a leaked token is worth more with it on. Like launching,
it requires job control, so always a token, and checks `Host` and `Origin`. Its connection also requires HTTPS or
a direct loopback connection, even with an API token, which the rest of the API accepts over plain
HTTP. The shell's environment leaves out the Web token.

Who can turn it on matters as much. `allow-terminal`, `allow-exec`, and `allowed-host` are read from
the command line, the environment, the global config, and a file named with `--config`, never from a
workspace `.rotari.toml`, a basedir config, or a project config, which other people or a cloned
repository may have written; such a config may only turn `allow-terminal` or `allow-exec` off. With job control on, the default, the same goes for `host` and
`auth-token`, so such a file cannot expose the server on another address or behind a token someone
else knows. `rotari web` warns of each value it ignores. The global config and a `--config` file count only when
no other user can change them, by the check `launchers.toml` passes (owned by you or root, and neither it nor a
directory leading to it writable by group or others, sticky directories excepted); one that fails is read like a
project config for these options, with a warning naming the reason.
The Web UI's Settings can save the global config, but never its `auth-token`, so whoever can reach
that page cannot choose the token that the terminal and launchers require.

Signing in is the entrance: there is no second prompt. A page's script could reach the shell if a
stored value ever became script, which [the page policy](#script-on-web-ui-pages) exists to prevent,
and a launched service's own pages, which that policy does not cover, can reach it just as they can
call the API. Treat them as trusted code either way.

The terminal panel's Explorer lists any directory the page names and lets the Table viewer open any file, by
path, under the same token, `Host` check, and HTTPS-or-loopback rule as the shell. That reads nothing a shell
on the same server could not, so it widens nothing; without `--allow-terminal`, neither is offered. The
Explorer's changes to files (making, renaming, moving, copying, deleting) are the same: `POST` requests with a JSON
body, which a page on another site cannot send without a preflight the server never grants, behind the same
checks, and nothing a shell could not do. Downloads and uploads are too: a download is a `GET` that a page on another
site can start but not read, and an upload needs an `application/octet-stream` body, which a form cannot send.

The Table viewer's **Edit** saves files under the same rule: only with `--allow-terminal`, behind the same
checks, and by a `PUT` with a JSON body. It follows symbolic links, as a shell would, and refuses rotari's own
state and the saved environment of a run. Making, renaming, moving, and deleting files there is a `POST` with a JSON
body under the same rule. It names files only inside the directory the page was opened on, and refuses to move or
delete a rotari state directory or a folder that holds one the server lists.

**Recent directories** (`GET /_terminal/shells/ID/dirs`) answers, behind the same checks, the directories a
project's shells have been in and where its runs started. The server keeps those directories in memory only, never
on disk, and forgets them when every shell ends; it records nothing that is typed. **Commands** of another basedir or project
(`GET /_terminal/shells/ID/commands`) answers, behind the same checks, the command lines that group's shells ran, as
their shells marked them, kept in memory only and forgotten the same way, for anyone who can sign in to the terminal.

Links in a shell's output (`POST /_terminal/shells/ID/links`) are found the same way: the page sends words from the
screen, at most 64 at once, behind the same checks and with a JSON body, with the directory the shell said a command
ran in (OSC 7), and the server answers which name a run, a job, or a path that exists, there or absolute. That tells
nothing a shell on the server could not. The directory is only output a shell printed, so a file shown with `cat` can
say a false one, which at worst links a path wrongly, as a false mark draws a false block. A link a program prints
with OSC 8 is asked about the same way when it is a `file:` path; the page opens no other scheme, and asks you, with
the address shown, before opening any web address from the terminal, since any output, `cat` of a file included, can
print one and an OSC 8 link's text can hide it. An address of this host whose own text you click opens without that
question, as below.

### Ports opened from the terminal

A program that listens on a port of this host opens at `http://pPORT.localhost`, through the port of `rotari web`.
What a shell prints decides nothing: before and after each connection, rotari checks on the host that every socket that
could answer is yours (the socket's user in `/proc/net/tcp` on Linux; `/usr/sbin/lsof` and `/usr/sbin/netstat` on
macOS), and connects only to a loopback address. A port of another user is refused, and so is the port of `rotari web` itself.

The program's page is another site to the browser, unlike a [launched service](#launching-services-and-commands)'s. It does not get the
Web UI's session cookie, and cannot read or call the rotari API or the terminal. It has a session of its own, for that port
alone: the Web UI hands the browser a ticket that works once within a minute, in exchange for an `HttpOnly`,
`SameSite=Lax` cookie that lasts up to 12 hours. An API token does not open a port. Signing out, or **Remove** in the
list, ends the session and its open connections. A link on another page can lead a signed-in browser to a port only
while it is in your **Ports** list, whether you opened it or added it there.

In a tab of the Web UI, the page is in a frame of another site, where a browser sends no `SameSite=Lax` cookie. A session that
begins there has a `SameSite=None; Secure; Partitioned` one instead, which a browser that supports `Partitioned` sends only
within the Web UI's own site, and the program's cookies are given the same attributes. For that session alone,
rotari removes the program's `X-Frame-Options` and `frame-ancestors` and allows only the Web UI at `localhost` and
`127.0.0.1`, and the page itself, to frame it. In any session, a request that another site's page makes, other than following a link, is refused.

Only a direct loopback connection, `ssh -L` included, reaches a port, without `Secure` on the cookie for
[the reason given above](#why-the-session-cookie-has-no-secure-on-direct-localhost). Requests that another origin
makes, other than `GET` and `HEAD`, and its WebSocket handshakes are refused. The program receives neither rotari's cookies
nor its token. It is told that it was asked for as `localhost:PORT`, in `Host` and its own pages' `Origin`, with the
browser's address in `X-Forwarded-Host`; a program that relies on `Host` to tell local use apart from remote use therefore
sees local use, which your sign-in stands for.

A port of a running job on another host opens from its log the same way, through your own `ssh`
(`--terminal-job-ports`, on by default with the terminal, whose shells could run the same `ssh`). Rotari connects only when you
click **Open**, only to the host it recorded for the job, never to one that only a log names, and not if another user could change
the job's records. Nothing listens on the host of `rotari web`: the connection is the input and output of `ssh -W`, not a
forwarded port that others there could use. Before connecting, rotari reads your user number and `/proc/net/tcp` on that host and
refuses a port that is not yours alone, so that another user's program does not get your token. That is looked up for connections
more than five seconds apart, and not again after connecting: in the moment between, your program would have to end and another
user take its port. The connections end with the job, since the port may then become another user's. The address's query, such as
`?token=`, reaches the program and your browser, and the list does not keep it. A project's or state directory's config can turn this off but not on.

The program's own port stays open to other users of the host, as it is without rotari. The list keeps port numbers,
program names without their arguments, and the names and paths you set, in `web/HOST.ports.json` of the master
directory, readable only by you.

So that bash and zsh print those marks, rotari starts them with its own startup files (`--terminal-shell-integration`,
on by default), kept under your cache directory in directories that must be yours and that only you can write, so
that shells started from them still read them after the server stops. They
read your usual startup files and add prompt hooks that print the marks; they change none of your files, and run
nothing a shell would not. `--terminal-shell-integration=false` starts bash and zsh as plain login shells.
Moving a shell to another project (`POST /_terminal/shells/ID/place`, behind the same checks) writes the new project's
`ROTARI_BASEDIR` and `ROTARI_PROJECT_NAME` to a file of that shell's own, in a directory the server makes that only you
can read and write and removes when it stops; the shell's prompt hook reads it and sets only `ROTARI_` variables,
assigning their values without running them, so a project or path name cannot run a command there.

**Let programs copy** in the terminal's Options is off unless the browser's user turns it on. Then any program can replace
the clipboard by printing OSC 52: a job's log, a file shown with `cat`, or a host reached with `ssh`. Text left there
could be pasted elsewhere and run, so each copy is shown, control characters are refused, and it is taken only from live
output of the pane in use, or by a click. The clipboard is never read for a program. The server has no part in it.

The transcript page (`/_terminal/transcript`) is served behind the same checks and holds nothing of a shell when it is
served: it asks the tab that opened it for the transcript by `postMessage`, and each side accepts only the other,
from the same origin, so another site or window cannot ask for one. Output is shown and saved as text, never as markup,
and a saved HTML file has no script.

Blocks are read in the page alone, from the OSC 133 marks in the output it already shows; the server parses and
keeps nothing for them, so it still records nothing that is typed. The `C` mark of bash and zsh carries the command line,
percent-encoded (bash's only when its history took the line), which passes through the server as all output does and is kept in the replayed output as its echo
already is. Any program can print the marks, and a file
shown with `cat` can draw false ones. They change only the page's display: **Copy output** and **Copy command**
write to the clipboard only when chosen, and **Type command again** types the text shown, never with Enter and only
while the shell is at its prompt, so a false mark can at worst put text in front of you. The server reads the same
marks to say how a shell's last command ended, keeping only that, in memory with the shell, so a false `D` can at
worst ring a false red bell or desktop notification.

Shells outlive their connections, like a launched VS Code for the Web server, so ones left open stay reachable
to anyone with your session for as long as the server runs, or, with `--terminal-idle-timeout`, until that
long after the last page closes, and recent
output is replayed to them. A page left open keeps them for as long as its sign-in lasts, up to 12
hours. Signing out ends them all.

A server started with `rotari web --detach` outlives your login, and with the terminal on it stays a way
into the host, behind its token, until you stop it. Running `rotari web --detach` again shows whether one
is running; stop one you no longer use with `rotari web --shutdown`. The token it generates reaches the server in its
environment, not its command line, and its record under the master directory holds only a digest of it.

Anyone who may control jobs can also stop the server: **Stop server** in Settings sends `POST /_server/shutdown`,
which needs job control, and so the token. It also needs a JSON content type, which a page on
another site cannot send without a preflight the server never grants.

## Limits

This model does not defend against another user with access to your own UID
(for example, root or anyone who can read your home directory). It protects
only against other unprivileged users on a shared machine.
