---
kind: added
interfaces: [python]
---
The Python client can run functions as jobs. `add_function()` queues one call and `map_function()` splits many over a chosen number of jobs; `result()` and `results()` wait, with an optional `timeout`, and return the values or raise what the function raised; `done()` tells whether a job has ended. The log shows each call's arguments, what it returned, and how long it took.
