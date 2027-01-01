---
kind: changed
interfaces: [cli, web]
---
The Table viewer no longer opens a file of an unknown type, such as `.log`, as comma-separated text. It says that the format is not registered, and **Open as** chooses any format the viewer shows: a table, a document, an image, audio, video, or a source language. When the contents look like a media format, such as PNG or WAV, a button offers it; a binary file is never read as a table. The choice can be changed and stays in the URL. `rotari tableview --static-dir` refuses such a file.
