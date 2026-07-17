#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
parent="${VPNGATE_EDITION_PARENT:-$(dirname "$root")}"
source_ref="${VPNGATE_EDITION_REF:-HEAD}"

create_edition() {
    local code="$1"
    local slug="$2"
    local name="$3"
    local branch="$4"
    local dir="${parent}/${slug}"
    local code_lc
    code_lc="$(printf '%s' "$code" | tr '[:upper:]' '[:lower:]')"
    local template="${root}/packaging/vpngate-editions/${code_lc}/vpngate-edition.env"

    if [[ ! -f "$template" ]]; then
        echo "missing template: $template" >&2
        exit 1
    fi

    if [[ -d "$dir/.git" ]]; then
        echo "project already exists: $dir"
    else
        git -C "$root" worktree add -B "$branch" "$dir" "$source_ref"
    fi

    cp "$template" "$dir/vpngate-edition.env"
    cat > "$dir/README.edition.md" <<EOF
# ${name}

This edition is based on 3x-ui Smart VPNGate and locks VPNGate node fetching,
selection, probing, and fixed-node APIs to country code ${code}.

VPNGate does not expose a reliable residential/datacenter IP type field. This
edition only enforces country filtering and shows the detected exit IP in the
panel.

Install:

\`\`\`bash
XUI_REPO=NorwayXZ/${slug} bash <(curl -Ls https://raw.githubusercontent.com/NorwayXZ/${slug}/main/install.sh)
\`\`\`
EOF

    git -C "$dir" add vpngate-edition.env README.edition.md
    if git -C "$dir" diff --cached --quiet; then
        echo "no staged edition changes: $dir"
    else
        git -C "$dir" commit -m "chore: lock VPNGate edition to ${code}" >/dev/null
        echo "created ${name}: $dir (${branch})"
    fi
}

create_edition "JP" "3x-ui-vpngate-jp" "3x-ui VPNGate JP" "vpngate-jp-only"
create_edition "KR" "3x-ui-vpngate-kr" "3x-ui VPNGate KR" "vpngate-kr-only"
