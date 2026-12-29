---
kind: added
interfaces: [python]
---
The Python client can run functions as jobs (experimental). `add_function()` queues one call and `map_function()` splits many over a chosen number of jobs; `result()` and `results()` return the values or raise what the function raised.
