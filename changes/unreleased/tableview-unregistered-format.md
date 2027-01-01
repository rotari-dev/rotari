---
kind: changed
interfaces: [cli, web]
---
The Table viewer no longer opens a file of an unknown type, such as `.log`, as comma-separated text. It says that the format is not registered, and **Open as** chooses between delimited text, JSON Lines, plain text, and Markdown; the choice can be changed and stays in the URL. `rotari tableview --static-dir` refuses such a file.
