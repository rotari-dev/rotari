---
kind: fixed
interfaces: [web]
---
The Web change API refuses `expect_written` with `clear_expect_written`, and `require_written` with `clear_require_written`, as `rotari change` refuses the same pair, instead of setting the list.
