#!/usr/bin/env bash
# Package the Helm chart for a release. The chart and appVersion get the release version, and the default
# image repositories point at the registry, so that chart X.Y.Z deploys the images X.Y.Z out of the box.
#
#   scripts/package-chart.sh VERSION IMAGE_PREFIX [OUTDIR]
#   scripts/package-chart.sh 1.2.3 ghcr.io/me/ dist
set -euo pipefail

version=${1:?usage: package-chart.sh VERSION IMAGE_PREFIX [OUTDIR]}
prefix=${2:?usage: package-chart.sh VERSION IMAGE_PREFIX [OUTDIR]}
out=${3:-dist}
[[ $prefix == */ ]] || prefix="$prefix/"
[[ $version =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$ ]] || { echo "invalid semantic version: $version" >&2; exit 1; }

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -R "$root/deploy/helm/calendar" "$tmp/calendar"

# the repository folder is left untouched: only the packaged copy is edited
sed -i.bak "s#repository: calendar-api#repository: ${prefix}calendar-api#; s#repository: calendar-web#repository: ${prefix}calendar-web#" "$tmp/calendar/values.yaml"
rm -f "$tmp/calendar/values.yaml.bak"
grep -q "repository: ${prefix}calendar-api" "$tmp/calendar/values.yaml" || { echo "could not set the api image repository" >&2; exit 1; }
grep -q "repository: ${prefix}calendar-web" "$tmp/calendar/values.yaml" || { echo "could not set the web image repository" >&2; exit 1; }

mkdir -p "$out"
helm package "$tmp/calendar" --version "$version" --app-version "$version" --destination "$out" >/dev/null
chart="$out/calendar-$version.tgz"

# the package must render, and reference the images of this very version
rendered=$(helm template check "$chart" --set database.url=postgres://u:p@db/c \
  --set auth.auth0.domain=t.eu.auth0.com --set auth.auth0.audience=https://api --set auth.auth0.clientId=cid)
for img in "calendar-api" "calendar-web"; do
  grep -q "image: \"${prefix}${img}:${version}\"" <<<"$rendered" || { echo "packaged chart does not deploy ${prefix}${img}:${version}" >&2; exit 1; }
done
echo "$chart"
