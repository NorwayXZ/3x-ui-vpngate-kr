# 3x-ui VPNGate KR

This edition is based on 3x-ui Smart VPNGate and locks VPNGate node fetching,
selection, probing, and fixed-node APIs to country code KR.

VPNGate does not expose a reliable residential/datacenter IP type field. This
edition only enforces country filtering and shows the detected exit IP in the
panel.

Install:

```bash
XUI_REPO=NorwayXZ/3x-ui-vpngate-kr bash <(curl -Ls https://raw.githubusercontent.com/NorwayXZ/3x-ui-vpngate-kr/main/install.sh)
```
