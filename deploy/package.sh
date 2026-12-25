#!/usr/bin/env bash
set -euo pipefail

tag=${1:?Expected YYMMDD-HHMM}
image=${2:-ghcr.io/matveylapin/mikrotik-vpn-manager}

if [[ ! $tag =~ ^[0-9]{6}-[0-9]{4}$ ]] || [[ ! $image =~ ^ghcr.io/[a-z0-9_.-]+/[a-z0-9_.-]+$ ]]; then
  echo 'Expected YYMMDD-HHMM and ghcr.io/owner/repository' >&2
  exit 1
fi

version="0.$((10#${tag:0:6})).$((10#${tag:7:4}))"
chart=mikrotik-vpn-manager
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

mkdir -p bin
cp -R "deploy/helm/$chart" "$tmp/"
sed "s|^  repository: .*|  repository: $image|" "deploy/helm/$chart/values.yaml" > "$tmp/$chart/values.yaml"
helm package "$tmp/$chart" --version "$version" --app-version "$tag" --destination bin
