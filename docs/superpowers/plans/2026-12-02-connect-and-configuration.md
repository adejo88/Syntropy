# Connect and Configuration Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The operator pastes one Connect command, the router reaches Connected as soon as the WireGuard handshake exists, and Configuration apply pushes a hotspot site over that tunnel without duplicate rules, untested PPPoE/IPoE, or a silent WAN cut.

**Architecture:** Keep the current rail (`pending_paste` → `connected` → `configuring` → `ready`). Rename only what operators, scripts, and HTTP clients see. The imported Connect script creates `wg-syntropy` and the UDP 13231 accept before it waits on DHCP, and it adds the hub peer before it creates the API user. Configuration apply stays an outbox job (`router_stage2`) of small idempotent RouterOS ops. Database columns and Go type names stay, so workers do not collide on a rename.

**Tech Stack:** Go fleet package in `services/api` (RouterOS script strings and chi routes), Next.js admin in `apps/web`, `go test` in `services/api`, existing web unit test for `apps/web/src/lib/stage2.test.ts`.

**Branch:** `feat/staged-routeros-bootstrap`. Do not open a new branch unless the master says so. Do not push. Do not commit until the master has approved that worker's diff.

---

## Master and workers

The master writes no product code. The master dispatches one worker at a time within a wave, reviews the diff and the test output, and either accepts it or sends it back. A later wave does not start on a rejected diff.

Workers do not see each other's chat. Paste the worker prompt from this plan in full. Each worker reads the files it is allowed to touch and stops at the boundary.

### Waves

| Wave | Workers | May run together | Starts when |
| --- | --- | --- | --- |
| 0 | Master only | no | Plan accepted |
| 1 | Worker A (Connect script), Worker B (apply safety) | yes, different files | Wave 0 accepted |
| 2 | Worker C (HTTP and admin UI) | no | A and B accepted |
| 3 | Worker D (read-only verifier) | no | C accepted |
| 4 | Master decision | no | D reports pass |

### Master accepts a worker only when all of these are true

- The diff touches only the files listed for that worker.
- The test command in that task was run from `services/api` or `apps/web`, and the output shows pass. A claim with no command output is a reject.
- The frozen rules below still hold. The master reads the diff for each forbidden string.
- No drive-by refactor, no new dependency, no migration file, no edit to `Makefile`.

### Master rejects immediately when the diff contains any of these

- Authula, `identity_links`, `AUTHULA_`, or a staff-login change.
- A new migration, or an edit to `000083_staged_bootstrap` or `000084_stage2_wizard`.
- A rename of columns `stage2_spec`, `stage2_spec_applied`, `stage2_cursor`, or outbox event `router_stage2`.
- A rename of `wg-syntropy`, `bridge-syntropy-hs`, `hs-syntropy`, `syntropy-profile`, `syntropy-hs`, `syntropy-hs-pool`.
- `192.168.88.1`, disabling user `admin`, or moving `mgmt_scope` off the last step.
- PPPoE or IPoE RouterOS ops emitted for an enabled service.
- `docker compose down`, `--remove-orphans`, or any host other than local tests.
- A commit or push the master did not approve.

### Frozen product language

| Operators see | Code and database keep |
| --- | --- |
| Connect script, Connect command | `RenderStage1RSC`, `StagedPasteCommand`, file `stage1_rsc.go` |
| Configuration | `Stage2Spec`, `Stage2Plan`, `stage2_spec` jsonb |
| Paste, Connected, Configuring, Ready, Failed | `pending_paste`, `connected`, `configuring`, `ready`, `failed` |
| `GET/PUT /v1/routers/{routerId}/configuration` | Go handlers may keep their function names |
| `POST .../configuration/preview` and `POST .../configuration/apply` | Outbox event `router_stage2` |

`GET /v1/routers/{routerId}/setup-state` stays for the paste dialog. Do not add `/setup`. Do not keep `/stage2` as an alias after Worker C. The only client is `apps/web`.

---

## Operator flow the team is protecting

1. Admin creates a router and copies one line, the Connect command.
2. On the board, that line brings up WAN DHCP only when it is missing, fetches `syntropy-connect.rsc`, and imports it in a detached `:execute`. The operator may close the terminal.
3. The imported script saves a backup, arms a 720-second rollback, creates `wg-syntropy` and the UDP 13231 accept, and only then waits for DHCP if it is not already bound. A bound client costs no extra second.
4. Enroll runs. The hub peer, tunnel address, and route are added before the `syntropy-edge` user.
5. The board polls confirm. The first attempts use a 2-second delay and a 3-second fetch limit. `ConfirmStage1` marks Connected on a live handshake. The 10-second handshake worker is the backup. The wizard already polls every 2.5 seconds.
6. The operator accepts hotspot defaults or edits ports, previews, and applies. Apply queues the existing outbox job. Re-apply replaces comment-keyed firewall, NAT, address, pool, and DHCP rows. It does not delete the guest bridge.
7. PPPoE and IPoE stay in the saved document and stay off. Enabling either is a validation error, and the plan emits no ops for them. A day-2 WAN interface or WAN type change is rejected unless apply sends `confirm_wan_change: true`.

---

## Wave 1 — Worker A: Connect script

**Files:**

- Modify: `services/api/internal/fleet/stage1_rsc.go`
- Modify: `services/api/internal/fleet/stage1_rsc_test.go`
- Modify: `services/api/internal/fleet/bootstrap_token.go` (default filename and the two `syntropy-stage1.rsc` strings only)
- Test: `services/api/internal/fleet/stage1_rsc_test.go`

Do not edit `stage2_*.go`, `main.go`, or `apps/web`.

- [ ] **Step 1: Write the failing order test**

Add this test to `stage1_rsc_test.go`. Keep `TestRenderStage1RSCContract` and `TestStagedPasteCommandIsOneDetachedLine`.

```go
func TestConnectScriptReachesThePeerBeforeTheAPIUser(t *testing.T) {
	rsc := RenderStage1RSC(testStage1Params())
	order := []string{
		"/system backup save name=syntropy-before-connect",
		"/interface wireguard add listen-port=13231 mtu=1420 name=wg-syntropy",
		"comment=syntropy-wg-listen",
		":while ($synWanI < 40) do={",
		"/v1/edge/enroll",
		"/interface wireguard peers add ",
		"/user group add name=syntropy-edge",
		"dst-path=\"syntropy-confirm.txt\"",
		"duration=3s",
		":delay 2s",
	}
	pos := -1
	for _, needle := range order {
		at := strings.Index(rsc, needle)
		if at < 0 {
			t.Fatalf("connect script missing %q", needle)
		}
		if at <= pos {
			t.Fatalf("%q must appear after the previous milestone", needle)
		}
		pos = at
	}
	if strings.Contains(rsc, "v11-stage1") || strings.Contains(rsc, "stage 1") || strings.Contains(rsc, "stage1") {
		t.Fatal("operator-facing script text must say Connect, not stage 1")
	}
	if !strings.Contains(rsc, "Syntropy connect") {
		t.Fatal("script header must say Syntropy connect")
	}
	if strings.Contains(rsc, "syn-confirm.res") || strings.Contains(rsc, "syn-enroll.res") {
		t.Fatal("fetch files must be syntropy-enroll.txt and syntropy-confirm.txt")
	}
}
```

Update the existing contract expectations in the same file:

- `v11-stage1` becomes `Syntropy connect`
- `pre-syntropy-stage1` becomes `syntropy-before-connect` (backup save, export file, backup load, watchdog log)
- `syntropy-stage1.rsc` becomes `syntropy-connect.rsc`
- `syntropy-stage1-watchdog.txt` becomes `syntropy-connect-watchdog.txt`
- Paste test still asserts one line, length under 4096, detached `:execute`, and the existing WAN prelude (`:while ($synPasteI < 30)` stays)

- [ ] **Step 2: Run the test and see it fail**

```bash
cd services/api && go test ./internal/fleet/ -count=1 -run 'TestConnectScriptReachesThePeerBeforeTheAPIUser|TestRenderStage1RSCContract|TestStagedPasteCommandIsOneDetachedLine'
```

Expected: FAIL because the header, backup name, file names, and order do not match yet.

- [ ] **Step 3: Reorder `RenderStage1RSC` and rename operator-facing strings**

In `stage1_rsc.go`, keep `stage1WatchdogSeconds = 720`. Add:

```go
stage1ConfirmFastTries = 8
stage1ConfirmFastDelay = "2s"
stage1ConfirmFetchDuration = "3s"
```

Leave `stage1ConfirmTries` and `stage1ConfirmDelay` (`15s`) for the slow tail. The confirm loop must do at most 8 fast tries, then the remaining tries up to `stage1ConfirmTries` (40) at 15s. Each `/tool fetch` of the confirm URL includes `duration=3s`.

Header comment block, replace the `v11-stage1` title with:

```text
# Syntropy connect — RouterOS 7+ (lockout-safe management tunnel)
```

The paragraph still says the script only does WAN DHCP, WireGuard, enroll, and confirm, and that guest, hotspot, and hardening are applied later over the tunnel. Do not use the words stage 1 or stage 2 in any string the board logs or the terminal prints.

Move blocks so the generated script order is:

1. RouterOS 7 gate and the existing interface wait (unchanged).
2. Backup `syntropy-before-connect` and export of the same name.
3. Background `:execute` watchdog, file `syntropy-connect-watchdog.txt`, delay 720s, load `syntropy-before-connect` when `$synStage1OK` is not true.
4. WAN interface enable, unbridge only when a bridge port exists, WAN list member, DHCP client add only when missing, DNS set only when no static and no dynamic servers exist. Do not start the `$synWanI` wait yet.
5. Create `wg-syntropy` (listen-port 13231, mtu 1420, comment `syntropy-mgmt`) when missing, read the public key, add `syntropy-wg-listen` for UDP 13231 when missing.
6. Then the existing `$synWanI < 40` loop. It must still exit on the first check when status is already `bound`.
7. Optional CA fetch, then enroll. Enroll destination file is `syntropy-enroll.txt`.
8. Parse the enroll body. On success, add the tunnel address, hub peer, management route, and `list=LAN interface=wg-syntropy` before any `/user` command.
9. Then the existing `syntropy-edge` group, user, and `/ip service set api address=$<tunnel subnet>`.
10. Confirm poll writing `syntropy-confirm.txt`, with `duration=3s` on that fetch.

Do not remove the nil-safe `[:typeof [:find ...]] != "nil"` checks. Do not touch factory `192.168.88.1`, admin, MAC-Winbox, or neighbor discovery.

In `bootstrap_token.go`, change the default and the two hardcoded `syntropy-stage1.rsc` strings to `syntropy-connect.rsc`. Leave `stagedPasteWANPrelude` and `pasteDHCPWaitSeconds` alone. That prelude is what makes a wiped board able to download the script. The imported script sees DHCP already bound and does not wait again.

- [ ] **Step 4: Re-run the tests**

Same command as Step 2. Expected: PASS.

Also run:

```bash
cd services/api && go test ./internal/fleet/ -count=1 -run 'Stage1|StagedPaste|ConfirmStage1'
```

Expected: PASS. If a test still expects `pre-syntropy-stage1` or `syn-confirm.res`, update that assertion in a `*_test.go` file only.

- [ ] **Step 5: Stop and report**

Return the diff stat, the test commands, and the pass lines. Do not commit.

---

## Wave 1 — Worker B: Configuration apply safety

**Files:**

- Modify: `services/api/internal/fleet/stage2_plan.go`
- Modify: `services/api/internal/fleet/stage2_validate.go`
- Modify: `services/api/internal/fleet/stage2_wizard.go` only if `RequestStage2Apply` must accept the WAN confirmation flag
- Modify: `services/api/internal/fleet/stage2_handler.go` only to read JSON `confirm_wan_change` and pass it through
- Test: `services/api/internal/fleet/stage2_plan_modes_test.go`
- Test: `services/api/internal/fleet/stage2_spec_test.go`
- Test: `services/api/internal/fleet/stage2_validate.go` tests in `stage2_spec_test.go`

Do not edit `stage1_rsc.go`, `bootstrap_token.go`, `main.go`, or `apps/web`. Do not rename bridges, the hotspot server, the profile, or pools.

- [ ] **Step 1: Write failing tests**

In `stage2_plan_modes_test.go`, replace `TestStage2PlanPPPoEAndIPoEGeneration` with:

```go
func TestStage2PlanIgnoresUntestedPPPoEAndIPoE(t *testing.T) {
	spec := Stage2Spec{
		WANInterface: "ether1",
		Services: []Stage2Service{
			{Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3"}, GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250", DNSName: "login.hotspot"},
			{Mode: ServiceModePPPoE, Enabled: true, Beta: true, Interfaces: []string{"ether4"}, GatewayCIDR: "10.21.0.1/24", PoolRanges: "10.21.0.10-10.21.0.250", ServiceName: "syntropy", LocalAddress: "10.21.0.1"},
			{Mode: ServiceModeIPoE, Enabled: true, Beta: true, Interfaces: []string{"ether2"}, GatewayCIDR: "10.22.0.1/24", PoolRanges: "10.22.0.10-10.22.0.250"},
		},
	}
	issues := ValidateStage2Spec(spec, Stage2ValidateInput{Inventory: []RouterInterface{
		{Name: "ether1"}, {Name: "ether2"}, {Name: "ether3"}, {Name: "ether4"},
	}})
	if !issueCodes(issues)["service_not_available"] {
		t.Fatalf("enabled PPPoE/IPoE must be rejected, got %+v", issues)
	}
	steps := Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "sekret", "", "", "")
	ids, all := flattenPlan(steps)
	for _, banned := range []string{"pppoe_plane", "pppoe_server", "ipoe_plane", "ipoe_server"} {
		if strings.Contains(ids, banned) {
			t.Fatalf("plan emitted %s", banned)
		}
	}
	if strings.Contains(all, "/interface/pppoe-server") || strings.Contains(all, "service=dhcp") {
		t.Fatalf("plan must not push PPPoE or IPoE servers:\n%s", all)
	}
}
```

Use the existing `issueCodes` helper. If `RouterInterface` needs more fields for validation to accept `ether3`, copy the fixture style from `sampleInventory` in `stage2_spec_test.go` instead of inventing a new shape.

Add:

```go
func TestStage2PlanFirewallAndGuestRowsAreReplaced(t *testing.T) {
	spec := Stage2Spec{
		WANInterface: "ether1", WANType: WANTypeDHCP,
		Services: []Stage2Service{{
			Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3"},
			BridgeName: GuestHotspotBridge, GatewayCIDR: "10.20.0.1/24",
			PoolRanges: "10.20.0.10-10.20.0.250", DNSName: "login.hotspot",
			WalledGarden: []string{"pay.example.com"},
		}},
	}
	_, all := flattenPlan(Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "sekret", "", "", ""))
	// flattenPlan prints "match comment=<c>" for remove_where and "param comment=<c>" for add.
	// Map key order inside one op does not matter; the remove op is written before the add op.
	for _, comment := range []string{"syntropy-nat", "syntropy-fwd-est", "syntropy-fwd-hotspot", "syntropy-coa-in", "syntropy-hs-gw"} {
		rmAt := strings.Index(all, "match comment="+comment)
		addAt := strings.Index(all, "param comment="+comment)
		if rmAt < 0 || addAt < 0 || rmAt > addAt {
			t.Fatalf("comment %s must be removed before it is added\n%s", comment, all)
		}
	}
	rmPool := strings.Index(all, "match name=syntropy-hs-pool")
	addPool := strings.Index(all, "param name=syntropy-hs-pool")
	if rmPool < 0 || addPool < 0 || rmPool > addPool {
		t.Fatalf("pool syntropy-hs-pool must be removed by name before it is added\n%s", all)
	}
	if strings.Index(all, "match comment=syntropy-wg-1") < 0 || strings.Index(all, "match comment=syntropy-walled-1") < 0 {
		t.Fatal("remove both the old syntropy-wg-1 row and syntropy-walled-1 before add")
	}
	if strings.Index(all, "param comment=syntropy-walled-1") < 0 || strings.Contains(all, "param comment=syntropy-wg-1") {
		t.Fatal("the new walled-garden row is syntropy-walled-1")
	}
	if strings.Contains(all, "/interface/bridge remove_where") {
		t.Fatal("re-apply must not delete the guest bridge")
	}
}

func TestStage2PlanSkipsRadiusWhenNoServiceIsEnabled(t *testing.T) {
	spec := Stage2Spec{WANInterface: "ether1", Services: []Stage2Service{
		{Mode: ServiceModeHotspot, Enabled: false},
	}}
	_, all := flattenPlan(Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "sekret", "", "", ""))
	if strings.Contains(all, "service=hotspot,ppp") {
		t.Fatal("empty configuration must not install a PPP RADIUS client")
	}
}

func TestStaticWANDoesNotOverwriteDNS(t *testing.T) {
	spec := Stage2Spec{WANInterface: "ether1", WANType: WANTypeStatic, WANAddress: "203.0.113.10/30", WANGateway: "203.0.113.9", WANDNS: "1.1.1.1"}
	_, all := flattenPlan(Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "sekret", "", "", ""))
	if strings.Contains(all, "/ip/dns") {
		t.Fatalf("static WAN must not write /ip/dns\n%s", all)
	}
}

func TestWANChangeRequiresConfirmation(t *testing.T) {
	applied := Stage2Spec{WANInterface: "ether1", WANType: WANTypeDHCP, Services: []Stage2Service{{
		Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3"},
		GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250", DNSName: "login.hotspot",
	}}}
	next := applied
	next.WANType = WANTypePPPoE
	next.WANPPPoEUser = "isp"
	next.WANPPPoEPass = "secret"
	in := Stage2ValidateInput{Inventory: sampleInventory(), Applied: applied}
	if !issueCodes(ValidateStage2Spec(next, in))["wan_change_unconfirmed"] {
		t.Fatal("WAN type change without confirmation must be an error")
	}
	in.ConfirmWANChange = true
	if issueCodes(ValidateStage2Spec(next, in))["wan_change_unconfirmed"] {
		t.Fatal("explicit confirmation must clear the WAN error")
	}
}
```

`flattenPlan` already exists in the plan test file. Match its real signature if the second return is not a flat string; assert on the op menus and params the helper actually exposes. Read the helper before editing the assertion text.

Add `ConfirmWANChange bool` to `Stage2ValidateInput` in `stage2_validate.go`.

- [ ] **Step 2: Run the new tests and see them fail**

```bash
cd services/api && go test ./internal/fleet/ -count=1 -run 'TestStage2PlanIgnoresUntestedPPPoEAndIPoE|TestStage2PlanFirewallAndGuestRowsAreReplaced|TestStage2PlanSkipsRadiusWhenNoServiceIsEnabled|TestStaticWANDoesNotOverwriteDNS|TestWANChangeRequiresConfirmation'
```

Expected: FAIL.

- [ ] **Step 3: Implement the guards**

`Stage2Plan`:

- Do not append `planPPPoEPlane`, `planIPoEPlane`, `planPPPoEServer`, or `planIPoEServer`. Leave those functions in the file so the diff stays small, and do not call them.
- In `planRADIUS`, when no service is enabled, return a step with no `/radius` add. Delete the fallback `[]string{"hotspot", "ppp"}`.
- In `planWAN` for `WANTypeStatic`, do not emit `/ip/dns`.
- In `planFirewall`, every `addOp` for NAT or filter is preceded by `rmWhere` on the same menu and the same `comment`.
- In `planCustomerPlane`, before each address add, `rmWhere("/ip/address", {"comment": comment+"-gw"})`. Before each pool add, `rmWhere("/ip/pool", {"name": comment+"-pool"})`. Do the same for the DHCP server and DHCP network in `planHotspotPlane` (`name` / `comment` `syntropy-hs`). Do not `rmWhere` the bridge, the VLAN, or the bridge port.
- Walled-garden extras use comment `syntropy-walled-<n>`. Before the add, `rmWhere` both `syntropy-walled-<n>` and the old `syntropy-wg-<n>`.

`ValidateStage2Spec`:

- If a service has `Enabled` and mode `pppoe` or `ipoe`, add an error `service_not_available` with message `PPPoE and IPoE are not available on this router yet. Use hotspot.`
- If `Applied` has a non-empty `WANInterface` or `WANType`, and either value differs from the new spec, and `ConfirmWANChange` is false, add error `wan_change_unconfirmed` with message `Changing the WAN interface or WAN type can drop the management tunnel. Confirm this change to apply it.`
- If `SyslogEnabled` is true, add a warning `syslog_not_applied` with message `Remote syslog is not applied yet.` Do not emit syslog ops.
- Change the FastTrack warning text so it does not say "Stage 2". Say `Configuration apply does not add or remove FastTrack rules.`

`RequestStage2Apply` passes `ConfirmWANChange` into validation. `ApplyStage2Handler` sets that flag from JSON `confirm_wan_change`. Preview does not set it, so preview still reports the warning/error before the operator confirms. Dry-run on apply stays working until Worker C removes the query flag; Worker B must not change route paths.

- [ ] **Step 4: Re-run fleet stage tests**

```bash
cd services/api && go test ./internal/fleet/ -count=1 -run 'Stage2|stage2'
```

Expected: PASS. Fix any test that still expects PPPoE ops or the old FastTrack sentence.

- [ ] **Step 5: Stop and report**

Return the diff stat and the pass lines. Do not commit.

---

## Wave 2 — Worker C: HTTP and admin UI

Start only after the master has accepted A and B.

**Files:**

- Modify: `services/api/cmd/api/main.go` (the four router routes around the current `/stage2` block only)
- Modify: `services/api/internal/fleet/stage2_handler.go` (comments and dry-run removal)
- Modify: `apps/web/src/lib/stage2.ts`
- Modify: `apps/web/src/components/admin/onboarding/stage2-wizard.tsx` (copy and hide PPPoE/IPoE controls; the filename stays)
- Modify: `apps/web/src/components/admin/onboarding/stage-rail.tsx` (the four status sentences only)
- Modify: `apps/web/src/app/(admin)/admin/routers/[id]/configure/page.tsx` (subtitle)
- Modify: `apps/web/src/app/(admin)/admin/routers/[id]/page.tsx` (the "Stage 2 wizard" label)
- Modify: `apps/web/src/app/(admin)/admin/routers/new/page.tsx` (strings that say stage 2)
- Test: `apps/web/src/lib/stage2.test.ts` if a string assertion breaks

Do not edit the Connect script or the plan generator except to call the validation flag the handler already understands.

- [ ] **Step 1: Switch the routes and the client together**

In `main.go`, replace the four routes with:

```go
r.Get("/routers/{routerId}/configuration", fleetH.GetStage2Wizard)
r.Put("/routers/{routerId}/configuration", fleetH.PutStage2Spec)
r.Post("/routers/{routerId}/configuration/preview", fleetH.PreviewStage2)
r.Post("/routers/{routerId}/configuration/apply", fleetH.ApplyStage2Handler)
```

Delete the `/stage2` routes. There is no second client.

In `stage2.ts`, call those four paths. `saveStage2Spec` uses `PUT` on `/configuration` with the spec JSON body. `applyStage2Spec` posts `{ spec, confirm_wan_change }` and does not append `?dry_run=1`. Remove the `dryRun` option from `applyStage2Spec`. Preview remains the only dry run.

In `ApplyStage2Handler`, stop reading `dry_run`. Apply always queues. Update the handler comment to the new path.

- [ ] **Step 2: Operator copy and the service checkboxes**

Replace user-visible "Stage 1", "Stage 2", "stage-1", and "stage 2" in the files listed above.

| Place | Copy |
| --- | --- |
| Configure page subtitle | `Choose interfaces and the hotspot, preview the change, and apply it over the management tunnel.` |
| Router page link | `Configuration` |
| Rail, failed | `Configuration failed. Fix the cause in the form and apply again. The Connect command does not need to be pasted again while the tunnel is up.` |
| Rail, pending paste | Keep the current Winbox and rollback facts. Say `Paste the Connect command`. |
| Rail, connected | `Tunnel is up. Review Configuration and apply when the ports look right.` |
| Rail, configuring | `Applying the guest network, RADIUS, and hotspot in small verified steps.` |
| Wizard empty state | `Paste the Connect command. This form opens after the router enrolls and reports its interfaces.` |
| Wizard toast on queue | `Configuration queued. Watch this page for Ready.` |

In `ServicesStep`, render only the hotspot service. Do not render PPPoE or IPoE checkboxes. Leave the data in the spec so a saved document still round-trips. Addressing and portal steps already no-op when those modes are disabled.

On the WAN step, when `view.day2` is true and the WAN interface or WAN type differs from `view.applied`, show a checkbox `I understand this can drop the management tunnel`. Apply sends `confirm_wan_change: true` only when that box is checked. Apply stays disabled while the warning is visible and the box is unchecked.

- [ ] **Step 3: Test**

```bash
cd services/api && go test ./internal/fleet/ ./cmd/api/ -count=1 -run 'Stage2|Configuration|Handler' 
cd apps/web && npx vitest run src/lib/stage2.test.ts
```

If `./cmd/api` has no matching tests, a compile is enough:

```bash
cd services/api && go test -c -o /dev/null ./cmd/api/
```

Expected: fleet tests PASS, web test PASS, `cmd/api` compiles. `vitest` may print the existing `NO_COLOR` / `MODULE_TYPELESS_PACKAGE_JSON` warnings. Do not add `"type": "module"` to fix them.

Search the web app for leftover route strings:

```bash
rg -n "/stage2" apps/web services/api/cmd/api
```

Expected: no matches.

- [ ] **Step 4: Stop and report**

Return the route list, the search result, and the test output. Do not commit.

---

## Wave 3 — Worker D: verifier

Read-only. Do not edit files. If a check fails, report the command and the failing lines to the master. Do not fix them.

- [ ] **Step 1: Run the fleet package**

```bash
cd services/api && go test ./internal/fleet/ -count=1
```

- [ ] **Step 2: Confirm the frozen rules in the tree**

```bash
rg -n "v11-stage1|syn-confirm.res|syn-enroll.res|/routers/\\{routerId\\}/stage2" services/api apps/web
rg -n "pppoe_plane|ipoe_plane" services/api/internal/fleet/stage2_plan.go
```

The first search must be empty. `pppoe_plane` may still exist as a function or a step ID literal inside an uncalled function. It must not be appended from `Stage2Plan`. Read `Stage2Plan` and quote the switch that skips those modes.

- [ ] **Step 3: Report**

Quote pass/fail counts. Do not say the board was tested. This wave does not paste to hardware.

---

## Wave 4 — Master

- [ ] Read Worker D's output. Accept the wave only if `go test ./internal/fleet/` passed and the searches match Step 2.
- [ ] Read the combined diff. Reject it if any reject rule at the top matches.
- [ ] Commit only if the user has asked for a commit. One commit message:

```text
feat(fleet): connect the tunnel first and apply configuration safely

Rename the operator-facing paste and wizard to Connect and Configuration.
Bring WireGuard up before the DHCP wait and the API user, and make
hotspot apply replace its firewall and address rows instead of stacking them.
```

- [ ] Do not push. Do not deploy. Do not paste the script onto a router that already peers with production.

---

## Non-goals

- Renaming Go types, database columns, or the outbox event.
- Renaming live RouterOS objects (`wg-syntropy`, `bridge-syntropy-hs`, `hs-syntropy`, `syntropy-profile`, pools). A later plan can migrate those with an explicit remove of the old object after the new one is serving.
- Guest CIDR `10.10.0.1/24`. Keep allocation from `10.20.0.0/16`.
- PCQ, FastTrack edits, SNMP, and applying syslog. A warning is enough when syslog is checked.
- The org anti-sharing tether rules. `shared-users=999` plus RADIUS `Simultaneous-Use` stays.
- The old full-seed generator in `rsc.go` and `seed_rsc.go`.
- Hardware proof on an L009. Say that the lab paste was not run.

---

## Self-review

- Connect speed is Worker A (script order and confirm fetch limit). The paste prelude still waits for DHCP once, which is required to download the script.
- Seamless apply is Worker B (replace-by-comment, no bridge delete, no PPPoE ops, WAN confirm, no DNS overwrite, no empty RADIUS fallback).
- Names are Worker C (routes and copy) plus Worker A (script header and files). Status values stay.
- Worker file lists do not overlap except `stage2_handler.go`, and only B then C touch it, in that order.
- No task renames a live hotspot object or adds a migration.
