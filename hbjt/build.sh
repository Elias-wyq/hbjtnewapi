#!/usr/bin/env bash
set -euo pipefail

hbjt_root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
upstream_repo="$hbjt_root/../new-api"
output=''

usage() {
  printf 'Usage: %s IMAGE [DOCKER_BUILD_OPTIONS...]\n' "$0"
  printf '       %s --prepare NEW_DIRECTORY\n' "$0"
}

case ${1:-} in
  -h|--help) usage; exit 0 ;;
  --prepare)
    if [[ $# -ne 2 || -e $2 || -L $2 ]]; then
      usage >&2
      printf 'Choose a new output directory.\n' >&2
      exit 2
    fi
    output=$2
    ;;
  ''|-*) usage >&2; exit 2 ;;
  *) image=$1; shift ;;
esac

IFS= read -r upstream_commit < "$hbjt_root/upstream.lock"
if [[ ! $upstream_commit =~ ^[a-f0-9]{40}$ ]]; then
  printf 'Expected a full Git commit ID in upstream.lock.\n' >&2
  exit 1
fi
if ! git -C "$upstream_repo" cat-file -e "${upstream_commit}^{commit}"; then
  printf 'Fetch the locked commit into %s before building.\n' "$upstream_repo" >&2
  exit 1
fi

scratch=$(mktemp -d "${TMPDIR:-/tmp}/hbjt-build.XXXXXXXX")
trap 'rm -rf -- "$scratch"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
source_tree="$scratch/source"
mkdir -- "$source_tree"
git -C "$upstream_repo" archive "$upstream_commit" | tar -xf - -C "$source_tree"

export LC_ALL=C
for patch in "$hbjt_root"/patches/*.patch; do
  GIT_CEILING_DIRECTORIES="$scratch" git -C "$source_tree" apply --whitespace=error "$patch"
done

overlay="$hbjt_root/overlay"
while IFS= read -r -d '' file; do
  relative=${file#"$overlay"/}
  if [[ -e $source_tree/$relative || -L $source_tree/$relative ]]; then
    printf 'HBJT overlay path already exists upstream: %s\n' "$relative" >&2
    exit 1
  fi
done < <(find "$overlay" -mindepth 1 ! -type d -print0)
cp -a -- "$overlay/." "$source_tree/"

if [[ -n $output ]]; then
  mv -T -- "$source_tree" "$output"
  printf 'Prepared %s from upstream %s\n' "$output" "$upstream_commit"
else
  customization_digest=$(
    tar -C "$hbjt_root" --sort=name --mtime=@0 --owner=0 --group=0 \
      --numeric-owner -cf - patches overlay upstream.lock build.sh | sha256sum
  )
  customization_digest=${customization_digest%% *}
  docker build --tag "$image" \
    --label "org.opencontainers.image.revision=$upstream_commit" \
    --label "io.hbjt.build.customization-sha256=$customization_digest" \
    "$@" "$source_tree"
fi
