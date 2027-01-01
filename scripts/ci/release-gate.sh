#!/usr/bin/env bash
# Un tag locale o un controllo di pull request non dimostrano l'esito del push su main.
set -euo pipefail
[[ "$GITHUB_REF_NAME" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
[[ "$GITHUB_SHA" =~ ^[0-9a-f]{40}$ ]] || exit 2
for workflow in ci e2e; do
  gh api "repos/$GITHUB_REPOSITORY/actions/workflows/$workflow.yml/runs?event=push&branch=main&head_sha=$GITHUB_SHA&per_page=1" |
    jq -e --arg sha "$GITHUB_SHA" '.workflow_runs[0] |
      .event=="push" and .head_branch=="main" and .head_sha==$sha and .conclusion=="success"' >/dev/null ||
    { echo "Il push di $GITHUB_SHA su main non ha superato $workflow" >&2; exit 1; }
done
