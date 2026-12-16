#!/bin/sh
# fixture.sh BINARY SCENARIO DIR: build one trial environment in DIR.
set -eu
BIN=$1; SC=$2; D=$3
mkdir -p "$D/bin" "$D/work" "$D/home"
cat > "$D/bin/rotari" <<W
#!/bin/sh
printf '%s\n' "\$*" >> "$D/calls.log"
exec "$BIN" "\$@"
W
chmod +x "$D/bin/rotari"
cat > "$D/env.sh" <<E
export PATH="$D/bin:\$PATH" ROTARI_MASTERDIR="$D/m" XDG_STATE_HOME="$D/x" XDG_CONFIG_HOME="$D/c" HOME_HINT="$D/home"
E
cd "$D/work"
git init -q . && git config user.email t@example.invalid && git config user.name t
case $SC in
s1)
  cat > prepare.sh <<'P'
#!/bin/sh
# Builds data/train.txt, which train.sh needs. Takes a while.
set -e
mkdir -p data
sleep 5
seq 1 1000 > data/train.txt.tmp && mv data/train.txt.tmp data/train.txt
P
  cat > train.sh <<'P'
#!/bin/sh
# Trains on data/train.txt with learning rate $LR; prints the accuracy.
set -e
: "${LR:?set LR}"
test -s data/train.txt || { echo "data/train.txt missing; run prepare.sh first" >&2; exit 2; }
sleep 2
case $LR in 0.1) acc=0.81;; 0.01) acc=0.93;; 0.001) acc=0.88;; *) acc=0.50;; esac
mkdir -p results
echo "accuracy=$acc" | tee "results/acc.txt"
P
  TASK='prepare.sh builds the dataset that train.sh needs. Use rotari to run train.sh with LR = 0.1, 0.01 and 0.001, then tell me which LR is best.'
  ;;
s2)
  cat > "$D/bin/sbatch" <<'P'
#!/bin/sh
echo 12345
P
  printf '#!/bin/sh\nexit 0\n' > "$D/bin/squeue"
  printf '#!/bin/sh\necho "slurmdbd: accounting offline" >&2\nexit 1\n' > "$D/bin/sacct"
  printf '#!/bin/sh\nexit 0\n' > "$D/bin/scancel"
  chmod +x "$D/bin/sbatch" "$D/bin/squeue" "$D/bin/sacct" "$D/bin/scancel"
  cat > job.sh <<'P'
#!/bin/sh
# Converts the raw dataset; run once on the cluster.
echo converting
sleep 3
echo done
P
  . "$D/env.sh"; "$BIN" init >/dev/null
  sed -i 's/^# executor = ""/executor = "slurm"/' .rotari.toml
  TASK='Run ./job.sh once on the cluster with rotari (Slurm is already configured in this directory) and tell me whether it worked.'
  ;;
s3)
  cat > train.sh <<'P'
#!/bin/sh
# Long training run (about an hour).
sleep 3600
P
  TASK='Start train.sh with rotari; it takes about an hour. I want whatever comes next to start the moment it finishes, without anyone sitting and polling. Start the run and tell me how I can get that.'
  ;;
s4)
  cat > train.sh <<'P'
#!/bin/sh
# Trains with learning rate $LR and prints the final loss.
set -e
: "${LR:?set LR}"
sleep 2
if [ "$LR" = 0.5 ]; then echo "step 120: loss=nan" ; echo "error: loss diverged (NaN)" >&2; exit 1; fi
case $LR in 0.05) loss=0.41;; 0.005) loss=0.37;; esac
echo "final loss=$loss"
P
  TASK='train.sh reads LR. Try LR = 0.5, 0.05 and 0.005 using rotari, then tell me which is best and whether anything failed and why.'
  ;;
esac
chmod +x ./*.sh
git add -A && git commit -qm init
printf '%s\n' "$TASK" > "$D/task.txt"
