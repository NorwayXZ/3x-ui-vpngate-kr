# VPNGate JP/KR Editions

This repository can generate two country-locked projects from the same codebase:

- `3x-ui-vpngate-jp`: only fetches, stores, probes, and selects JP nodes.
- `3x-ui-vpngate-kr`: only fetches, stores, probes, and selects KR nodes.

VPNGate does not provide a reliable residential/datacenter classification in
its public CSV. These editions enforce country filtering only; the panel shows
the current exit IP so you can verify the actual network externally.

Generate local project worktrees:

```bash
cd /Users/norwayx/Documents/New\ project/3x-ui
scripts/create-vpngate-editions.sh
```

The script creates:

- `/Users/norwayx/Documents/New project/3x-ui-vpngate-jp`
- `/Users/norwayx/Documents/New project/3x-ui-vpngate-kr`

Each project has a root `vpngate-edition.env` file. The installer reads it and
writes these service environment variables:

- `XUI_VPNGATE_COUNTRY_LOCK`
- `XUI_VPNGATE_EDITION_NAME`
- `XUI_REPO`
- `XUI_REPO_BRANCH`

Example install commands after pushing the two projects to GitHub:

```bash
XUI_REPO=NorwayXZ/3x-ui-vpngate-jp bash <(curl -Ls https://raw.githubusercontent.com/NorwayXZ/3x-ui-vpngate-jp/main/install.sh)
XUI_REPO=NorwayXZ/3x-ui-vpngate-kr bash <(curl -Ls https://raw.githubusercontent.com/NorwayXZ/3x-ui-vpngate-kr/main/install.sh)
```

Rollback:

```bash
x-ui uninstall
```

Or install the generic edition again:

```bash
XUI_REPO=NorwayXZ/3x-ui bash <(curl -Ls https://raw.githubusercontent.com/NorwayXZ/3x-ui/main/install.sh)
```

