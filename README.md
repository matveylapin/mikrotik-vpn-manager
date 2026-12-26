# MikroTik VPN Manager

Manage IPv4 routing policies on a MikroTik router running RouterOS 7. Each policy
has its own clients, destination lists, schedule and 20 saved revisions. Policies
share an existing VPN routing table. The router keeps forwarding traffic when
the manager stops.

| Mode | Effect on policy members |
| --- | --- |
| Direct | Disable this policy's routing mark. Other router rules still apply. |
| Split tunnel | Mark matching IPv4 destinations from IPList and manual CIDRs. |
| Full tunnel | Mark IPv4 destinations except global and policy exclusions. |

## Try the demo

Run `task deps` and `task demo`, then open [localhost:18989](http://127.0.0.1:18989).
The demo uses synthetic leases and three sample policies in `bin/policies.db.demo`.
It never connects to RouterOS. Selecting online services fetches real IPList data.
Use manual IPv4 addresses to test offline.

Open **Devices** to assign an address or move it between policies. Membership
follows the IP address. Reserve a dynamic lease before assigning it. The demo
simulates reservations locally. An unassigned address receives no VPN mark
from this manager.

In **Policies**, select a group, review its members and change the mode.
The preview expires after ten minutes. During application the progress bar
counts completed removals and additions to the inactive list. Up to three writes
run concurrently. The estimate covers list writes only. The manager verifies
the staged list before switching the routing rule.

If the active mode and destinations already match, the manager skips router
writes. Changes to the schedule or source selection are still saved. An
unchanged scheduled refresh updates the timestamp without adding a revision.

Restoring a revision uses its saved
destinations with the current members. It does not undo device assignments.

## Run locally

Install Go 1.25+, Node.js 22.12+ and [Task](https://taskfile.dev/) v3.

```sh
task deps
task dev
```

Open [localhost:8787](http://127.0.0.1:8787). Leave `ROUTER_URL` unset for demo mode.
The app fetches real [IPList](https://iplist.opencck.org/) data and saves changes
to `vpn.db.demo` without contacting a router.

Open **Policies**, select **Split tunnel**, choose services or enter IPv4 addresses and CIDRs, then
click **Fetch and review**. Check the ranges before applying. A shared CDN range
can route unrelated sites through the tunnel. IPList prefixes shorter than /8
are listed separately by domain in the preview and omitted from the router.
Manual entries and exclusions reject those prefixes. If a selected service has
no usable networks, the update stops and the active policy stays in place.

## Connect RouterOS

1. Verify the VPN tunnel, NAT and routing table. Keep a backup and a separate
   way to reach the router. Start with one test device in the `vpn-clients`
   address list. Leave the management host and the app server out of that list.
2. Enable the [RouterOS REST API](https://manual.mikrotik.com/docs/developer-guides/rest-api/)
   over `www-ssl`. Restrict access to the app server and use a dedicated account
   with `read`, `api` and `rest-api` to verify connectivity. RouterOS uses the
   `api` policy internally for REST. Leave the standalone `api` and `api-ssl`
   services disabled. The app must trust the server certificate. Grant `write`
   only when ready to apply changes. It permits changes beyond the managed rule.
3. Exclude the selected connections from FastTrack. Put exceptions for local
   networks, management traffic, inter-site routes and the VPN endpoint before
   the managed rule. Check for conflicting marks from awg-proxy or other rules.
4. Create a nonempty `vpn-exclusions` address list for local and management
   networks. Place this bypass before the primary policy rule.

```routeros
/ip firewall mangle add chain=prerouting in-interface-list=LAN src-address-list=vpn-clients dst-address-list=vpn-exclusions action=accept comment="VPN Manager - bypass local networks"
```

5. Replace `vpn-table` with your routing table and add exactly one rule with
   the comment `vpn-manager`. Check its position before enabling it through the UI.

```routeros
/ip firewall mangle add chain=prerouting in-interface-list=LAN src-address-list=vpn-clients dst-address-type=!local dst-address-list=vpm-a action=mark-routing new-routing-mark=vpn-table passthrough=no disabled=yes comment=vpn-manager
```

Set the following environment variables and restart the app. Use HTTPS or an
SSH tunnel for remote access. The UI reports the rule state. Check the VPN
handshake and failover on the router separately. IPv6 routing is unchanged.

| Variable | Value |
| --- | --- |
| `ROUTER_URL` | Router origin, e.g. `https://router.home.arpa`, without `/rest` |
| `ROUTER_USER`, `ROUTER_PASSWORD` | RouterOS credentials |
| `ADMIN_PASSWORD` | Password for the UI user `admin`. Use at least 12 characters. Required for router access or a non-loopback listener. |
| `PROTECTED_IPS` | Comma-separated infrastructure IPs excluded from assignment. The router IP is protected when the URL uses an IP literal. In Helm use `protectedIPs`. |
| `LISTEN` | Defaults to `127.0.0.1:8787` locally and `0.0.0.0:8787` in Docker |
| `DB_PATH` | SQLite file, default `vpn.db`. Demo mode appends `.demo`. |

## Updates and recovery

Back up SQLite before upgrading. The first start assigns legacy history to
`Personal` and reads existing `vpn-clients` membership without rewriting rules.
Do not run the old binary against a migrated database. Restore the backup
and check the router before downgrading.

Reserve `vpm-a`, `vpm-b`, `vpm-full` and `vpm-full-alt` for the original policy.
Additional policies use `vpm-<id>-clients` and separate lists under the same prefix.
Creating a policy appends a bypass and a disabled mark rule. Check their order
against other rules. Device moves change the list on one address entry. Each
client list must contain only distinct enabled static private IPv4 hosts.
The manager blocks writes when a rule or active destination list conflicts with
saved state. Review those differences directly on RouterOS.

In split mode the manager writes
to the inactive list, verifies the entries and switches the rule in one PATCH.
If the PATCH times out, check the active list on the router before retrying.

Automatic updates are off by default. In split mode, choose 6, 12 or 24 hours.
The app checks every 10 minutes. It rejects empty or invalid lists and limits
input to 20 services and 5,000 entries before deduplication. Scheduled updates
also stop for review if the entry count more than doubles or drops below half.

**History** keeps the last 20 configurations. Restoring one reapplies its saved
addresses and schedule without fetching IPList. To bypass the rule from RouterOS,
stop the app to prevent scheduled updates, then run

```routeros
/ip firewall mangle disable [find where comment="vpn-manager"]
```

## Kubernetes

The [Helm chart](deploy/helm/mikrotik-vpn-manager/values.yaml) runs one replica
with `Recreate`, a 1 GiB `local-path` PVC and a ClusterIP service. It starts in
demo mode with HTTPRoute disabled.

Create the `vpn-manager` namespace and a Secret named `vpn-manager` containing
`ADMIN_PASSWORD`. For live routing, add the three `ROUTER_*` keys and set
`routerEnabled=true`. Keep credentials out of Helm values. Restart the Deployment
after changing the Secret.

For a private RouterOS CA, create a ConfigMap in the release namespace with
the public PEM certificate and set `routerCAConfigMap` to its name. The app
loads these certificates alongside the system roots when `routerEnabled=true`.
Use a new ConfigMap name on rotation to restart the pod. Never include private keys.

Use a published chart version and your Kubernetes context. Private packages
require `helm registry login ghcr.io` and an image pull secret in the namespace.

```sh
helm upgrade --install vpn-manager \
  oci://ghcr.io/matveylapin/mikrotik-vpn-manager/charts/mikrotik-vpn-manager \
  --version 0.261226.905 --kube-context radxa-k3s -n vpn-manager --wait
task port-forward CONTEXT=radxa-k3s
```

Open [localhost:8788](http://127.0.0.1:8788). To use the local chart with a
published image, run `task helm-install CONTEXT=radxa-k3s TAG=261226-0905`.
Override the image location with `-- --set image.repository=ghcr.io/owner/repo`.

Before enabling `httpRoute.enabled`, configure DNS and TLS for the `websecure`
listener on Gateway `traefik/lan`. Label the namespace `gateway-access=lan`
if the listener requires it. Helm retains the PVC on uninstall. Set
`persistence.existingClaim` to the old claim name to reuse it.

## Web source layout

- `web/src/app` owns navigation, language, request state and notifications.
- `web/src/features` contains overview, policies, devices and settings.
- `web/src/shared` holds API calls, domain types, selectors and reusable UI.
- `web/src/locales` stores English and Russian messages. Use ASCII punctuation
  and Lucide SVG icons.

## Development and releases

Run `task` to list commands. `task check` runs the frontend build, Go checks,
tests and Helm validation. `task build` embeds the UI in `bin/mikrotik-vpn-manager`.
Edit [English](web/src/locales/en.json) and [Russian](web/src/locales/ru.json)
translations together. Keep the same keys and placeholders in both files.

With a clean working tree and a GitHub remote named `origin`, run `task release`.
It tags HEAD using local time (`date +%y%m%d-%H%M`) and pushes only that tag.
Use `task --yes release` for unattended runs. Tags are unique to the minute.

GitHub Actions needs write access to GHCR. Branches and pull requests build
without publishing. A tag such as `261226-0905` publishes the following packages
under `ghcr.io/<owner>/<repository>` after checks pass.

| Package | Version |
| --- | --- |
| Container image for linux/amd64 and linux/arm64 | `261226-0905` |
| OCI chart under `charts/mikrotik-vpn-manager` | `0.261226.905` |

After the chart is published, `latest` points to the same multi-platform image
digest as the release tag. Rerunning an older release also moves `latest`.
Use the dated tag for reproducible deployments.

Helm requires SemVer, so the chart strips leading zeroes from the date and time
components. The image tag and chart `appVersion` keep the original Git tag.
Run `task helm-package TAG=261226-0905` to build the archive locally in `bin/`.

## Dependency updates

[Dependabot](.github/dependabot.yml) checks GitHub Actions and Docker base images.
[Renovate](renovate.json) checks Go modules and npm packages. Both run on Mondays
(Moscow time), group minor and patch updates, and leave merging to maintainers.

Push these files to the default branch and grant the [Renovate app](https://github.com/apps/renovate)
access to the repository. If GitHub Dependabot security updates are enabled, they
can still open security fixes outside the weekly schedule.
