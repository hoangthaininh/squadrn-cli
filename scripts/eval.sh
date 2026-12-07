#!/usr/bin/env bash
# Runs the core plugin's eval suite on the rendered plugin, once per model alias, with and
# without the plugin (spec "Đánh giá cấu hình agent"). Every run is billed model usage.
# Usage: eval.sh; MODELS="haiku" limits the aliases, OUT_DIR moves the result files.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
judge=claude-haiku-5-5 # pinned, so scores compare across runs
read -r -a models <<<"${MODELS:-haiku sonnet opus}"
out=${OUT_DIR:-$root/internal/assets/plugins/squadrn-core/evals/results}
work=$(mktemp -d)
trap 'rm -rf -- "${work:?}"' EXIT

cd "$root"
go build -o "$work/squadrn" ./cmd/squadrn
"$work/squadrn" internal render-plugin --out "$work/plugins"
cp -R internal/assets/plugins/squadrn-core/evals "$work/plugins/squadrn-core/evals"
rm -rf "$work/plugins/squadrn-core/evals/results"
mkdir -p "$out"

status=0
for model in "${models[@]}"; do
  result="$out/eval-results-$model.json"
  claude plugin eval "$work/plugins/squadrn-core" \
    --trust-plugin --scaffold \
    --allow-tools "Bash(git *)" "Bash(go *)" \
    --model "$model" --judge-model "$judge" \
    --ablation with-without \
    --threshold 0.8 --max-cost-usd 15 \
    --json "$result" --no-publish || status=1
  # The alias moves over time; the result names the model each run used.
  if [ -f "$result" ] && command -v jq >/dev/null; then
    echo "$model ran as: $(jq -r '[.. | objects | .model? // empty | strings] | unique | join(", ")' "$result")"
  fi
done
exit "$status"
