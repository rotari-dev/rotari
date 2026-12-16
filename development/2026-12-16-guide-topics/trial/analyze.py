import json, os, re, sys, glob
S = os.environ.get("TRIAL_DIR", os.path.dirname(os.path.abspath(__file__)))
for d in sorted(glob.glob(os.path.join(S, "*-s?"))):
    name = os.path.basename(d)
    calls = open(os.path.join(d, "calls.log")).read().splitlines() if os.path.exists(os.path.join(d, "calls.log")) else []
    guides = [c for c in calls if c.startswith("guide")]
    starts = [c for c in calls if re.match(r"(run|retry|resubmit)\b", c) and "--dry-run" not in c]
    deps = any("--depends-on" in c for c in calls)
    notif = [p for p in glob.glob(os.path.join(d, "**", "notifications.toml"), recursive=True)]
    cmdsec = [p for p in notif if "[command]" in open(p).read() and re.search(r"^\[command\]", open(p).read(), re.M)]
    done = open(os.path.join(d, "done.txt")).read().strip() if os.path.exists(os.path.join(d, "done.txt")) else "running"
    final, cost, turns = "", None, None
    for line in open(os.path.join(d, "transcript.jsonl")):
        try: ev = json.loads(line)
        except Exception: continue
        if ev.get("type") == "result":
            final = ev.get("result", ""); cost = ev.get("total_cost_usd"); turns = ev.get("num_turns")
    print(f"== {name}: {done} turns={turns} cost={cost} rotari_calls={len(calls)}")
    print("   guide:", guides)
    print("   starts:", starts)
    print("   depends-on:", deps, " notifications.toml with [command]:", cmdsec)
    if "-v" in sys.argv:
        print("   final:", final.replace("\n", "\n          ")[:1500])
