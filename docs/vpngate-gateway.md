# Smart VPNGate Gateway

Smart VPNGate Gateway is a native 3x-ui module for legal network testing,
egress routing research, and personal VPS administration.

It fetches the official VPNGate CSV list, parses embedded OpenVPN profiles,
probes candidate nodes, starts OpenVPN on the host, exposes a loopback-only
HTTP/SOCKS proxy, and injects a runtime Xray SOCKS outbound tag when enabled.

Security defaults:

- Disabled by default.
- Local proxy binds to `127.0.0.1` by default.
- Admin APIs live under `/panel/api/vpngate/*` and use the normal 3x-ui auth.
- Logs are capped and redacted.
- No anonymous API or public proxy port is added.

Linux dependencies:

- `openvpn`
- `iproute2` or `iproute`
- TUN/TAP support (`/dev/net/tun`)

Docker needs `NET_ADMIN`, `NET_RAW`, and `/dev/net/tun`. Do not publish the
VPNGate proxy port unless you intentionally place another authenticated layer in
front of it.

Useful endpoints:

- `GET /panel/api/vpngate/status`
- `GET /panel/api/vpngate/nodes`
- `GET /panel/api/vpngate/logs`
- `POST /panel/api/vpngate/config`
- `POST /panel/api/vpngate/refresh`
- `POST /panel/api/vpngate/probe`
- `POST /panel/api/vpngate/start`
- `POST /panel/api/vpngate/stop`
- `POST /panel/api/vpngate/restart`
- `POST /panel/api/vpngate/exit-ip`

