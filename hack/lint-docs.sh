#!/usr/bin/env bash

# Copyright 2026 The PipeCD Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Lint PipeCD documentation for style and accessibility.
#
# Usage:
#   hack/lint-docs.sh                 # lint docs changed since BASE (committed, staged, unstaged, untracked)
#   hack/lint-docs.sh FILE [FILE...]  # lint specific files
#
# Environment:
#   BASE                    git ref to compare against (default: upstream/master, else origin/master)
#   MARKDOWNLINT_VERSION    markdownlint-cli2 npm version
#   VALE_VERSION            Vale version (downloaded to .artifacts/ unless already on PATH)

set -euo pipefail

MARKDOWNLINT_VERSION="${MARKDOWNLINT_VERSION:-0.24.1}"
VALE_VERSION="${VALE_VERSION:-3.26.0}"

ROOT="$(git rev-parse --show-toplevel)"
cd "$ROOT"

# Print the path to a Vale binary, downloading the pinned release into
# .artifacts/ if the pinned version is not already on PATH.
vale_bin() {
  if command -v vale >/dev/null 2>&1 && [[ "$(vale --version)" == *"$VALE_VERSION"* ]]; then
    command -v vale
    return
  fi

  local dir="$ROOT/.artifacts/vale-$VALE_VERSION"
  if [[ ! -x "$dir/vale" ]]; then
    local os arch
    case "$(uname -s)" in
      Linux) os=Linux ;;
      Darwin) os=macOS ;;
      *) echo "unsupported OS for Vale download: $(uname -s); install Vale $VALE_VERSION manually" >&2; return 1 ;;
    esac
    case "$(uname -m)" in
      x86_64 | amd64) arch=64-bit ;;
      arm64 | aarch64) arch=arm64 ;;
      *) echo "unsupported architecture for Vale download: $(uname -m)" >&2; return 1 ;;
    esac
    mkdir -p "$dir"
    curl -fsSL "https://github.com/vale-cli/vale/releases/download/v${VALE_VERSION}/vale_${VALE_VERSION}_${os}_${arch}.tar.gz" \
      | tar -xz -C "$dir" vale
  fi
  echo "$dir/vale"
}

if [[ $# -gt 0 ]]; then
  files=("$@")
else
  if [[ -z "${BASE:-}" ]]; then
    if git rev-parse --verify -q upstream/master >/dev/null; then
      BASE=upstream/master
    else
      BASE=origin/master
    fi
  fi
  merge_base="$(git merge-base "$BASE" HEAD)"
  files=()
  while IFS= read -r f; do
    [[ -f "$f" ]] && files+=("$f")
  done < <(
    {
      git diff --name-only --diff-filter=ACMR "$merge_base" -- 'docs/content/*.md'
      git ls-files --others --exclude-standard -- 'docs/content/*.md'
    } | sort -u
  )
fi

if [[ ${#files[@]} -eq 0 ]]; then
  echo "No changed docs files to lint."
  exit 0
fi

# Paths relative to docs/, where the lint configs live.
rel=()
for f in "${files[@]}"; do
  rel+=("${f#docs/}")
done

echo "Linting ${#rel[@]} docs file(s):"
printf '  %s\n' "${files[@]}"

status=0
vale="$(vale_bin)"

echo
echo "==> markdownlint (accessibility and structure)"
mdl_out="$(cd docs && npx --yes "markdownlint-cli2@${MARKDOWNLINT_VERSION}" "${rel[@]}" 2>&1)" || status=1
echo "$mdl_out"

echo
echo "==> Vale (style)"
(cd docs && "$vale" --config .vale.ini "${rel[@]}") || status=1

# In GitHub Actions, also emit workflow commands so findings show up as
# annotations on the run summary and on the PR "Files changed" tab.
if [[ "${GITHUB_ACTIONS:-}" == "true" ]]; then
  # markdownlint lines look like: content/en/foo.md:12:3 error MD045/no-alt-text Message [Context: ...]
  echo "$mdl_out" | sed -nE \
    -e 's#^([^ :]+\.md):([0-9]+):([0-9]+) (error|warning) ([^ ]+) (.*)$#::\4 file=docs/\1,line=\2,col=\3,title=markdownlint \5::\6#p' \
    -e 's#^([^ :]+\.md):([0-9]+) (error|warning) ([^ ]+) (.*)$#::\3 file=docs/\1,line=\2,title=markdownlint \4::\5#p'

  (cd docs && "$vale" --config .vale.ini --output=JSON --no-exit "${rel[@]}") | jq -r '
    to_entries[] | .key as $f | .value[] |
    (if .Severity == "error" then "error" elif .Severity == "warning" then "warning" else "notice" end) as $lvl |
    "::\($lvl) file=docs/\($f),line=\(.Line),col=\(.Span[0]),title=Vale \(.Check)::\(.Message)"'
fi

exit $status
