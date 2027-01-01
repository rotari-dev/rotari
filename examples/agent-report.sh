#!/usr/bin/env bash
set -euo pipefail

usage() {
	cat <<'USAGE'
usage: agent-report.sh AGENT
       agent-report.sh -- COMMAND [ARG...]

Run a small sweep, have an AI agent write pages about its results, and keep
the pages in a note on the run.

AGENT is claude, codex, or copilot. For another agent, give after -- the
command that runs it without questions; the prompt is added as its last
argument. The agent sends what it reads to its provider, and its use may cost
money.
USAGE
}

# agent holds the command that takes the prompt as its last argument. Each
# one may write files in its working directory and is given no further
# permission here; your own settings of the agent still apply.
case "${1-}" in
claude)
	name=claude
	agent=(claude --permission-mode acceptEdits -p)
	;;
codex)
	name=codex
	agent=(codex exec --sandbox workspace-write --skip-git-repo-check)
	;;
copilot)
	name=copilot
	agent=(copilot --allow-tool=write --no-ask-user -p)
	;;
--)
	shift
	if [ "$#" -eq 0 ]; then
		echo "agent-report.sh: give the agent's command after --" >&2
		exit 2
	fi
	name=$(basename "$1")
	agent=("$@")
	# The agent starts in another directory, so a relative path to it would
	# no longer lead there.
	case "$1" in
	/*) ;;
	*/*) agent[0]="$PWD/$1" ;;
	esac
	set -- --
	;;
-h | --help)
	usage
	exit 0
	;;
*)
	usage >&2
	exit 2
	;;
esac
if [ "$#" -ne 1 ]; then
	usage >&2
	exit 2
fi
# Find out before the jobs run, not after.
if ! command -v "${agent[0]}" >/dev/null; then
	echo "agent-report.sh: ${agent[0]} is not installed, or not on PATH" >&2
	exit 1
fi

export ROTARI_PROJECT_NAME=agent-report-example

# Minimize (x^2 + 25 y^2) / 2 by gradient descent, with and without momentum.
# Some settings are slow and one diverges, so there is something to report.
rotari reset
rotari add --job-name descend --matrix LR=0.001,0.01,0.05,0.1 --matrix MOMENTUM=0,0.9 \
	sh -c 'awk -v lr="$LR" -v m="$MOMENTUM" "BEGIN {
		x = 10; y = 1; print \"step,loss\"
		for (i = 0; i <= 50; i++) {
			if (i % 5 == 0) printf \"%d,%.6g\n\", i, (x * x + 25 * y * y) / 2
			vx = m * vx - lr * x; vy = m * vy - lr * 25 * y
			x += vx; y += vy
		}
	}"'
if ! result=$(rotari run --json --note "Which learning rate and momentum converge fastest?"); then
	echo "agent-report.sh: the run failed; see: rotari show -p $ROTARI_PROJECT_NAME" >&2
	exit 1
fi
run_id=$(printf '%s\n' "$result" | sed -n 's/^{.*"run_id":"\([^"]*\)".*/\1/p')
if [ -z "$run_id" ]; then
	echo "agent-report.sh: rotari run printed no run ID" >&2
	exit 1
fi
echo "Run $run_id finished."

# The agent gets the results as files and only writes files. It needs neither
# the shell nor rotari's state directory, which a sandbox may keep from it.
work="$PWD/.rotari-example-work/agent-report/$run_id"
mkdir -p "$work/input" "$work/site"
rotari show --run-id "$run_id" --report > "$work/input/report.md"
rotari show --run-id "$run_id" --logs --tail 20 --no-pager > "$work/input/logs.txt"
rotari guide reporting > "$work/input/guide.txt"

prompt="Write pages about the results of the rotari run $run_id.

Read these files in the current directory:
- input/report.md: the run, and its jobs with their settings
- input/logs.txt: what each job printed, the loss at every fifth step
- input/guide.txt: how to write pages of results; follow its section 'Write the files'

The jobs minimize (x^2 + 25 y^2) / 2 from x = 10, y = 1 by gradient descent.
The question is which LR and MOMENTUM converge fastest, and which diverge.

Write the pages in site/, starting at site/index.html. Draw the loss curves as
inline SVG with a logarithmic loss axis. Take every number from the files, and
say so where they do not settle something. Write nothing outside site/, and do
not run rotari: the script that called you puts site/ in a note."

echo "Asking $name to write the pages; this may take a few minutes."
if ! (cd "$work" && "${agent[@]}" "$prompt" </dev/null); then
	echo "agent-report.sh: $name failed; what it was given is in $work/input" >&2
	exit 1
fi
if [ ! -s "$work/site/index.html" ]; then
	echo "agent-report.sh: $name ended without writing $work/site/index.html" >&2
	exit 1
fi

# The note holds a copy of the pages. Warnings name what will not show.
rotari notes add --page "$run_id" --title "Learning rate and momentum" \
	--from "$work/site" "Pages written by $name; check them against the jobs' logs."

echo "Open the pages: start rotari web, open the run $run_id of the project"
echo "$ROTARI_PROJECT_NAME, and press Notes."
echo "Inspect this project later with: rotari show -p $ROTARI_PROJECT_NAME"
