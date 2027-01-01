# Plan: Use rotari web beside an AI agent's GUI app

Created: 2027-01-01
Status: proposed. On hold at the user's request; this records the thinking so far, and no design is chosen.
Remaining: decide whether the two requests under [What is wanted](#what-is-wanted) are worth building.

Related: [let a code agent read the page](../2026-11-06-web-page-for-agents/plan.md),
[Open in VS Code](../2026-11-24-open-in-vscode/plan.md)

## Where it started

The user finds a CLI agent harder to operate than a GUI such as a VS Code extension or a desktop app, and
asked whether `rotari web` should have something like the extension.

## Thinking so far

1. **No agent chat in the Web UI.** The user judged its upkeep unrealistic: it would have to follow each
   agent's interface as it changes. The direction is to use the agent's own GUI app and `rotari web` side by
   side.
2. **The page has few facts to give.** State, logs, history, and comparisons are available from the CLI and
   MCP. What only the page knows is what the person means by "this": the run, job, or attempt in view,
   selected log lines, and the filtered or checked jobs.
3. **Pasting covers most of that.** The Web UI already has copy buttons for job and attempt IDs, and log
   lines can be pasted. A "copy for an AI agent" button would add little. Several filtered or checked jobs
   are the more awkward case.

## What is wanted

The user's two examples:

| Request to the agent | Direction | Today |
| --- | --- | --- |
| "Open the run you just started" | Agent to page | The agent knows the run ID, but no command was found that shows a run in the browser. |
| "Put a note with the results on this page" | Page to agent, then a write | `rotari stickies add --page PAGE TEXT` writes it, and `rotari note` records it on a run or an attempt. The agent must be told which page "this" is. |

So writing already works. What is missing is **opening a page from the agent** and **knowing the page in
view**. The first was not considered in the earlier plan, whose non-goals exclude an agent operating the page.

## Ideas, not evaluated

**Opening a run**

- The agent answers with the run's URL, and the person clicks it. This is the smallest. The agent needs the
  address the browser uses, which differs from the server's own behind SSH port forwarding or a proxy.
- A command asks the live server to have an open page offer the run as a link, or move to it. Moving a page by
  itself could interrupt what the person is doing, and with several tabs or browsers one must be chosen.

**Knowing "this page"**

- The person pastes the page's URL or an ID. This works without a change.
- `rotari web page`, design B of the earlier plan. Its open problem remains: with several tabs open, the wrong
  page may be taken for the one in view. For a note, that means writing in the wrong place, so the agent
  should name the page it is about to write to.

## When taking this up again

1. Try both requests with what exists: a pasted URL, `rotari stickies add --page`, and a URL in the agent's
   answer. Note what is still a nuisance.
2. If opening a run is, start with how an agent learns the browser's address.
3. If pointing at the page is, return to the earlier plan's design B.
