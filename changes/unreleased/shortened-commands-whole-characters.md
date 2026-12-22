---
kind: fixed
interfaces: [cli, web]
---
`rotari show`, `jobs`, and the Web UI's job lists no longer cut a long command in the middle of a multi-byte character, which printed a broken character before `...`. Commands are now shortened between characters, by the columns they take, so a command of Japanese or other wide characters is no longer cut at about a third of its width.
