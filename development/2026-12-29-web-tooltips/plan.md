# Plan: Explanations under the pointer in the Web UI

Created: 2026-12-29
Status: done. Implemented; a help mode is undecided.
Remaining: a help mode is undecided.

## Purpose

The Web UI has grown many pages, buttons, and columns whose names do not say what they
are for. Titles exist in many places, but the browser shows them late and unstyled, not
for the keyboard, and the sidebar and the top bar had none. Explain a part of the page
when the pointer rests on it or the keyboard focuses it.

## Decisions

- **One tooltip for the whole page.** It shows the existing `title`s too, so they need no
  rewriting, and no dependency is added.
- **The explanations are one list**, `tooltipHelp` in `web_app_tooltips.js`, by selector,
  so they can be read and corrected together, and a help mode could use them.
  `TestTooltipHelpNamesElementsThePagesHave` fails when a selector no longer names anything.
- **They wait longer than titles** (0.8 s against 0.4 s), to stay out of the way of someone
  who knows the button. Settings turns the tooltip off, which gives the titles back to the
  browser.
- **An explanation replaces a title, except a disabled element's**, which gives the reason
  and is shown below it. A title that holds facts of its own gets no explanation.
- **Not in a terminal's screen**, whose titles follow what is drawn there, and no
  explanations in logs or for the values in table cells other than statuses.

## Non-goals

- Touch, which has no pointer to rest.
- Recent jobs, the Table viewer, the tabs page, and the terminal's own window, which are
  other pages. They keep the browser's titles until this has been used for a while.

## Undecided

- A **?** button that marks everything with an explanation, and explains what is clicked
  instead of doing it. It would work for touch. Decide after using the tooltips.
