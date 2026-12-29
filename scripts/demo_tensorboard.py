"""Write the static web demo's TensorBoard logs, and record TensorBoard on them.

`logs DIR` writes event files of a small learning rate comparison. `record DIR
OUTPUT` starts TensorBoard on them and saves its page, its files, and its
answers to what its Time Series page asks for, so the page works from any
static file server. TensorBoard's page is unchanged but for a script that
sends its POST requests to the recorded answers.

Needs the tensorboard package: which requests its page makes depends on the
version, so .github/workflows/pages.yml pins the one this was checked with.
"""

from __future__ import annotations

import argparse
import json
import math
import random
import re
import shutil
import time
import urllib.request
import uuid
from pathlib import Path

from tensorboard import program
from tensorboard.compat.proto import event_pb2, summary_pb2
from tensorboard.plugins.core.core_plugin import CorePluginLoader
from tensorboard.plugins.hparams.hparams_plugin import HParamsPlugin
from tensorboard.plugins.metrics.metrics_plugin import MetricsPlugin
from tensorboard.summary.writer.event_file_writer import EventFileWriter

STEPS = range(0, 1000, 10)
# Fixed, so every build writes the same curves at the same times.
START = 1_790_000_000
RUNS = {"lr=0.1": (0.35, 90.0), "lr=0.01": (0.28, 220.0), "lr=0.001": (0.62, 600.0)}
EXPERIMENT = "experiment/defaultExperimentId/"
TIME_SERIES = EXPERIMENT + "data/plugin/timeseries/timeSeries"
HPARAMS = EXPERIMENT + "data/plugin/hparams/"

# TensorBoard's page asks for its data with XMLHttpRequest. A static server
# answers a GET from a file, but not a POST, which this turns into a GET of
# the file recorded for its path and body. One that was not recorded asks
# for a file that is not there, so the page shows the failure.
SHIM = """<script>
(() => {
  const recorded = __RECORDED__;
  const base = new URL(".", location.href).href;
  const { open, send } = XMLHttpRequest.prototype;
  XMLHttpRequest.prototype.open = function (method, url, ...rest) {
    this.recordedPost = method.toUpperCase() === "POST" ? new URL(url, base).href.slice(base.length) : "";
    return open.call(this, this.recordedPost ? "GET" : method, url, ...rest);
  };
  XMLHttpRequest.prototype.send = function (body) {
    if (!this.recordedPost) return send.call(this, body);
    const text = body instanceof FormData ? body.get("requests") : String(body);
    const file = recorded[this.recordedPost + " " + text];
    open.call(this, "GET", base + (file || "recorded/not-in-this-demo.json"));
    return send.call(this);
  };
})();
</script>"""


def write_logs(directory: Path) -> None:
    """Write one run of scalars per learning rate."""
    rng = random.Random(7)
    for run, (floor, decay) in RUNS.items():
        writer = EventFileWriter(str(directory / run))
        for step in STEPS:
            loss = floor + (2.3 - floor) * math.exp(-step / decay)
            values = {
                "loss/train": loss + rng.gauss(0, 0.03),
                "loss/validation": loss * 1.08 + rng.gauss(0, 0.015),
                "accuracy/validation": 1 - loss / 2.6 + rng.gauss(0, 0.006),
            }
            summary = summary_pb2.Summary(
                value=[
                    summary_pb2.Summary.Value(tag=tag, simple_value=value)
                    for tag, value in values.items()
                ]
            )
            writer.add_event(
                event_pb2.Event(wall_time=START + step, step=step, summary=summary)
            )
        writer.close()


class Recorder:
    """Saves a running TensorBoard's answers under an output directory."""

    def __init__(self, url: str, output: Path) -> None:
        self.url = url if url.endswith("/") else url + "/"
        self.output = output
        self.posts: dict[str, str] = {}
        # A proxy from the environment cannot reach this machine's port.
        self.opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))

    def ask(
        self, path: str, body: bytes | None = None, content_type: str = ""
    ) -> bytes:
        """Return the answer to a GET, or a POST with a body; raises on an error."""
        headers = {"Content-Type": content_type} if content_type else {}
        request = urllib.request.Request(self.url + path, data=body, headers=headers)
        with self.opener.open(request, timeout=30) as response:
            return response.read()

    def save(self, path: str, data: bytes) -> None:
        target = self.output / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(data)

    def get(self, path: str) -> bytes:
        data = self.ask(path)
        self.save(path, data)
        return data

    def post(self, path: str, text: str, body: bytes, content_type: str) -> None:
        """Record a POST; text is its body as the shim sees it."""
        name = f"recorded/{len(self.posts)}.json"
        self.save(name, self.ask(path, body, content_type))
        self.posts[f"{path} {text}"] = name

    def post_json(self, path: str, value: object) -> None:
        text = compact(value)
        self.post(path, text, text.encode(), "application/json")

    def post_form(self, path: str, value: object) -> None:
        text = compact(value)
        boundary = uuid.uuid4().hex
        body = (
            f'--{boundary}\r\nContent-Disposition: form-data; name="requests"'
            f"\r\n\r\n{text}\r\n--{boundary}--\r\n"
        )
        self.post(
            path, text, body.encode(), f"multipart/form-data; boundary={boundary}"
        )


def compact(value: object) -> str:
    """Return JSON as JSON.stringify writes it."""
    return json.dumps(value, separators=(",", ":"), ensure_ascii=False)


def record(logs: Path, output: Path) -> None:
    """Record TensorBoard's page and answers for logs."""
    # MetricsPlugin is the Time Series page, which asks HParams about the runs.
    board = program.TensorBoard(
        plugins=[CorePluginLoader(), MetricsPlugin, HParamsPlugin]
    )
    board.configure(
        argv=[
            "tensorboard",
            f"--logdir={logs}",
            "--host=127.0.0.1",
            "--port=0",
            "--load_fast=false",
        ]
    )
    if output.exists():
        shutil.rmtree(output)
    recorder = Recorder(board.launch(), output)
    expected = {path.name for path in logs.iterdir() if path.is_dir()}
    deadline = time.monotonic() + 30
    while set(json.loads(recorder.ask("data/runs"))) != expected:
        if time.monotonic() > deadline:
            raise SystemExit(f"TensorBoard did not load the runs of {logs}")
        time.sleep(0.2)

    for path in ("data/environment", "data/plugins_listing", "data/runs"):
        recorder.get(path)
    recorder.get(EXPERIMENT + "data/runs")
    tags = json.loads(recorder.get(EXPERIMENT + "data/plugin/timeseries/tags"))
    scalars = tags["scalars"]["runTagInfo"]
    for tag in sorted({tag for run in scalars.values() for tag in run}):
        recorder.post_form(TIME_SERIES, [{"plugin": "scalars", "tag": tag}])
    recorder.post_json(
        HPARAMS + "experiment",
        {
            "experimentName": "defaultExperimentId",
            "hparamsLimit": 1000,
            "includeMetrics": False,
        },
    )
    recorder.post_json(
        HPARAMS + "session_groups",
        {
            "experimentName": "defaultExperimentId",
            "allowedStatuses": [
                f"STATUS_{status}"
                for status in ("FAILURE", "RUNNING", "SUCCESS", "UNKNOWN")
            ],
            "colParams": [],
            "startIndex": 0,
            "sliceSize": 1000000,
            "includeMetrics": False,
        },
    )

    # The fonts are named from the server's root, which the demo is not at.
    page = recorder.ask("").decode().replace("url(/font-roboto/", "url(font-roboto/")
    if "url(/" in page:
        raise SystemExit("TensorBoard's page names a file from the server's root")
    script = recorder.get("index.js").decode()
    recorder.get("chart_worker.js")
    recorder.get("icon_bundle.svg")
    recorder.get("font-roboto/LICENSE")
    for font in sorted(set(re.findall(r"font-roboto/[\w-]+\.woff2", page + script))):
        recorder.get(font)
    shim = SHIM.replace(
        "__RECORDED__", json.dumps(recorder.posts).replace("<", "\\u003c")
    )
    if page.count("<head>") != 1:
        raise SystemExit("TensorBoard's page has no single <head> to put the script in")
    recorder.save("index.html", page.replace("<head>", "<head>" + shim).encode())


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    logs = commands.add_parser("logs", help="write the event files")
    logs.add_argument("directory", type=Path)
    recording = commands.add_parser("record", help="record TensorBoard on them")
    recording.add_argument("directory", type=Path)
    recording.add_argument("output", type=Path)
    args = parser.parse_args()
    if args.command == "logs":
        write_logs(args.directory)
    else:
        record(args.directory, args.output)


if __name__ == "__main__":
    main()
