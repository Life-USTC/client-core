#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 2 || $# -gt 3 ]]; then
    printf 'Usage: %s verify|sync SERVER_CHECKOUT [FULL_SERVER_COMMIT]\n' "$0" >&2
    exit 2
fi

contract_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
source_file='public/openapi.generated.json'
mode="$1"
server_checkout="$2"

case "$mode" in
    verify)
        [[ $# -eq 2 ]]
        commit="$(jq -er '.commit' "$contract_dir/provenance.json")"
        ;;
    sync)
        [[ $# -eq 3 ]]
        commit="$3"
        ;;
    *)
        printf 'Unknown mode: %s\n' "$mode" >&2
        exit 2
        ;;
esac

if [[ ! "$commit" =~ ^[0-9a-f]{40}$ ]]; then
    printf 'Use a full Server commit SHA.\n' >&2
    exit 2
fi
if ! git -C "$server_checkout" merge-base --is-ancestor "$commit" refs/remotes/origin/main; then
    printf 'Server commit %s is not on origin/main. Fetch Server origin/main and retry.\n' "$commit" >&2
    exit 1
fi

if [[ "$mode" == verify ]]; then
    cmp "$contract_dir/openapi.json" <(git -C "$server_checkout" show "$commit:$source_file")
    exit
fi

git -C "$server_checkout" show "$commit:$source_file" > "$contract_dir/openapi.json"
hash="$(sha256sum "$contract_dir/openapi.json")"
jq -n --arg commit "$commit" --arg sha256 "${hash%% *}" \
    '{repository: "Life-USTC/server", commit: $commit, sha256: $sha256}' \
    > "$contract_dir/provenance.json"
(cd "$contract_dir" && go generate)
