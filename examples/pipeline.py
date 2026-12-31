"""Find worn machines: prepare with Spark, train with W&B, and serve the best model.

    pip install "pyspark>=4" wandb cloudpickle rotari   # and Java 17 or later
    python3 examples/pipeline.py --serve

On a Mac, `brew install openjdk@21` gives Java, for which you then set
JAVA_HOME=/opt/homebrew/opt/openjdk@21/libexec/openjdk.jdk/Contents/Home

1. Spark turns sensor readings into one row for each machine. Its workers are jobs.
2. Each learning rate trains in a job of its own, and is a run in W&B.
3. With --serve, one more job shows the best model on a web page for an hour.

All of them are in the project "pipeline". Open it with `rotari web --allow-terminal`:
the addresses in a job's Log are links, to the run in W&B and to the page of "serve".

W&B records to files unless you give --wandb online, after `wandb login`. For a cluster,
give --executor slurm, and run this in a directory that its nodes share. On one machine,
Spark needs no workers of its own; they are here to show how a cluster is used.
"""

import argparse
import html
import http.server
import json
import math
import os
from pathlib import Path

from rotari import Rotari

LEARNING_RATES = [0.01, 0.1, 1.0]


def prepare(spark, output):
    """Make 2,000,000 readings, and save each machine's averages as JSON lines."""
    from pyspark.sql import functions as F

    readings = (
        spark.range(2_000_000)
        .withColumn("machine", F.col("id") % 2000)
        .withColumn("worn", (F.col("machine") % 4 == 0).cast("int"))
        .withColumn("temperature", 60 + 5 * F.col("worn") + 60 * F.randn(1))
        .withColumn("vibration", 1 + 0.2 * F.col("worn") + 3 * F.randn(2))
    )
    machines = readings.groupBy("machine", "worn").agg(
        F.avg("temperature").alias("temperature"),
        F.avg("vibration").alias("vibration"),
    )
    machines.write.mode("overwrite").json(str(output))


def predict(weights, temperature, vibration):
    """The probability that a machine is worn."""
    bias, by_temperature, by_vibration = weights
    score = bias + by_temperature * (temperature - 60) / 5
    score += by_vibration * (vibration - 1) / 0.2
    return 1 / (1 + math.exp(-score))


def train(learning_rate, data, wandb_mode, wandb_dir):
    """Fit a logistic regression, and log each epoch to W&B."""
    import wandb

    rows = [
        json.loads(line)
        for part in sorted(Path(data).glob("part-*"))
        for line in part.read_text().splitlines()
    ]
    held_out = [row for row in rows if row["machine"] % 5 == 0]
    rows = [row for row in rows if row["machine"] % 5]

    def error(row):
        return predict(weights, row["temperature"], row["vibration"]) - row["worn"]

    weights = [0.0, 0.0, 0.0]
    with wandb.init(
        project="rotari-pipeline",
        name=f"lr={learning_rate}",
        # Leads from the run in W&B back to the job.
        config={"lr": learning_rate, "rotari_job": os.environ["ROTARI_JOB_ID"]},
        mode=wandb_mode,
        dir=wandb_dir,
    ) as run:
        for epoch in range(30):
            slopes = [0.0, 0.0, 0.0]
            for row in rows:
                wrong = error(row) / len(rows)
                slopes[0] += wrong
                slopes[1] += wrong * (row["temperature"] - 60) / 5
                slopes[2] += wrong * (row["vibration"] - 1) / 0.2
            for i, slope in enumerate(slopes):
                weights[i] -= learning_rate * slope
            accuracy = sum(abs(error(row)) < 0.5 for row in held_out) / len(held_out)
            run.log({"epoch": epoch, "accuracy": accuracy})
            print(f"epoch {epoch}: accuracy {accuracy:.3f}", flush=True)
    return {"lr": learning_rate, "accuracy": accuracy, "weights": weights}


def serve(model):
    """Show the model on a page that only this user's own host can reach."""

    class Page(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            rows = "".join(
                f"<tr><td>{t} C<td>{v}<td>{predict(model['weights'], t, v):.0%}"
                for t in (58, 62, 66)
                for v in (1.0, 1.2)
            )
            page = (
                "<!doctype html><title>Worn machines</title>"
                f"<h1>Worn machines</h1><p>{html.escape(str(model))}"
                f"<table><tr><th>Temperature<th>Vibration<th>Worn?{rows}</table>"
            )
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.end_headers()
            self.wfile.write(page.encode())

    with http.server.ThreadingHTTPServer(("127.0.0.1", 0), Page) as server:
        print(f"Open http://127.0.0.1:{server.server_port}/", flush=True)
        server.serve_forever()


def main():
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    parser.add_argument("--executor", default="local", help="where the jobs run")
    parser.add_argument("--wandb", choices=["offline", "online"], default="offline")
    parser.add_argument("--serve", action="store_true", help="serve the best model")
    args = parser.parse_args()

    work = Path(".rotari-example-work/pipeline").resolve()
    work.mkdir(parents=True, exist_ok=True)
    data = work / "machines"
    rotari = Rotari(project="pipeline")
    rotari.reset()

    print("1. Preparing with Spark")
    with rotari.spark_cluster(
        num_workers=2, event_log_dir=work / "spark-events", executor=args.executor
    ) as cluster:
        cluster.wait_for_workers()
        prepare(cluster.session(), data)

    print("2. Training, with a run in W&B for each learning rate")
    jobs = [
        rotari.add_function(
            train,
            [rate, str(data), args.wandb, str(work)],
            job_name=f"train-lr{rate}",
            executor=args.executor,
        )
        for rate in LEARNING_RATES
    ]
    rotari.run(async_=True)
    models = [job.result() for job in jobs]
    for model in models:
        print(f"   lr={model['lr']}: accuracy {model['accuracy']:.3f}")
    best = max(models, key=lambda model: model["accuracy"])
    print(f"   best: lr={best['lr']}")

    if args.serve:
        print("3. Serving the best model")
        rotari.add_function(
            serve, [best], job_name="serve", timeout="1h", executor=args.executor
        )
        rotari.run(async_=True)
        print("   Open its address from the Log of the job serve in the Web UI.")
        print("   End it with: rotari cancel -p pipeline")


if __name__ == "__main__":
    main()
