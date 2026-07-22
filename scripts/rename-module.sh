#!/usr/bin/env sh
set -eu

if [ "$#" -ne 1 ]; then
  echo "Usage: $0 github.com/YOUR-USER/YOUR-REPO" >&2
  exit 1
fi

old="github.com/yourname/cs2-demo-reviewer"
new="$1"

find . -type f \( -name '*.go' -o -name 'go.mod' \) -not -path './.git/*' -exec sed -i.bak "s|$old|$new|g" {} +
find . -name '*.bak' -delete
gofmt -w $(find . -name '*.go' -type f)
echo "Module path changed to $new"
