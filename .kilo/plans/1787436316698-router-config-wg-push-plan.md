# Plan: Push Router Settings over WireGuard (RouterOS API) instead of Paste-In Scripts

## Goal

Router configuration (settings + one-off actions) executes directly on MikroTik
routers via **typed structured operations** sent over WireGuard → hub-agent →
RouterOS API (TCP 8728). Paste-in `.rsc` / zero-touch remains only as an offline
fallback and for first-install bootstrap. Honest failure reporting replaces the
current silent "succeeded".

## Current State (verified)

- `POST /v1/routers/{routerId}/network-config` (`fleet/setup.go:393`): renders
  `RenderNetworkConfigRSC`, attempts `HubClient.ApplyRSC` when online
  (**stubbed** — hub-agent `ros/handler.go:139` Apply returns 501 outside lab),
  always marks job `succeeded`, stores zero-touch fetch+import command in
  `router_config_jobs`.
- One-off paste scripts: `fleet/handler.go` `MetricsEnableScript` (:419),
  `TetherEnableScript` (:447), `RebootScript` (:476).
- hub-agent `ros/api.go`: full RouterOS API protocol machinery (login/talk/
  send/recvSentence) but only read operations (`FetchResource`, `FetchInterfaces`).
- Per-router ROS credentials: `ros_api_user` + KMS-encrypted `ros_api_password`
  (fleet/service.go:786-793 decrypts and passes to hub-agent per request).
- hub-agent internal routes protected by `X-Hub-Token` middleware.
- AAA stays RADIUS (KD-HLD-4 untouched); this changes only the *config management*
  channel. `enforcement_mode` is unaffected.

## Decisions

1. **Typed structured ops** — no arbitrary script execution. Fleet service builds
   a list of ops; hub-agent validates against a menu allow-list and executes each
   via the API protocol; per-op results returned.
2. **Scope**: network-config apply + the 3 one-off scripts (metrics/tether/reboot)
   move to push. First-install bootstrap stays zero-touch (chicken-and-egg: no WG
   tunnel before bootstrap). Re-bootstrap over WG is out of scope.
3. **Failure mode**: online router + failed push → job `failed` with per-op errors
   surfaced in UI, zero-touch command included in response as fallback. Offline
   router (or `allow_offline_config`) → current zero-touch behavior. Delete the
   silent-success path (`setup.go:459-461`).

## Op Schema

```go
// package fleet (or new services/api/internal/rosops) — single definition,
// mirrored as JSON to hub-agent.
type ConfigOp struct {
    Menu   string            // e.g. "/ip/hotspot/server"   (allow-list key)
    Action string            // "remove_where" | "add" | "set" | "reboot"
    Match  map[string]string // remove_where/set selector, e.g. {"comment":"syntropy-hs"}
    Params map[string]string // add/set key-values
}
```

Wire: `POST /internal/v1/ros/exec` `{peer_ip, user, password, ops: [...]}`
→ `{results: [{index, ok, error}]}`. Sequential execution, **stop on first
failure** (partial-apply reported honestly). Max 200 ops / 256 KiB body /
8s per-op timeout.

### Allow-list (hub-agent side, deny by default)

`/ip/pool`, `/ip/dhcp-server/network`, `/ip/dhcp-server/option`,
`/ip/dhcp-server`, `/ip/hotspot`, `/ip/hotspot/profile`,
`/ip/hotspot/user-profile`, `/ip/hotspot/walled-garden`,
`/ip/hotspot/walled-garden/ip`, `/ip/firewall/filter`, `/ip/firewall/nat`,
`/ip/firewall/address-list`, `/ip/firewall/mangle`, `/ip/dns/static`,
`/interface/bridge`, `/interface/bridge/port`, `/interface/wireless`,
`/interface/wireless/security-profiles`, `/interface/wifi`,
`/interface/wifi/security-profiles`, `/interface/list`,
`/interface/list/member`, `/ppp/profile`, `/ppp/pppoe-server`,
`/system/scheduler`, `/system/graphing/resource`, `/system/ntp/client`,
`/system/reboot`. Everything else (esp. `/user`, `/file`, `/system/script`,
`/tool`) rejected with `MENU_FORBIDDEN`.

## Tasks

### A. hub-agent: live execution capability

1. `ros/api.go`: add `Exec(sentences [][]string) ([]Result, error)` — reuse
   existing `login`/`talk`/`send`/`recvSentence`; map `!trap`/`!done` to
   `{ok=false, error}` per sentence. Sentence form: `["/<menu>/<action>",
   "=key=val"...]`; `remove_where` sends `/<menu>/remove` + `?match` words;
   `set` sends `set` + `?match` + `=params` words (find-by-match then set —
   implement as print+set pair if RouterOS needs numbers, verify against ROS 7
   behavior; simplest robust form: `remove` accepts query words directly, `set`
   requires `.id` from a preceding `print ?match`).
2. `ros/handler.go`: replace lab-only `Apply` with `Exec` handler enforcing
   allow-list + limits; keep `LabMode` short-circuit (accept, report all-ok).
   Register route in `cmd/hub-agent/main.go` next to `/ros/apply` (keep old
   route as alias returning 410 Gone or repoint it to Exec).
3. Tests: allow-list table tests; `Exec` against a fake net.Conn speaking the
   API wire protocol (mirror adapter_test.go style).

### B. Fleet service: op builders + honest apply

4. Add op-builder functions alongside (not replacing) the renderers:
   `NetworkConfigOps(req, nasID) []ConfigOp` translating exactly what
   `RenderNetworkConfigRSC` emits (same remove-then-add idempotency, same
   defaults from `network_config.go`). Derive the fallback RSC **from the ops**
   (`opsToRSC`) so there is one source of truth; keep `RenderNetworkConfigRSC`
   delegating to it (existing tests keep passing via string equivalence where
   feasible — otherwise update assertions deliberately).
5. Same for one-offs: `MetricsEnableOps`, `TetherEnableOps`, `RebootOps`
   (mirror `RenderMetricsEnableRSC` etc. in rsc.go/settings.go/tether.go).
6. `ApplyNetworkConfig` rewrite:
   - Online + hub enabled → `HubClient.ApplyOps(...)`; success → job
     `succeeded` + per-op `result_report`; failure → job `failed`, `error_message`
     = failing op index/menu/error, still persist `apply_rsc` (ops-derived) +
     zero-touch bundle so UI can offer fallback.
   - Offline (or `allow_offline_config`) → current behavior (zero-touch), status
     `pending_zero_touch` (new status; update any status checks).
   - Remove unconditional `status = "succeeded"` block (setup.go:459-461).
7. `hubclient.go`: add `ApplyOps(ctx, peerIP, user, pass, ops)`; deprecate
   `ApplyRSC` (delete if unused after migration).
8. Handlers for metrics/tether/reboot: accept optional `apply=true` body/query —
   when set and router online, push ops and return `{applied, report}`; else
   return the derived RSC + zero-touch command as today (backward-compatible
   response shape).

### C. Security hardening (bootstrap script)

9. `rsc.go`: create `syntropy-edge` with restricted policy group —
   `/user group add name=syntropy-api policy=read,write,api,test,!local,!telnet,!ssh,!ftp,!password,!web` —
   instead of granting full policy. Additive; keep login flow identical.

### D. Web UI

10. Admin router-settings flow (`apps/web/src/components/admin/router-settings/`
    + bootstrap dialog): render per-op failure report from job
    (`result_report`, `error_message`); show zero-touch command block only when
    job failed or router offline. Update zod schemas in
    `src/lib/validation/router.ts` for new job status + report fields.

### E. Docs

11. HLD: rewrite §9.6 IF-API-ROSAPI (socket mode live for config management),
    document op schema + allow-list + failure semantics; note §11 modes table
    unaffected (AAA remains RADIUS). Note in Appendix A that bootstrap stays
    zero-touch.

## Risks / Edge Cases

- **ROS 7 `set` needs `.id`**: implement find-then-set inside hub-agent Exec;
  covered by fake-conn tests.
- **Partial applies** leave routers half-configured: ops ordered
  removes→adds→sets, fail-fast, and every op idempotent so retry-after-fix
  converges. Report shows exactly which op failed.
- **Reboot over WG**: safe — WG config persists on the router; tunnel re-establishes
  post-reboot (keepalive 25s already configured).
- **Credential availability**: routers without stored ROS creds (pre-000014
  bootstraps) → treat as offline-path (zero-touch fallback) with clear message.
- **Job status enum**: adding `failed` / `pending_zero_touch` — check
  `GetConfigJob` consumers and UI filters.

## Validation

1. `go build ./... && go vet ./...` in services/api and services/hub-agent.
2. Unit tests: op builders vs. expected ops (golden snapshots); hub-agent
   allow-list; Exec against fake API conn (incl. trap mapping, find-then-set);
   `ApplyNetworkConfig` success/fail/offline paths with a fake HubClient seam.
3. Existing `rsc_test.go` suite passes (fallback RSC derivation equivalent).
4. Manual/lab: `LabMode=1` end-to-end — apply network config online → job
   succeeded with all-ok report; kill hub-agent → job failed with error +
   zero-touch command present in response.
5. Live router checklist (post-deploy): apply config over WG; verify
   `/ip dhcp-server network print detail` matches intent; unplug WG mid-apply →
   honest failure; zero-touch fallback imports cleanly.
