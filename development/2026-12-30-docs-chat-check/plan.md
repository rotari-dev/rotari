# Plan: check the documentation by asking AI chats about it

Created: 2026-12-30
Status: done on 2026-12-30, in three rounds. To be repeated only for a release that
changes how rotari is used.

## Purpose

Context7 and DeepWiki answer questions about rotari from this repository. Their
wrong answers can point to documentation that is wrong, missing, or easy to
misread. This records how the first round was done, what it found, and what it
did not show, so that a later round can be compared with it.

## Method

1. Write questions a user would ask, not ones taken from a page's heading.
2. Ask both services the same questions, each in a new conversation.
3. Check each doubtful claim against `rotari COMMAND --help`, the guides, and
   a run in a throwaway state directory with its own `ROTARI_MASTERDIR`. The
   guides alone are not enough: one of them was the source of the wrong answer.
4. For each wrong or missing answer, find the cause: the documentation, or the
   service. Change the documentation only for the first.
5. After a push, wait until the services have read the new version, then ask
   the same questions again.

How the services were asked:

- **Context7:** `POST https://context7.com/api/v2/widget/chat` from a page of
  the published site in headless Chrome, since it accepts only that origin.
  This is what the site's chat button sends. The reply streams JSON lines; the
  text is in the `delta` of the `text` ones, and the searches are in `input.query`.
- **DeepWiki:** the `ask_question` tool of its public MCP server,
  `https://mcp.deepwiki.com/mcp`, over plain HTTP. Its web pages refuse
  scripts.

Four questions at a time took about a minute for each service.

## Questions of the first round

Ten were asked in Japanese, and the two marked (en) in English.

| Key | Question |
| --- | --- |
| success | What does `--success` of `rotari retry` do? |
| timeout | How do I give a job a 30-minute timeout? Is a timed-out job retried automatically? |
| concurrency | I want at most 4 local jobs at once. |
| pipe | How do I add a command that uses pipes or redirection? |
| deps | Training should start after all preprocessing succeeded. How do I write it? |
| env | My job does not get environment variables. Why is my conda environment's python not used? |
| edit | How do I fix a failed job's command and rerun it, keeping the successful results? |
| interrupted | The machine rebooted during a run. How do I continue it? |
| array | Some tasks of a Slurm array failed. Can I rerun only those? |
| cancel (en) | How do I cancel a single running job without stopping the whole run? |
| add_running | Can I add a job to a run that is already running? |
| remote_ui (en) | How do I open the Web UI from my laptop when it runs on a remote server? |

## Results

| Finding | Context7 | DeepWiki | Cause |
| --- | --- | --- | --- |
| `--success` said to rerun successful jobs *too* | in 3 of 12 answers, once beside the right meaning | right | `docs/FAQ.md` said so; it reruns only those |
| After a reboot, what happens to local jobs that were running | not mentioned | not mentioned | Only the agent guide said that `unknown` jobs are not rerun |
| conda environment not used | right, but led with MCP | right, but led with MCP | No page answered the question directly |
| How to name one array task | not mentioned | a placeholder only | Not documented |

The other answers had no error that was noticed. Not every sentence was
checked, so this is not a count of correct answers.

The reboot was imitated by killing the coordinator, the job, and the shell
around it. `continue` then recorded the job as `unknown` and its dependent as
blocked, and `retry` carried the `unknown` job instead of running it.

## What this does and does not show

- The most useful result was a mistake in the FAQ, found because an answer
  contradicted `--help`. A search for contradictions between `--help` and the
  guides might find the same without a chat.
- The missing reboot case was found by checking an answer, not by comparing the
  two services: both left it out.
- DeepWiki also reads the code, so a right answer there does not mean that the
  documentation is right. Context7 reads only the documentation and is the
  better test of it.
- Each question was asked once, and answers vary, so one right answer is weak
  evidence. Twelve questions cover a small part of the guides.
- The person asking also chose the questions and judged the answers.

## Decision

The user decided on 2026-12-30 to repeat this with about ten questions before a
release, or when the way rotari is used changes much, and not for every change.
It found real mistakes, but checking the answers takes work. The step is in
the [release skill](../../.claude/skills/release/SKILL.md#checking-the-documentation-with-an-ai-chat).

Comparing `--help` with the guides directly was not tried. The results of the
later rounds are in the [work log](work-log.md).
