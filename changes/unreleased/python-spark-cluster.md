---
kind: added
interfaces: [python]
---
`Rotari.spark_cluster()` starts Spark workers as the jobs of one run, on any executor, gives a `SparkSession` on them, and ends them after the `with` block. What your functions print is in the jobs' logs. It is for several machines without a Spark cluster of their own; on one machine, use Spark's `local[*]`. It needs PySpark 4 and Java 17 or later, and has not been tried on Slurm or over SSH yet.
