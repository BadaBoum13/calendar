#!/usr/bin/env bash
# Markdown release notes: how to install, and the commits since the previous release.
#   scripts/release-notes.sh VERSION OWNER      (OWNER is the lowercase GitHub user or organisation)
set -euo pipefail

version=${1:?usage: release-notes.sh VERSION OWNER}
owner=${2:?usage: release-notes.sh VERSION OWNER}
tag="v${version}"
ref=$(git rev-parse -q --verify "refs/tags/${tag}^{commit}" || git rev-parse HEAD) # works before the tag exists too
prev=$(git describe --tags --abbrev=0 --match 'v*' "${ref}^" 2>/dev/null || true)
range=${prev:+${prev}..}${ref}

cat <<NOTES
## Calendar ${version}

### Install
\`\`\`bash
helm install calendar oci://ghcr.io/${owner}/charts/calendar --version ${version} -n calendar --create-namespace \\
  --set database.url='postgres://USER:PASSWORD@HOST:5432/calendar?sslmode=require' \\
  --set auth.auth0.domain=MY-TENANT.eu.auth0.com --set auth.auth0.audience=https://calendar-api --set auth.auth0.clientId=CLIENT_ID
\`\`\`
PostgreSQL and the identity provider are not part of the chart. The chart is also attached to this release as \`calendar-${version}.tgz\`.

### Images
- \`ghcr.io/${owner}/calendar-api:${version}\`
- \`ghcr.io/${owner}/calendar-web:${version}\`

Both are multi-architecture (linux/amd64, linux/arm64) and published with provenance and SBOM attestations.

### Changes${prev:+ since ${prev}}
$(git log --no-merges --pretty='- %s (%h)' "${range}" || true)
NOTES
