# Tenda OAP1200V2.0 (W63AP) as a Syntropy hotspot AP on MikroTik

| Field | Value |
| :--- | :--- |
| Document ID | IMPL-2026-10-11-TENDA-MIKROTIK-AP |
| Date | 2026-10-11 |
| Status | **L2-bridge target configured 2026-10-12: one write applied (T11 time base, §11.1), every other target row verified as already correct (§11.2). Client-impacting items in §11.3 are still awaiting approval. Router access now goes through the hosted management plane (§12), whose OOB-SSH-disabled premise turned out to be wrong (§12.4). **Audit of the two Huawei APs (§13): both eKit cloud-managed; L2/DHCP posture correct; AP361 bypassed at 11:33 by re-registration, AP263 still captive — its bypass is pending approval (§13.4). AP361 has since been converted to FAT mode and verified bridged from its own web platform — Vlanif1 carries the `hs-dhcp` lease, one VLAN, no NAT, no AP-side DHCP (§14); AP263 remains unverified device-side.** |
| Branch | `fix/captive-portal-rca-remediation-plan` |
| Device | Tenda OAP1200V2.0 firmware, web UI `PRODUCT_NAME = "w63ap"` |
| Related | `docs/research/2026-08-09-captive-portal-grandstream-ap.md`, `docs/audits/2026-10-07-captive-portal-e2e-rca-remediation.md`, `docs/implementation/2026-10-04-router-bootstrap-remediation-plan.md`, `services/api/internal/fleet/rsc.go`, `services/api/internal/fleet/access_points.go` |
| Path note | The task prompt asked for `docs/hotspot/tenda-oap1200-mikrotik-plan.md`. There is no `docs/hotspot/` directory; repo convention is dated files under `docs/implementation/`. Moved here — say the word and I'll relocate. |

---

## 0. Safety posture for this work

1. **No credential in any artefact.** The AP admin password is deliberately not written in this document, in any log under `/tmp/tenda_watch/`, or in memory. One file still holds it: `/tmp/tj_cookies.txt` (the device stores the password *as the auth cookie value*, so the jar is the secret). It is kept alive only while the background telemetry watcher still needs to re-authenticate, and must be `rm`'d when monitoring ends.
2. **~15 real clients are on this AP.** Every step below carries a stated blast radius. Steps marked `CLIENT-DROP` disconnect everyone; they need a maintenance window and a go-ahead.
3. **Form-equivalent writes only.** No `dhcpsCfgSet` or other raw `POST /goform/modules` payload will be used unless every key it writes is documented — the observed `dhcpsCfgGet` response contains fields the UI does not expose, and a partial write can silently zero them.
4. **Evidence over theory.** §1 and §2 are observations from the device's own API and log, with timestamps. §5 is documentation-backed. Where documentation does not settle a question, it is listed in §9 as an open item rather than guessed.

---

## 1. Live incident: the AP hard-hung at 19:17 and is still down

This happened mid-investigation and is the most important input to the plan.

| Wall clock | Observation | Source |
| :--- | :--- | :--- |
| 19:12:51 → 19:13:11 | 16 leases, 16 unique MACs, pool `10.16.16.100–10.16.16.120` | `/tmp/tenda_watch/leases.jsonl` |
| **19:13:31** | Lease table returns **0** — every client gone — while the AP is still fully pingable | `leases.jsonl` |
| 19:13:31 → 19:17:51 | AP answers ping at a steady ~0.9–1.3 ms; web API still serves telemetry | `rtt.log` lines up to 990 |
| **19:17:54** | First `LOSS`; 100 % loss from here on | `rtt.log:988` |
| 19:18:10 | Telemetry `up=DEADs cpu=- ram=-`; every re-auth attempt since has failed | `telemetry.log` |
| 19:17 → 19:35+ | `en8` carrier **never dropped**; still `media: 10baseT/UTP <full-duplex> status: active`; no ARP entry for the AP on either `10.16.16.169` or its static `192.168.1.95`; Mac fell to APIPA `169.254.10.181` | `fine_link.log` (only line: `19:01:07 LINK status: active`), `ifconfig en8`, `arp -a` |
| 19:35:24 | Still down (~18 min), no `recovery.log` entry | watcher pid 57852 |

Why this matters more than the earlier restart storm:

- A **reboot** re-announces itself: the AP re-enters discovery state, serves its fallback DHCP, and answers on `10.16.16.169` within about a minute. We saw exactly that pattern at 18:49.
- A **PoE brownout** drops the Ethernet carrier. The carrier stayed up continuously.
- What we have instead is **21+ minutes of silence with a live PHY** — the switch fabric/PHY is powered and linked, the CPU is not. That is a hang or a watchdog lock-up, and it can only be cleared by a power cycle.
- The device's own log cannot explain it: the ring buffer holds ~37 entries and is **cleared at boot** (the 18:32 boot left only `System Start Success` and later entries). History self-destructs precisely when we need it.

**Consequence for the plan:** the fix list cannot start at "disable the AP's DHCP". Until the hang is characterised (power cycle + known-good cable + stable 100M/1G link), any config work is being done on a device that dies mid-change. Step 0 in §7 is therefore physical.

---

## 2. Root-cause model for "it keeps restarting"

Two distinct symptoms were separated by evidence, and a third is now added.

**A. Genuine boots.** RTC-epoch boot computed at 18:32:46 (Tenda's RTC starts at `2011-05-01 00:00:00`, so HTTP `Date:` and `sysStatus.runningTime` give two independent boot oracles). `sysLogGet` shows `System Start Success` with **no preceding fault entry** — the log is cleared at boot, so the cause is unrecoverable from the device.

**B. Service-level restart storm — 18:49:23 → 18:49:41** (verbatim from `/tmp/tenda_watch/log_events.txt`):

```text
18:49:23 System | check network  success
18:49:24 System | AP enter in discovery state.
18:49:26 System | DHCP Server Stop
18:49:26 System | 2.4GHz WiFi(wlan1) down
18:49:26 System | 2.4GHz WiFi(wlan1-va0) down
18:49:28 System | DHCP Server Start
```

Uptime was unaffected across this window, so clients saw "the AP restarted" while it had not. Radios down + DHCP restart = total Wi-Fi outage for ~15 s.

The trigger is documented. Tenda's OAP1200 guide, LAN Setup (§4.1, p.24) and the factory-defaults appendix (§A.1, p.118) state:

> "If there is a DHCP server on the LAN where the AP is deployed, the IP Address Type of the AP LAN port will be automatically changed to DHCP (Dynamic IP Address), and the AP will automatically obtain an IP address from the DHCP server."

So the AP **auto-flips its own IP Address Type** based on whether it detects a DHCP server upstream. The `enter in discovery state` event is that negotiation failing/renumbering, and it tears down the radios and its own DHCP service as part of the transition. This is the mechanism behind the "keeps restarting" report: an unstable uplink (see C) makes the AP repeatedly re-enter discovery state.

**C. The uplink physical layer is degraded.** `en8` negotiates `10baseT/UTP` against the AP with the Mac's static IP and no cable longer than a metre. Tenda's own guidance (§4.1, p.25) is explicit that 10 Mbps full-duplex mode exists *only* for runs over 100 m and requires the peer port to auto-negotiate, "Otherwise, the PoE/LAN port of the AP may not be able to properly transmit or receive data." A 10BASE-T result at ~1 m means a damaged pair, bad crimp, or moisture in the run. This is the prime suspect for both the discovery-state flapping and the hang.

**D. DHCP pool starvation (real, but a symptom, not the cause).** Observed pool `10.16.16.100–.120` = **21 addresses**, lease **300 s**, peak occupancy **20/21** with **20 unique MACs** for ~15 real devices — clients randomise MACs (one phone held two leases under two MACs). Starvation only exists because the AP was serving DHCP itself; once the MikroTik answers, the pool stops mattering. Tenda recommends **1 day** as the lease time for its own server (§4.2.2, p.27).

**E. Unresolved from documentation.** `dhcpsCfgGet` reports `enable:0, status:0` while the device demonstrably leases addresses. The official guide says the AP's DHCP server is "disabled by default" (§4.2.1, p.26) and describes no "Intelligent DHCP" switch. The most consistent reading is that in discovery state the AP force-runs a fallback server regardless of the configured flag — which means *disabling DHCP on the AP is not achievable while the uplink keeps failing*, and fixing C is the actual remediation. Needs re-verification on a reachable device (§9, Q6).

---

## 3. Target topology

```text
                         ┌──────────────────────────────┐
        ISP / fibre ───► │  MikroTik  (NAS + Hotspot)   │
                         │  ether1 = WAN                │
                         │  bridge-syntropy-hs          │
                         │    · ip hotspot  (portal)    │
                         │    · dhcp-server (ALL leases)│
                         │    · dns-name login.hotspot  │
                         │    · radius → Syntropy AAA   │
                         │  ether2..ether5 = HS bridge  │
                         └───────────┬──────────────────┘
                                     │ CAT-pair, KNOWN GOOD
                                     │ (into ether2–5, never ether1)
                              ┌──────┴───────┐
                              │ PoE injector │  verify 802.3af budget
                              └──────┬───────┘
                                     │
                     ┌───────────────┴────────────────┐
                     │  Tenda OAP1200V2.0 / W63AP     │
                     │  Working Mode = AP             │
                     │  IP Address Type = Static      │
                     │    (outside hs pool)           │
                     │  AP DHCP Server = Disable      │
                     │  1 SSID, portal OFF, QVLAN OFF │
                     │  Uplink Detection = decision   │
                     └───────────────┬────────────────┘
                                     │ Wi-Fi (no routing, no portal)
                                  Phone ──► DHCP from MikroTik ──► Hotspot ──► Gate ──► RADIUS
```

Rule inherited from the Grandstream precedent (`docs/research/2026-08-09-captive-portal-grandstream-ap.md:38-45`): the AP is a Layer-2 radio. If it runs its own portal or DHCP, clients never reach the MikroTik Hotspot and there is no Gate — which is exactly the failure documented in `docs/design/2026-08-26-captive-portal-e2e-system-design.md:96`.

## 4. Role ownership

| Device | Role | Captive portal | DHCP |
| :--- | :--- | :--- | :--- |
| MikroTik | gateway, NAS, hotspot, AAA client | **ON** | **ON — sole authority, all leases incl. the AP's** |
| Tenda OAP1200V2.0 | L2 radio, bridged | **OFF / not present** | **OFF** |
| Syntropy cloud (VPS) | Gate, FreeRADIUS | portal front-end | none |

---

## 5. Current → Target → Why → Source

`[UI]` = path in the AP's web UI as documented by Tenda. `[DEV]` = value read from the live device's own API during this investigation. `[RSC]` = emitted by the Syntropy router bootstrap generator.

### 5.1 Tenda side

| # | Setting | Current (observed) | Target | Why | Source |
| :--- | :--- | :--- | :--- | :--- | :--- |
| T1 | Ethernet Mode `[UI Internet Settings > LAN Setup]` | 10baseT/UTP negotiated `[DEV]` | `Faster Speed (Auto Negotiation)` **after** replacing cable + PoE source | 10M mode is documented only for >100 m runs and requires the peer to auto-negotiate; a 1 m patch at 10M ⇒ cable/PHY fault. Prime suspect for the discovery-state flapping and the hang. | Tenda OAP1200 UG V1.0 §4.1 p.25 |
| T2 | Working Mode `[UI Quick Setup]` | AP (Tenda default) — **not yet re-read on this unit** | `AP` (never `Client+AP`) | Client+AP wirelessly bridges the uplink; a hotspot AP must convert wired→wireless. | §2.1.1–2.1.2 p.11–13; §A.1 p.118 |
| T3 | IP Address Type `[UI Internet Settings > LAN Setup]` | `Static IP` 192.168.1.95/24 gw 192.168.1.1 `[DEV]`; falls back to 10.16.16.169 in discovery state | `Static IP` **inside the hotspot subnet, outside `hs-pool`** (Branch B: `10.10.0.2/24`, gw `10.10.0.1`), mask/gw must exactly match the bridge subnet | The AP auto-converts Static→DHCP whenever it detects an upstream DHCP server, and re-enters discovery state when negotiation fails. A correct static gw on the same L2 as the bridge gives it a deterministic management path and keeps it out of the lease pool. Tenda recommends Static for "only one or several APs". | §4.1 p.24; §A.1 p.118; MikroTik DHCP doc (pool = ranges you distribute) |
| T4 | DHCP Server `[UI Internet Settings > DHCP Server > DHCP Server]` | form reads `enable:0, status:0` yet the unit leased `[DEV]` | `Disable`; then confirm the page's own client list stays empty under load | Two DHCP servers on one L2 = wrong gateway/DNS, conflicts, no portal. Tenda: "By default, this function is disabled"; "ensure that the IP address pool of the AP does not overlap" with another server. | §4.2.1–4.2.2 p.26–27 |
| T5 | If DHCP server must stay reachable for emergencies | pool `10.16.16.100–.120` (21), lease 300 s `[DEV]` | n/a — target is off. Interim only if the AP cannot be re-homed this week: pool ≥ 64, lease `1 day` | 21 addresses / 5 min / randomised MACs peaked at 20/21 — starvation proven. Tenda recommends 1 day. | §4.2.2 p.27; leases.jsonl |
| T6 | SSID `[UI Wireless > SSID Settings]` | 12× `2.4GHz WiFi up` at boot, guest SSID `Syntropy WiFi`, Security **None** `[DEV]` | **One** customer SSID per band; all unused SSID slots disabled; keep it open **or** WPA2-PSK (the hotspot intercepts either way) | §A.1: 8 SSID slots per band, "By default, the primary SSID is enabled, and the other SSIDs are disabled" — 12 radio instances up means far more than the primary is live. Extra SSIDs = extra beacons, extra confusion for the portal, and an open network with no billing gate. | §5.1 p.29+; §A.1 p.118 |
| T7 | Captive portal on the AP | not offered by this firmware's guide | **must stay absent/disabled**; verify no "guest portal/web auth" is enabled on the unit | MikroTik HotSpot must be the only interceptor: "set HotSpot interface as bridge interface, not as bridge port". | MikroTik HotSpot doc; Tenda guide has no portal feature |
| T8 | QVLAN `[UI Wireless > QVLAN Settings]` | disabled `[DEV]` | **leave disabled**; untagged into `bridge-syntropy-hs` | Flat L2 is what the bootstrap assumes; enabling QVLAN reboots the AP and needs matching switch trunk/PVID config. | §5.9.1–5.9.3 p.77–81 (note: "Click OK … Wait for the automatic reboot of the AP") |
| T9 | Deployment Mode `[UI Advanced > Deployment Mode]` | `Local` (default) | `Local`; **do not** join Tenda Cloud / Cloud AC | Cloud(Fat AP) hands management to a remote AC address; cloud maintenance is an outbound dependency for a billing AP. | §6.1.1–6.1.2 p.82–84; §6.4 p.94–95 |
| T10 | Uplink Detection `[UI Tools > Uplink Detection]` | unknown — must read | **decision (§9 Q4).** Recommended: **disabled**; if enabled, Host1/Host2 = the MikroTik hotspot gateway IP, Ping Interval ≥ default 10 min | Documented behaviour: "If all the hosts are not reachable, the AP **stops its wireless service**". On a flaky uplink this converts a soft link failure into a hard, total outage of the paid service — a candidate for symptom B. | §7.6.1–7.6.2 p.116–117 |
| T11 | System Time `[UI Tools > Date & Time > System Time]` | `Manual` (Tenda default) `[DEV]` | `Sync with Internet Time`, correct Time Zone, sensible Sync Interval | Logs are forensically useless while the RTC restarts at the 2011 epoch (that is why the boot log reads `2011-05-01 00:00:0x`). §A.1: Manual is default; §7.1: "This enables the AP to automatically correct its system time after being connected to the internet" — i.e. it needs T3 to be right first. | §7.1.1 p.98–99; §A.1 p.118 |
| T12 | RF `[UI Wireless > RF Settings]` | 2.4 GHz 26 dBm, 20/40 MHz, 11b rates mandatory `[DEV]` | lock channels per site survey, 2.4 GHz ≤ 20 dBm, 20 MHz on 2.4 GHz, 40 MHz+ only on 5 GHz | Hygiene, not the fault. Deferred so the change order stays short and the CLIENT-DROP steps are grouped. | §5.2 p.56; §5.3 p.59 |
| T13 | Traffic Control `[UI Advanced > Traffic Control]` | unknown | **Disable** | Rate limiting is enforced by RADIUS/MikroTik-Group + `shared-users=1` in Syntropy; a second, uncoordinated limiter on the AP makes paid tiers undebuggable. | §6.2.1–6.2.2 p.85–86; `services/api/internal/fleet/tether.go:62-75` |
| T14 | Access Control | unknown | disabled | Client isolation/anti-sharing is a hotspot-layer concern here. | §5.7 p.72–74 |
| T15 | SNMP | off (`SNMP Stop` in boot log) `[DEV]` | stay off | No NMS in this deployment. | §6.3 p.88–92 |
| T16 | Account | admin password set (not recorded anywhere) | keep; ensure not `admin/admin` | §A.1 defaults are `admin|admin` (admin) and `user|user` (guest) — a public-facing AP must not be on defaults. | §A.1 p.118; §7.3 p.108–109 |
| T17 | Backup | none taken | `Tools > Maintenance > Backup/Restore` → export config **before** T3/T4/T6 | Reversibility for §7. | §7.2.4 p.104 |

### 5.2 MikroTik side (what the AP depends on)

| # | Setting | Target | Why | Source |
| :--- | :--- | :--- | :--- | :--- |
| M1 | `/interface bridge` + ports | AP uplink port is a **member** of `bridge-syntropy-hs`; the **Hotspot and DHCP server are bound to the bridge interface itself**, never to a member port | "set HotSpot interface as bridge interface, not as bridge port, do not add public interfaces to bridge ports"; and DHCP "cannot function correctly on a dummy (empty bridge) interface" | MikroTik HotSpot doc; DHCP doc |
| M2 | `/ip pool` `hs-pool` | ranges cover every client but **exclude the AP's static mgmt IP** (T3) | Pool = addresses distributed; overlap with a static host = conflict | DHCP doc `/ip pool add name=<name> ranges=<start>-<end>`; `[RSC] rsc.go:774-801` default `10.10.0.10-10.10.0.250` |
| M3 | `/ip dhcp-server` | `lease-time=1h`, `authoritative=yes`, `disabled=no` on the bridge | 1 h replaces the AP's 5 min/21-address behaviour with a real pool; `authoritative` controls NAK behaviour for unfamiliar requests | DHCP doc; `[RSC] rsc.go:797-798` |
| M4 | `/ip dhcp-server network` | `address=<subnet> gateway=<hs-gw> dns-server=<hs-gw>` | Clients must get the hotspot gateway + resolver or the portal never appears | DHCP doc; `[RSC]` |
| M5 | `/ip hotspot profile` | `use-radius=yes`, `login-by` includes **`http-pap`**, `dns-name=login.hotspot`, `hotspot-address`, `html-directory` (full path incl. `/flash/…`) | RouterOS default is `http-chap, cookie`; without `http-pap` the Gate's "Connect" POST cannot auto-authenticate. `dns-name` is what makes the splash resolve. | HotSpot doc; `[RSC] rsc.go:505-516`; precedent doc §6 "login-by without http-pap" |
| M6 | `/ip dns static` (or `dns-name` auto-registration) | `login.hotspot → <hs gateway IP>` | HotSpot "registers the dns-name in the DNS cache automatically" — confirm it actually resolves | HotSpot doc |
| M7 | `/ip hotspot ip-binding` | `mac-address=<AP LAN MAC> type=bypassed comment=syntropy-ap-<uuid>` | Documented: bypass "performs the translation, but excludes client from login to the HotSpot" — without it the AP's own management traffic is captured by the portal | HotSpot doc; `services/api/internal/fleet/access_points.go:34-59` |
| M8 | `/ip hotspot walled-garden` | Gate host/IP, API, PSPs, hotspot self — **not** OS probes | Pre-auth reachability for the payment page | HotSpot doc; `[RSC] rsc.go:1327-1339` |
| M9 | `/radius` | `service=hotspot`, `address=`, `secret=`, `authentication-port=`/`accounting-port=`, `src-address=`, `timeout=` (default 1100 ms) | RADIUS-first AAA is the Syntropy design; vouchers are redeemed at the Gate and are never the AAA secret. Note RouterOS syntax is `/radius add … address= secret= src-address=` — **not** `/radius server add`, and **not** `source=`. | RADIUS doc; `services/api/internal/radiuswriter/` |
| M10 | `/radius incoming` | **verify the CoA listen port.** RouterOS `/radius incoming` defaults to **1700**, while `services/api/internal/fleet/coaclient.go:20` sends to **3799**. Set the router to 3799 (or the hub-agent to the router's port) and confirm with a CoA test | If these disagree, disconnect-on-expiry silently fails — directly relevant to the open "expiry not enforced" item in the voucher→RADIUS audit | RADIUS doc ("listening endpoint defaulting to 1700, not 3799"; "Packet-of-disconnect functionality remains unsupported") |
| M11 | `/system ntp client` | `enabled=yes mode=unicast` + reachable servers; FQDN servers require working `/ip dns` | Router time drives accounting timestamps | NTP doc |
| M12 | `/interface bridge arp` | **decide, don't inherit.** Bootstrap forces `arp=proxy-arp` (`rsc.go:793`); ARP doc defines `proxy-arp` as replying "to other interfaces" and `local-proxy-arp` as replying "to the same interface", with `enabled` as normal dynamic ARP. Neither doc endorses proxy-arp for a single-subnet hotspot bridge | Wrong ARP mode on a hotspot bridge causes client-isolation/ARP-table symptoms that look like portal bugs. Read the live value first; changing it is CLIENT-DROP-class and needs its own decision (§9 Q5) | ARP doc; `[RSC] rsc.go:793` |

---

## 6. VLAN / bridge plan

- **Flat, untagged.** AP LAN/PoE port → MikroTik `ether2..ether5`, all members of `bridge-syntropy-hs`. Tenda QVLAN stays disabled (T8); RouterOS side needs no VLAN-aware bridge, no `vlan` interface, no PVID work. This matches the working Grandstream precedent and the bootstrap generator, which emits bridge ports without VLAN config.
- **Management and customer traffic share the hotspot subnet.** The AP's static address sits inside the hotspot /24 but *outside* `hs-pool` (M2), and is exempted from the portal by MAC binding (M7). No separate mgmt VLAN is required for a single AP; if a second site adds VLANs, revisit with `bridge-syntropy-mgmt`, which the bootstrap already models (`rsc.go:806-819`, `192.168.88.10-.50`).
- **Never** put the AP uplink on `ether1`/WAN — hotspot rules must not be applied to the public interface (HotSpot doc: "do not add public interfaces to bridge ports").
- **Subnet branch is unresolved** (§9 Q1): Branch A = this site really runs `192.168.1.0/24` with the MikroTik at `192.168.1.1`; Branch B = the Syntropy hotspot runs `10.10.0.0/24` (`hsGW` default, `rsc.go`) and `192.168.1.1` is a third-party ISP router that must be replaced or bridged behind. T3's values depend entirely on which is true, so **no AP IP change before Q1 is answered.**

---

## 7. Safe change order

Each step: what, blast radius, verify gate, rollback. Do not skip a verify gate; do not batch steps.

**Step 0 — Recover the hung device (physical).** `CLIENT-DROP: total`. Unplug PoE 10 s, replug. If it does not return on `10.16.16.169`/`192.168.1.95` within 2 min, or the hang recurs, this is a hardware/firmware fault and configuration work stops. Rollback: n/a. *Gate:* `sysStatus.runningTime` starts at 0, AP answers HTTP, log shows one `System Start Success`.

**Step 1 — Re-cable and prove the link (physical).** Replace the patch lead and, if possible, the PoE source; re-check `en8` for `100baseTX`/`1000baseT`. `CLIENT-DROP: ~5 s` per unplug. *Gate:* carrier at ≥100 M sustained, no flaps in 15 min of `fine_link` sampling. Rollback: swap back; nothing is written.

**Step 2 — Read-only baseline from the AP.** Capture `sysStatus`, `lanManageCfgGet` (IP Address Type, Ethernet Mode, gateway), `dhcpsCfgGet` **full key list**, SSID table + enabled count, RF, Date & Time, Uplink Detection, Deployment Mode, Traffic Control, System Log. `blast radius: none`. **Done 2026-10-12 — results in §10.4; raw JSON in `/tmp/tenda_watch/baseline/` with the login secret redacted and no cookie jar kept on disk.** Rollback: n/a. **This step is what makes T4's write semantics provable instead of guessed.**

**Step 3 — Read-only baseline from the MikroTik.** §8 block A. Also `/system backup save`, and `/export` archived. `blast radius: none`.

**Step 4 — Answer Q1/Q2 (site subnet + which device is upstream).** Decision, not a change. Nothing below moves until this is settled.

**Step 5 — MikroTik: reserve + bypass the AP *before* the AP is re-homed.** `/ip hotspot ip-binding add mac-address=<AP MAC> type=bypassed` (M7) and, if the AP is left on DHCP, `/ip dhcp-server lease add address=<chosen> mac=<AP MAC> server=hs-dhcp` outside `hs-pool`. `blast radius: none` for existing clients. *Gate:* both rows appear, `disabled=no`. Rollback: `/ip hotspot ip-binding remove [find comment="syntropy-ap-…"]`; same for the lease. **Ordering matters:** doing this after the AP is on the bridge means an interval where the AP's own traffic is portal-captured and it is unmanageable.

**Step 6 — Tenda: config backup** (T17) via `Tools > Maintenance > Backup/Restore`. `blast radius: none`. Rollback: this file *is* the rollback.

**Step 7 — Tenda: Ethernet Mode → Faster Speed** (T1). `~10 s` drop. *Gate:* link ≥100 M. Rollback: restore Auto/previous setting (only if the new cable turns out to be the problem).

**Step 8 — ~~Tenda: DHCP Server → Disable~~ CANCELLED 2026-10-12 (§10.4).** The AP reports `dhcpsCfgGet enable:0, status:0` with `dhcpsClientList []`, i.e. its server is already off and leasing to nobody; writing `dhcpsCfgSet` would only risk zeroing keys whose UI equivalents were never exercised. Rollback: n/a.

**Step 9 — Tenda: IP Address Type / static address + mask + gateway** (T3). `CLIENT-DROP: full, 30–60 s` (address re-negotiation drives the discovery-state transition we are trying to stop). Must be done from a directly-connected Mac with a matching static IP. Rollback: set values back from Step 2, or factory reset (§7.2.2 p.102) as last resort. *Gate:* AP answers HTTP at the new address **and** the log stays free of `AP enter in discovery state` for 30 min.

**Step 10 — Re-home the AP onto the MikroTik bridge port.** `CLIENT-DROP: 5–30 s`. *Gate:* §8 block C — clients receive leases whose `server_identifier` is the MikroTik. Rollback: move the cable back to the previous switch port.

**Step 11 — Tenda: SSID consolidation** (T6). `CLIENT-DROP: full re-association`. Maintenance window; do last among AP-affecting steps because it is the most visible to customers. Rollback: re-enable prior SSIDs from Step 2's SSID table.

**Step 12 — Tenda: Uplink Detection decision** (T10), **Time sync** (T11), **Deployment Mode / cloud off** (T9), **Traffic Control off** (T13), **Access Control off** (T14). Small, reversible, one at a time.

**Step 13 — MikroTik: portal + AAA correctness** (M5, M6, M8, M9), then the **CoA port reconciliation** (M10). Verify with `/radius` test and one real voucher through the Gate. `blast radius: none` for already-online clients unless the profile is edited in place.

**Step 14 — End-to-end phone test** (§8 block D), then close with the RCA cross-check in §9.

---

## 8. Verification checklist

**Block A — MikroTik, expected rows** (also the operator set in the precedent doc §5):

```text
/interface bridge print where name="bridge-syntropy-hs"
/interface bridge port print where bridge="bridge-syntropy-hs"
/interface print where name~"ether" and comment~"syntropy"
/ip address print where comment~"syntropy-hs"
/ip pool print
/ip dhcp-server print detail
/ip dhcp-server network print
/ip dhcp-server lease print where server="hs-dhcp"
/ip dns static print where comment~"syntropy"
/ip hotspot print
/ip hotspot profile print detail
/ip hotspot walled-garden print
/ip hotspot active
/ip hotspot ip-binding print
/radius print detail
/radius incoming print
/system ntp client print
/system clock print
```

Expect: hotspot + DHCP bound to `bridge-syntropy-hs` (not a member port); the AP's uplink port listed as a bridge member; `lease-time=1h`; `authoritative=yes`; `dns-server=<hs gateway>`; `use-radius=yes`; `login-by` contains `http-pap`; the AP MAC present with `type=bypassed`; `/radius incoming` port agreeing with the hub-agent.

**Block B — AP answered by the MikroTik, not the Tenda.** From a client (macOS example):

```text
ipconfig getpacket en0 | grep -E 'yiaddr|server_identifier|lease'
```

Expect `server_identifier (ip): <hs gateway, e.g. 10.10.0.1>` and `lease` ≈ 3600 s — **not** `10.16.16.169`, **not** ~300 s. And on the AP, `Internet Settings > DHCP Server > DHCP Clients` stays **empty** under load.

**Block C — the fault is actually gone (this is the real acceptance test).** Poll the AP for 60 min:

| Check | Expected |
| :--- | :--- |
| `sysStatus.runningTime` | monotonically increasing; never resets |
| `sysLogGet` | **no** `AP enter in discovery state`, **no** `DHCP Server Stop`/`Start`, **no** `wlan1 … down` after Step 9 |
| HTTP `Date:` header | real wall-clock time (T11 done), never `2011-…` |
| `en8`/peer link | `100baseTX` or `1000baseT`, zero carrier events in `fine_link.log` |
| ICMP to the AP | 0 % loss, no `LOSS` lines |
| client count | stable; no pool starvation (MikroTik pool ≫ client count) |

**Block D — money path.** Phone joins the customer SSID → OS captive probe returns the splash, not a 404/redirect loop → `login.hotspot` resolves → Gate page loads pre-auth (walled garden) → redeem voucher → **Connect** authenticates → ` /ip hotspot active` shows the session with the phone's MAC in `Calling-Station-Id` → internet works → CoA disconnect test terminates the session (`/radius` + hub-agent on the reconciled port) → after expiry the client is really cut off.

**Block E — regression.** Second radio/AP on the same SSID name (if present at the site) still roams; admin panels, `/ip hotspot host`, and the existing RCA-01…07 items from `docs/audits/2026-10-07-captive-portal-e2e-rca-remediation.md` are unaffected.

---

## 9. Open questions / physical-visit items

| ID | Question | Who answers | Blocks |
| :--- | :--- | :--- | :--- |
| Q1 | Which device is actually upstream at this site — is `192.168.1.1` the MikroTik running the Syntropy hotspot, or a third-party ISP router? What is the hotspot subnet/pool intended here (Branch A `192.168.1.0/24` vs Branch B `10.10.0.0/24`)? | physical + `/ip address print` | **T3, Step 9, everything** |
| Q2 | Is a MikroTik physically in the loop at all right now? The AP was reaching its fallback state, which suggests its uplink did **not** see a DHCP server for stretches. | physical | Step 10 |
| Q3 | **The hang at 19:17**: does the device return on a power cycle, and do its LEDs behave as Step 0 expects? Still down at the time of writing (≈18 min, carrier up). | physical | all |
| Q4 | ~~Uplink Detection on/off~~ **Closed 2026-10-12 (§10.4): `sysUplinkCheckGet enable:false` — it is already off, so Step 12 is a no-op.** But that removes guide §7.6 as the explanation for the 2026-10-11 teardown → see Q13. | investigation | T10, Step 12 |
| Q5 | **`arp=proxy-arp`** on `bridge-syntropy-hs`: inherited from `rsc.go:793`. Keep, switch to `enabled`, or `local-proxy-arp`? Docs define the modes but do not endorse proxy-arp for a single-subnet hotspot bridge. | you + live `/interface bridge print detail` | M12, Step 13 |
| Q6 | **Closed 2026-10-12 (§10.4): the AP's DHCP server is genuinely off** — full 12-key `dhcpsCfgGet` read with `enable:0, status:0` and `dhcpsClientList []`. No `dhcpsCfgSet` write is justified; Step 8 is cancelled. | — | T4, Step 8 |
| Q7 | CoA port: RouterOS `/radius incoming` defaults to **1700**, repo assumes **3799** (`coaclient.go:20`). Which side changes? | live router + hub-agent config | M10 |
| Q8 | Is the Mac's Wi-Fi (192.168.1.177, ch 52, 5 GHz/80 MHz) served by **this** AP or another radio? Determines whether the radios were alive while the wired side was dead in §1. | `arp -a` / AP client list | Q3 evidence |
| Q9 | Exact PoE source, wattage budget, and cable run length/termination for the AP. | physical | T1, Step 1 |
| Q10 | **Corrected 2026-10-12 (§10.4): only 3 SSIDs are enabled** — 2.4G `Syntropy WiFi` (open, 8 clients) + 2.4G `SYNTROPY CONNECT` (WPA2PSK, 1 client) + 5G `Syntropy WiFi` (open, 0 clients). Remaining question: does anything depend on `SYNTROPY CONNECT`, and is the empty 5G SSID wanted at all? | you | T6, Step 11 |
| Q11 | Should this AP be registered as a `nas` row in Syntropy (identifier `syn-<12 chars of router UUID>` is per-router; AP identity arrives via MAC/`Calling-Station-Id`)? | repo design | Step 5 |
| Q12 | Firmware: no OAP1200V2.0 English user-guide PDF was machine-reachable (only the V1.0 OAP1200 guide, used throughout). Menu paths must be confirmed against the live V2.0 UI before each write. | live UI | every T-row |

---

## 10. Live verification on the MikroTik — 2026-10-12

The AP was re-homed onto the MikroTik overnight (Mac on the OOB port, AP on `ether3`) and the site was inspected read-only over SSH from `192.168.88.50`. Router identity `syn-bbccb1b3ad5`, RouterOS `7.24.4 (stable)`, board `L009UiGS-2HaxD`.

### 10.1 Resolved from this pass

| Item | Result | Evidence |
| :--- | :--- | :--- |
| **Q1** (which subnet) | **Branch B confirmed.** Hotspot = `10.10.0.0/24`, gw/DNS `10.10.0.1`, `hs-pool 10.10.0.10-10.10.0.250` (241 total, 8 used), `lease-time=1h`, `authoritative=yes`. `192.168.1.0/24` is the **WAN/upstream**: `ether1` holds a dynamic `192.168.1.55/24` from `192.168.1.1`. | `/ip address print`, `/ip pool print`, `/ip dhcp-server network print` |
| **Q2** (is a MikroTik in the loop) | Yes, and the Mac's OOB port is `bridge-syntropy-mgmt` (`192.168.88.1`, pool `.10-.50`, DNS `192.168.88.1,1.1.1.1`, 1 h lease) — exactly what `rsc.go:806-819` emits. | `ipconfig getpacket en8`, `/ip dhcp-server lease print` |
| **T2/T3** (auto-switch to DHCP) | **Proven on real hardware.** The AP dropped its stale static `192.168.1.95` and took `10.10.0.84` from `hs-dhcp`: `status=bound`, `class-id="Linux 3.10.90 mips"`, `last-seen=11m31s`, `expires-after=48m29s`. | `/ip dhcp-server lease print detail` |
| **M1** (hotspot on the bridge) | `ether3` is a `RUNNING|SLAVE` member of `bridge-syntropy-hs` with comment `syntropy-hs-port`; `ether4/5/6` are `INACTIVE` (no cable). AP MAC learned on `ether3`. | `/interface bridge port print`, `/interface bridge host print` |
| **M7 / Step 5** (AP bypass) | **Done — via the repo's typed op, not by hand:** `/ip hotspot ip-binding` row `P B4:0F:3B:AE:0E:D0 all`, comment `syntropy-ap-f0c1860243094c15b27e12a3acd85c42`. Before it existed, the AP appeared in `/ip hotspot host` as an unauthenticated captured host and both ICMP and TCP/80 to it died; after it, `/ping 10.10.0.84` = `received=2` at ~0.6 ms and `/tool fetch http://10.10.0.84/` = `status: finished, code: 200`. This is direct confirmation of the §5.1 T7/M7 reasoning. | `/ip hotspot ip-binding print`, `/ip hotspot host print`, operator-run `/ping` + `/tool fetch` |
| **Q7** (CoA port) | **No mismatch on this router.** `/radius incoming` = `accept: yes, port: 3799`, matching `coaclient.go:20`. The doc-level default of 1700 was overridden by the bootstrap. | `/radius incoming print` |
| RADIUS liveness | Server `169.58.144.247:1812/1813`, `service=ppp,hotspot`, `timeout=3s`, comment `syntropy-radius`. Monitor: `requests=33 accepts=3 rejects=27 timeouts=3 bad-replies=0 last-request-rtt=210ms`. **Transport is healthy** — the rejects are MAC-auth denials for unprovisioned devices (`login-by=mac,cookie,http-pap,mac-cookie`, `mac-auth-mode=mac-as-username`), which is the designed posture, not an outage. WireGuard `wg-syntropy` is `RUNNING` with peer endpoint `syntropy.com.ng`. | `/radius print detail`, `/radius monitor`, `/interface wireguard print` |
| **§8 Block B** (leases answered by the MikroTik) | **Passing.** Customer phones hold `hs-dhcp` leases in `10.10.0.79-.86` (TECNO, Infinix, Honor, Redmi, Pixel hostnames). No client in `10.16.16.x` exists on the bridge. The AP's 21-address / 5-minute fallback pool is no longer feeding anyone. | `/ip dhcp-server lease print`, `/ip arp print` |
| **C** (10 Mbps link) | Corroborated: `en8` on a MikroTik port negotiates `100baseTX <full-duplex>`; on the AP/injector chain yesterday it was `10baseT/UTP`. Same Mac adapter. | `ifconfig en8` |

### 10.2 New finding — the AP still carries its discovery-state address *(superseded by §10.4: this is the configured `manageIp`, not a leftover alias)*

`/ip arp` shows **two addresses on one MAC**:

```text
7 DC 10.16.16.169  B4:0F:3B:AE:0E:D0  bridge-syntropy-hs  main  stale
8 DC 10.10.0.84    B4:0F:3B:AE:0E:D0  bridge-syntropy-hs  main  reachable
```

So the device is dual-homed on the hotspot bridge: the DHCP-assigned `10.10.0.84` plus the `10.16.16.169` discovery-state fallback. This is the strongest evidence yet that the fallback identity is never cleared once entered, and it keeps the AP's own DHCP service armed as a latent second server on the customer L2 — which is the §5.1 T4 / Q6 question. **Do not conclude the AP's DHCP server is off until `dhcpsCfgGet` is re-read on a reachable device.** Until then, treat the AP's fallback as an open risk, not a fixed item.

### 10.3 Operational notes for the next pass

- **RouterOS sshd does not support port forwarding.** `ssh -L`/`-W` open the channel but carry no data, so the Tenda API cannot be reached through the router as a jump host. `/ip proxy` is `enabled: no` (leave it off — an open proxy on the mgmt bridge is a worse problem than the one it solves).
- **RouterOS throttles repeated SSH logins.** Correct credentials were refused twice in bursts and accepted minutes later; `password` stays offered, so it is rate-limiting, not a lockout. Use one multiplexed session (`ssh -M -S /tmp/rosctl -fNT`) for a batch of commands instead of one connection per command.
- Method note (2026-10-12): the route workaround in the previous bullet **was used and works** — `sudo route -n add -net 10.10.0.0/24 192.168.88.1`, then `ping 10.10.0.84` = 3/3 @ avg 1.13 ms and `GET /` → `302 /login.html` → `200`. Delete it with `sudo route -n delete -net 10.10.0.0/24` when AP work ends.
- ~~Still open:~~ **T4/Q6** and **T10/Q4** are now closed by the Step 2 baseline in §10.4. Still open: **T6/Q10** (SSID consolidation), **T11** (time sync), **M12/Q5** (`arp=proxy-arp` on `bridge-syntropy-hs` — confirmed present in the live config, still a decision), and **Q13/Q14** added in §10.4.

### 10.4 Step 2 executed — read-only AP baseline, 2026-10-12 ≈10:49–10:57

Access: local management is **enabled** (`deployInfoGet.deployType = "local"`, `ucloudGet.ucloudEn = false`), so every read below is the device's own JSON RPC (`POST /goform/modules?<rand>`), not the cloud controller. Raw responses are on disk under `/tmp/tenda_watch/baseline/` (login secret redacted; no cookie jar kept on disk). Firmware `V2.0.0.11(11084)`, serial `EF642010549000930`, `sysStatus.runningTime = 5302 s` at 10:49 → boot ≈ **09:21**, `cpu 1%`, `ram 67%`.

| Item | Live value | Consequence |
| :--- | :--- | :--- |
| `dhcpsCfgGet` (full key list) | `enable:0, status:0, startIp:10.16.16.100, endIp:10.16.16.120, mask:255.255.255.0, gateway:10.16.16.169, preDns:10.16.16.169, altDns:"", leaseTime:"5", leasetime:"300", lanIp:10.10.0.84, lanMask:255.255.255.0` | 12 keys, two of which (`leaseTime`/`leasetime`, `gateway`/`lanIp`) are duplicates of each other's job. **§2 model E is wrong**: `enable:0` really does mean off once the uplink works. |
| `dhcpsClientList` | `[]` | The AP is leasing to **nobody**. **T4 needs no write** — it is already the desired end state, achieved by fixing the uplink, not by disabling anything. |
| `lanManageCfgGet` | `manageIp:10.16.16.169, manageMask:255.255.255.0` | §10.2's "discovery-state address never cleared" is **corrected**: `10.16.16.169` is the AP's *configured management IP*, a deliberate second identity, not a stale alias. Harmless while its DHCP server is stopped; it is the address the fallback path would advertise. |
| `sysUplinkCheckGet` | `enable:false, timeInterval:"10", hostIp1:"", hostIp2:""` | **Q4/T10 is a no-op** — Uplink Detection is already off, so Step 12 has nothing to disable. It also means the 2026-10-11 radio teardown was **not** this feature (guide §7.6). See **Q13**. |
| `sysTimeInfoGet` | `type:"local", timeInterval:"1800", timeZone:"38", time:"2026-10-12-10-56-53"` | **T11 confirmed open**: no NTP, manual time. The 2026 reading is *not* evidence of sync — `login.js` posts the browser clock in every `sysLogin` payload, so my login set it; after a reboot the RTC returns to `2011-05-01`. |
| `lanCfgGet` | `lanType:"static", lanIp:10.10.0.84/24, lanGw:10.10.0.1, preDns:10.10.0.1, altDns:0.0.0.0, lanMac:B4:0F:3B:AE:0E:D0, ethMode:"auto"` | **Q14**: `lanType` reports `static`, yet `sysLogGet` shows this unit behaving as a DHCP **client** (see below). Do not treat `lanType` as the IP Address Type toggle until reconciled. `ethMode: auto` supersedes the 10 Mbps observation in §10.1 C. |
| `sysLogGet` (43 entries) | boot 00:00:03 `2.4GHz WiFi up`, 00:00:05 `5GHz WiFi up`, `SNMP Stop`, `check network success`; **20 × `Broadcasting DHCP_DISCOVER`** from 00:00:10 to 00:19:38 with no OFFER; at 00:19:43 `DHCP_OFFER received from (10.10.0.1)` → `DHCP_ACK` → `Get Client IP Address (10.10.0.84)`; renews at 00:49:43 and 01:19:43 | Two facts. (1) **Block D gate already passes unprompted**: no `AP enter in discovery state`, no `DHCP Server Stop/Start`, no `wlan … down` since boot. (2) The AP ran **19.5 minutes with no DHCP answer** on its uplink before it got a lease at ≈09:40 — that is the same failure signature as 2026-10-11, and it is the DHCP-client path, not Uplink Detection. The 30-min renewals match T1 of the router's `lease-time=1h`. |
| `wifiSsidList` | 2.4G: idx0 `Syntropy WiFi` **en, security none** (`.D1`), idx1 `SYNTROPY CONNECT` **en, WPA2PSK** (`.D2`), idx2–7 `Tenda_AE0ED2-7` disabled. 5G: idx0 `Syntropy WiFi` en, none (`.D9`), idx1–7 disabled | **Q10 corrected**: not 12 enabled instances — **3 enabled SSIDs** (2 × 2.4G, 1 × 5G). T6 is a two-way choice, not a 12-way one. |
| `wifiClientList` | 2.4G idx0 = **8** (`10.10.0.55 .59 .63 .68 .74 .79 .85`, one `harmony` at `0.0.0.0`), 2.4G idx1 = **1** (`22:FA:FF:9C:87:F7 @ 10.10.0.75`, −61 dBm, 104 Mbit), 5G idx0 = **0** | All traffic is on 2.4G. RF is poor on several clients (−96/−97 dBm). Three associated clients have **no bound lease** in `/ip dhcp-server lease` (expired while still associated), and one client has no IP at all. |
| `wifiRadioStatus` | 2.4G `netMode bgn, channel 10, wifiRadioEn true` | Single-channel 2.4G plan unaffected. |
| `qvlanGet` | `qvlanEn:false, pvid:"1", manageVlan:"1"`, LAN0 `trunkFlag:1 vlanId:1`, LAN1 `vlanId:1`, every SSID `vlanId:1000` | §6 flat-untagged decision holds; the `1000` values are inert while `qvlanEn:false`. Enabling QVLAN reboots the AP (guide §5.9) — do not. |
| `apLoadBalanceGet`, `bandLoadBalanceGet`, `broadcastFilterGet`, `clientIdentifyGet`, `wifiMacFilterGet`, `wifiWmmGet` | all `enable/…: 0/false` except `wmmEn:true, wmmMode:"high"` | Nothing else is steering or filtering clients; anti-sharing stays on the RADIUS/`shared-users` side as designed. |
| `sysWebTimeoutGet` | `timeoutTime:"5"` | Explains the `web login time expired` log lines: UI sessions die after 5 minutes, so batch AP reads inside one session. |

**No writes were made in this pass.** The only side effect of reading is the AP's system clock, which every `sysLogin` sets from the caller's clock.

**New open questions.**
| ID | Question | Owner | Affects |
| :--- | :--- | :--- | :--- |
| Q13 | If Uplink Detection is off, what tore the radios/DHCP down on 2026-10-11? The 19.5-min DISCOVER storm at this boot did **not** trigger it — so the trigger is somewhere else in the discovery path. | investigation | §2 model C, T10 |
| Q14 | `lanCfgGet lanType:"static"` vs the device's DHCP-client behaviour in `sysLogGet` — which field is the "IP Address Type" the guide §4.1 describes, and what does `lanManageCfgSet` write? | live device | T1–T3, any LAN write |

## 11. Applied changes — 2026-10-12

Only **one** write has been made to the AP. Everything else the L2-bridge target asks for was already true, so the remaining rows are recorded as verified no-ops.

### 11.1 T11 — time base (written)

Payload proven from the device's own form code: `/js/tool/system_time.js` builds `sysTimeInfoSet` from exactly four components — `time`, `timeInterval`, `type`, `timeZone` — and `sysTimeInfoGet` returns the same four, so no unexposed key can be zeroed. Option values come from the same file: `type: {net: "Sync with Internet Time", local: "Manual"}` (UI default is `net`), and the timezone table (extended at line 173) maps **8 → "(GMT+01:00) West Central Africa"**, i.e. WAT; `1800/3600/…` are the sync-interval seconds.

```text
before  {"time":"2026-10-12-10-56-53","timeInterval":"1800","type":"local","timeZone":"38"}
write   {"sysTimeInfoSet":{"time":"2026-10-12-11-16-10","timeInterval":"3600","type":"net","timeZone":"8"}}  -> {"sysTimeInfoSet":"ok"}
after   {"time":"2026-10-12-11-16-14","timeInterval":"3600","type":"net","timeZone":"8"}
```

`timeZone:38` was **GMT+08:00 Beijing** — a factory value, wrong for the site. Two consequences of that, both now fixed: log timestamps were unusable, and the `Date:` RTC-epoch reading in §10.4 was the only reason the AP ever looked correct (every `sysLogin` posts the caller's clock). Note the intermediate state when changing timezone: the Set **rebases** the stored time (`11:15` under GMT+8 became `04:15` under GMT+1), so a timezone change must be followed by a corrective `time` value in the same session — done at 11:16:10.

`blast radius: none` — verified after the write: `sysStatus.runningTime` 6861 s → 7015 s continuous (no reboot), 2.4G client list still populated, `hs-pool` 241 addresses / 30 bound.

### 11.2 Verified no-ops (target already met — nothing written)

| Target | Live proof | Action |
| :--- | :--- | :--- |
| AP is a pure bridge: no routing/NAT/WAN role | `wanCfgGet` = all empty (`wanType`, static IPs, PPPoE fields) | none possible |
| Lease authority on the MikroTik | `dhcpsCfgGet enable:0, status:0`, `dhcpsClientList []`; AP itself on `hs-dhcp` at `10.10.0.84` | Step 8 cancelled (§10.4) |
| Radios must never be torn down by link checks | `sysUplinkCheckGet enable:false, hostIp1:"", hostIp2:""` | Step 12 is a no-op |
| Flat untagged on the customer bridge | `qvlanGet qvlanEn:false, pvid:"1"`, LAN0 `trunkFlag:1`, all SSID `vlanId:1000` inert | leave QVLAN off (guide §5.9 reboots the AP) |
| No steering / filtering surprises | `apLoadBalanceGet enable:0`, `bandLoadBalanceGet enable:0`, `broadcastFilterGet` both false, `clientIdentifyGet clientEn:false`, `wifiMacFilterGet filterEnable:false`, `wifiScheduledGet` all `enable:false`, `wifiWmmGet wmmEn:true/high` | as designed |
| Not cloud-managed, no remote tunnel | `deployInfoGet deployType:"local"`, `ucloudGet ucloudEn:false`, `remoteWebGet remoteWebEn:"false"` | local `goform` is the correct tool |
| No hidden scheduled reboot (a candidate for the 2026-10-11 "keeps restarting") | `sysScheduleRebootGet rebootEn:false` (`rebootType:interval, intervalTime:"1440"` are the unapplied defaults) | **removes daily-reboot as a cause → Q13 stands** |
| Management reachability | `/ip hotspot ip-binding` bypass row for `B4:0F:3B:AE:0E:D0`; `sysWebTimeoutGet timeoutTime:"5"` | keep the bypass row |

Reachability of the AP's own uplink, needed for `type:"net"` to mean anything: the device's diagnose ping returned `{"pingIp":"8.8.8.8","time":"21.298"}` — L3 egress through the MikroTik works.

### 11.3 Not applied — needs a decision with client impact

| ID | Change | Blast radius | Gate |
| :--- | :--- | :--- | :--- |
| T6 | Disable 2.4G `SYNTROPY CONNECT` (WPA2PSK, 1 client) and/or the empty 5G `Syntropy WiFi` | that one station drops (it is currently the only device holding a RADIUS session); radios restart on SSID change → **all ~9 associated clients re-associate** | your go-ahead + a quiet hour |
| M-new | Move AP management off the customer L2 (`10.16.16.169` and `10.10.0.84` are both reachable from the open SSID, HTTP with the password as the session cookie; the AP's unused LAN1 port is on the same untagged network) | QVLAN/VLAN work **reboots the AP** (guide §5.9) → all clients drop; also needs a router-side VLAN + management path | your go-ahead |
| AAA | `login failed: invalid username or password` for real customer MACs (`62:4B:E7:1B:C7:E1` 11:14:27, `A6:2B:F0:36:BC:AD` 11:16:34), and `e_13c2f2bbae1243b8ad4f93adef27ba48` logged out at 11:13:46 on session timeout | customers associate, get an IP, and still have no internet — this is the actual revenue-losing symptom, and it is **not** an AP fault | separate investigation |

### 11.4 Post-upgrade re-verification — 2026-10-12 11:47

The AP was **re-flashed to `V2.0.0.14(11379)`** (from `V2.0.0.11(11084)`) and rebooted at **11:37:14** by the operator, and it re-leased **`10.10.0.43`** (old `.84` ARP entry is `stale`; the new firmware also sends hostname `OAP1200V2.0-ae0ed0`, which is why the lease now has one). Re-read every §11.1/§11.2 item at the new address — all persisted: `sysTimeInfoGet {type:net, timeZone:8, timeInterval:3600}`, `dhcpsCfgGet enable:0 status:0` (`lanIp` followed the new lease), `sysUplinkCheckGet enable:false`, `deployInfoGet deployType:local`, SSIDs unchanged in substance (2.4G `Syntropy WiFi` open + `Syntropy Connect` WPA2PSK — label case normalised from `SYNTROPY CONNECT`), and the router's `/ip hotspot ip-binding` bypass row still matches by MAC.

Two conclusions from the boot log:

```text
2026-10-12 11:37:24 System    | Sync time success!          <- NTP works unaided, 10 s after boot
2026-10-12 11:37:34 LAN DHCP  | Broadcasting DHCP_DISCOVER
2026-10-12 11:37:39 LAN DHCP  | DHCP_ACK received from (10.10.0.1)
2026-10-12 11:37:39 LAN DHCP  | Get Client Address (10.10.0.43)
```

* **T11 is proven, not assumed** — the clock was correct in the operator's 11:41 screenshot, before any login could have set it.
* The MikroTik now answers the AP's DISCOVER in **5 s**, versus the 19.5-minute DISCOVER storm at this morning's boot (§10.4). Same device, same port family — so this morning's starvation was the pre-rewiring path.
* **Q14 resolved:** `lanCfgGet` now reports `lanType:"dhcp"` (it said `"static"` on `.11` while the device behaved as a client). The field is coherent post-upgrade, so the AP is verifiably a DHCP client of `hs-dhcp`.

**"Bridging state: Unbridged" is the target state, not a fault.** It is `sysStatus.bridgeStatus:false`, rendered beside `sysStatus.mode:"ap"` as "Working mode: AP"; `Bridge SSID: N/A` is the same fact. The field describes **WDS / wireless-bridge uplink** — the AP wirelessly repeating another AP — which a cable-fed L2 access point must never use. Watch instead for `ram` (88% at 11:47 vs 67–73% this morning) and for any future `bridgeStatus:true`.

## 12. Router access via the Syntropy management plane — 2026-10-12 11:11–11:15

The local OOB path (`ssh admin@192.168.88.1`) was treated as unavailable, on the operator's instruction plus a `Permission denied (publickey,password)` result. **§12.4 shows both causes were wrong** — ssh is open and the refusal was my own `BatchMode=yes`. The plane is still the preferred route; it simply cannot perform the router reads in §13.

**What is *not* affected:** the OOB gateway still forwards. From the Mac, `ping -c 2 10.10.0.43` through the §10.3 host route returns 2/2 at ~1.2 ms with `gateway: 192.168.88.1`, so AP local-UI access is unchanged. Management was disabled; routing was not.

**Path taken:** `POST https://api.syntropy.com.ng/v1/auth/login` → Bearer JWT (kept in a shell variable for the session, never written to a file or committed) → member-scoped fleet routes → API → hub-agent → RouterOS binary API on the router's WireGuard peer address.

| Item | Evidence |
| --- | --- |
| Router identity | `id bbccb1b3-ad51-463b-a6bc-3fec691eb21b`, `name MAIN ROUTER`, `nas_identifier syn-bbccb1b3ad5`, `org_id 506a3ec4…` ("Platform"), `portal_slug main-router`, `enforcement_mode radius` |
| **Tunnel is the transport, not SSH** | `status: online`, `wg_allowed_ip: 10.0.0.2/32`, `last_handshake_at` advancing during the pass (11:06:50 → 11:09:01 → 11:11:13Z) |
| Live router data | `GET …/interfaces` → `"source": "live"`, every row `"source": "routeros_api"` — this is a query answered through the tunnel, not a cached snapshot |
| Telemetry | `GET …/status` → `os_version 7.24.4`, `board_name L009UiGS-2HaxD`, cpu 5 %, mem 37.7 %, disk 27.9 %, uptime 9415 s, `provision_stage enrolled`, `live: true stale: false` |
| Interface state | `ether1-.4` running, `ether5-.8` + `sfp1` down, `bridge-syntropy-hs` / `bridge-syntropy-mgmt` / `lo` / `wg-syntropy` running, **`wifi1` running=false**, `wan_interface: ether1` |
| Tenda AP is registered | `GET …/access-points` → `Tenda AP`, `B4:0F:3B:AE:0E:D0`, `applied: true`, `applied_at 2026-10-12T09:08:56Z` (the hotspot ip-binding bypass), alongside `AP361` and `AP263` |
| AAA corroboration of §11.3 | `GET /v1/devices` → `[]` and `GET /v1/sessions` → `items: []`, while ~9 clients are associated on the L2. `sessions.ListActive(orgID)` reads the platform's entitlement-session table, so zero means **no client has an accepted AAA session** — the MAC-auth denial problem is an AAA-provisioning fault, restated in plane terms. |

### 12.1 What the plane can and cannot do (from source, not guess)

`services/hub-agent/internal/ros/exec.go:50` is a **deny-by-default menu allow-list**; `/user`, `/file`, `/system/script` and `/tool` are absent by design, and there is **no arbitrary script execution** (`services/api/internal/fleet/rosops.go:9`). Limits: 200 ops, 256 KiB body, 8 s per op.

* **Reachable for our open items:** `/ip/hotspot/ip-binding`, `/ip/hotspot/profile`, `/ip/hotspot/user-profile`, `/ip/pool`, `/ip/address`, `/ip/dhcp-server*`, `/interface/bridge` (so an `arp=proxy-arp` change — **M12/Q5** — is expressible), `/radius/incoming`, `/system/logging`, `/ip/service`.
* **Not reachable:** reading `/log` (so the MAC-auth denials still need RADIUS-side or DB evidence, not router logs), and **`/ip/dhcp-server/lease` is not in the list — the optional DHCP reservation for `B4:0F:3B:AE:0E:D0` cannot be applied through the plane.**
* `POST …/network-config` does **not** take raw ops. It takes a fixed intent schema (`services/api/internal/fleet/network_config.go:10`) and regenerates the whole Phase-B op batch from it.

### 12.2 Do not retry the failed apply

`GET …/routers/{id}` returns `setup_state: apply_failed` with `can_configure_network: true`, so the UI will offer a retry. **The failure is stale (stage timestamp 2026-10-08) and the retry is not safe.** The stored desired config is:

```json
{"wifi":{"ssid":"Syntropy WiFi","enabled":true,"interface":"wlan1"},
 "hotspot":{"gateway_cidr":"10.10.0.1/24","pool_ranges":"10.10.0.10-10.10.0.250","lease_time":"1h","anti_sharing":true},
 "bridge":{"name":"bridge-syntropy-hs","ports":[]},"services":{"hotspot":true,"pppoe":false},"wan_interface":"ether1"}
```

and the original apply's only real errors were `ports: "No bridge ports selected"` and `push_op_4 (/ip/address add): no such item (4)` — the device is, per §10.1, already configured. Re-applying matters because `network_config.go:240-280` builds **optional** wifi ops that `set /interface/wifi name=wlan1 configuration=syntropy-guest-cfg disabled=no` after creating `syntropy-guest-open` with `authentication-types: ""`. On this board the interface is `wifi1`, not `wlan1`, so the name-matched op should trap into a note — but if the match ever resolves, the retry enables the router radio and broadcasts an **open** `Syntropy WiFi` SSID on the customer L2. Treat the red `apply_failed` badge as documentation, not a to-do.

### 12.3 Plane display bug found while reading

`GET /v1/routers` reports `anti_sharing: false`; `GET /v1/routers/{id}` reports `true` for the same router. Cause: `ListRouters` (`service.go:1419-1423`) does not select `desired_network_config`, so `Router.AntiSharing` keeps its zero value, while `GetRouter` derives it at `service.go:1473` via `AntiSharingEnabled(r.DesiredNetworkConfig)`. **The detail endpoint is correct** (the apply report line `single_device: "Tethering/hotspot-share block + shared-users=1", ok: true` confirms enforcement on the device); the list endpoint always renders `false`. Worth fixing in the API, not the device.

### 12.4 Local read path is still open (correction to §12)

`nc` against `192.168.88.1` shows **22, 8728 (RouterOS API) and 8291 (Winbox) all accepting connections**; the earlier `Permission denied` was my own `BatchMode=yes` suppressing password auth, not a disabled service. Only 80/443/23/161/2000 are closed. So Web Fig and telnet/SNMP really are off, but **ssh + api + winbox remain reachable on the management bridge** — worth deciding whether the hardening pack should have closed those. The §12.4 reads below were taken through the still-live ControlMaster (no new login), because the management plane cannot perform them (§12.1).

## 13. Huawei AP audit — bridged as required? — 2026-10-12 ≈11:25

**Required state** (`services/api/migrations/000044_router_access_points.up.sql`, `services/api/internal/fleet/access_points.go:38-51`): a bridged AP must (a) sit on the hotspot bridge as an L2 device fed by the MikroTik, and (b) carry `/ip hotspot ip-binding type=bypassed` with `comment=syntropy-ap-<apId>` so **the AP's own MAC** escapes the portal while its clients stay captive.

### 13.1 Found: exactly two Huawei APs, both on ether4

| | AP361 | AP263 |
| --- | --- | --- |
| MAC | `A0:44:5C:F2:9A:70` | `3C:FF:D8:68:75:00` |
| Vendor (OUI) | HUAWEI TECHNOLOGIES CO.,LTD | HUAWEI TECHNOLOGIES CO.,LTD |
| Plane registration | `c81ef2e2-…`, created 2026-10-07, **`applied: true`, `applied_at 10:10:44Z`** | `64f6ca37-…`, created 2026-10-07, **`applied: true`, `applied_at 10:12:09Z`** |
| Live address | `10.10.0.25` from **`hs-dhcp`** (lease row 29, no hostname) | `10.10.0.22` from **`hs-dhcp`** (lease row 32, no hostname) |
| ARP | `DC 10.10.0.25 … reachable` | `DC 10.10.0.22 … delay` |
| Bridge learning | `/interface bridge host` → `D E A0:44:5C:F2:9A:70 ether4` | `D E 3C:FF:D8:68:75:00 ether4` |
| Hotspot host state | **flag `H` (DHCP)** — captive, idletimeout 5m | **flag `H` (DHCP)** — captive, idletimeout 5m |

`ether4` is a member of `bridge-syntropy-hs` (`bridge-syntropy-mgmt` carries only `ether2`), so both APs and their clients are on the customer bridge. The Tenda is the same shape on `ether3`: `B4:0F:3B:AE:0E:D0` → `10.10.0.43` → hotspot host flag **`P` BYPASSED** with `;;; syntropy-ap-f0c1860243094c15b27e12a3acd85c42`.

### 13.2 Verdict: L2/DHCP half **passes**, bypass half **fails**

* **Pass — bridged, not routed.** Both APs are DHCP *clients* of `hs-dhcp` in `hs-pool`, learned on the hotspot bridge, and no client behind them holds a non-`10.10.0.0/24` lease. The only foreign-subnet ARP on `bridge-syntropy-hs` is **stale** history from the pre-rewiring network, and it is instructive: `/ip arp print where interface=bridge-syntropy-hs | grep -v 10.10.0.` showed `192.168.1.137 → A0:44:5C:F2:9A:70`, plus `192.168.1.22/.174/.179/.185/.191/.215/.227/.230` for the same client MACs that now hold `10.10.0.x`. **§13.4 supersedes the reading here:** `192.168.1.0/24` is the router's *WAN* subnet (`ether1` = `192.168.1.55/24`), so those rows are pre-rewiring history on the customer bridge, not evidence of a foreign DHCP server still running. What they do prove is that these MACs previously took addresses from a different authority and have fully migrated.
* **Fail — no bypass row.** `/ip hotspot ip-binding print` returns **exactly one row** (the Tenda). Neither Huawei MAC is present, so the plane's `applied: true` for AP361/AP263 is a **false positive** — `applied_at` is written from the push outcome (`access_points.go:139-144`), and something has since removed or never landed those rows on the device. No code path in `fleet` rewrites `ip-binding` during a `network-config` apply (only `AccessPointBypassOps`/`ClearOps` touch that menu), so this is device-side drift or a lost push, not a re-apply wipe. **Open question HU-1: what removed them.**
* **Consequence, observed not assumed.** `/ip firewall connection` shows AP361's entire outbound footprint as two entries — a `DHCP_REQUEST`-shaped `udp 10.10.0.25:68 → 255.255.255.255:67` and one DNS query `udp 10.10.0.25:56196 → 192.168.1.1:53` that the hotspot destination-NATs (`reply-src-address=10.10.0.1`, flags `SCd`). Two faults in one line: the AP still points at a **dead nameserver from its previous network**, and the portal is answering it with the captive address instead. AP263 has **no connection entries at all**. There are **zero** UDP 5246/5247 flows anywhere, so neither unit is a FIT AP hunting an AC — they are standalone APs whose only real internet need is the bypass the migration was written to provide. **(Corrected by §13.4: they are eKit *cloud*-managed, so the need is real and the missing protocol was TCP-to-cloud, not CAPWAP.)**
* **Management surface closed from here.** `10.10.0.25` and `10.10.0.22` refuse 22/80/443/8080/8443, while the control `10.10.0.43:80` answers — so the path through the router works and the APs simply expose no reachable UI on those ports. That blocks any AP-side read (radio mode, SSID, own-DHCP state) from this Mac; §13.2's pass verdict therefore rests on router-side evidence, which is the side that matters for bridging.

### 13.3 Remediation — not applied, awaiting approval

One write per AP, through the plane as the user directed:

```text
POST /v1/routers/bbccb1b3-ad51-463b-a6bc-3fec691eb21b/access-points/c81ef2e2-444f-48b1-bc14-9f76d55ade03/bypass   (AP361)
POST /v1/routers/bbccb1b3-ad51-463b-a6bc-3fec691eb21b/access-points/64f6ca37-aef6-4c2f-9595-03dc1cb88b78/bypass   (AP263)
```

`RetryAccessPointBypass` re-pushes `AccessPointBypassOps` = remove-by-comment, remove-by-MAC, `add type=bypassed comment=syntropy-ap-<id>` — idempotent, and it re-stamps `applied_at` only if the router reports the ops applied, which also re-tests the plane's honesty claim.

**Blast radius:** adds a bypass for two management MACs. Client phones on those SSIDs stay captive (the binding matches the AP's own MAC only). AP-side effect is the intended one: DNS/ACW/NTP stops being intercepted. Nothing restarts a radio, nothing touches leases, pools, or the bridge. No client should drop. **Residual risk to state plainly:** it opens unrestricted portal bypass for two MACs that are currently captive — if either MAC were ever cloned by a client device it would inherit free access, which is the accepted trade-off of this design (the same trade-off already runs for the Tenda).

Second, smaller fix to propose with it: correct AP361's stale `192.168.1.1` nameserver to the lease-provided `10.10.0.1` once the AP is reachable — needs AP-side access we do not currently have (§13.2). **(Closed by §14: the AP now sends its DNS to `10.10.0.1`; there is nothing left to correct.)**

### 13.4 Huawei eKit cloud evidence + AP361 fixed itself — 2026-10-12 11:33–11:46

The operator supplied the **Huawei eKit** app panel for the second unit, which identifies it and its management style precisely:

| Field | Value | Read |
| --- | --- | --- |
| Model / Vendor | **AP263 / HUAWEI** | matches the plane's `AP263` record and the `3C:FF:D8` OUI (§13.1) — the naming is consistent across both systems |
| MAC Address | `3C-FF-D8-68-75-00` | same device as §13.1, no ambiguity |
| SN | `21500849814EPA0004…` | first serial seen for this fleet |
| Software / Patch | `V200R024C00SPC100` / `V200R024C00SPH180` | AP263 ships on AP V200R024C00 + SPH180 patch |
| Registration time | 2026-10-03 18:39:52 | joined the eKit cloud **before** the MikroTik rewiring (10-11/10-12) |
| Online time | 2026-10-12 09:24:25 | came up this morning |
| **Offline time** | **2026-10-12 12:03:22** (router clock 12:45:56 +01:00) | **lost its cloud tunnel ~42 min before this read** — the §13.2 captive-state consequence, observed from the vendor side |
| Management IP | `192.168.1.137` | **stale**, see below |
| CPU / Memory | 3 % / 63 % | healthy |

**These are eKit cloud-managed APs, not CAPWAP FIT APs.** That closes the §13.2 question with a positive identification: the control channel is a TCP session to the eKit cloud, and after AP361's bypass landed the router shows exactly that — `tcp 10.10.0.25:10247 → 190.92.198.197:10020`, `tcp-state=syn-recv`. The absence of UDP 5246/5247 was never "standalone with no needs"; it was the wrong protocol to look for. **A missing bypass therefore does not merely inconvenience the AP — it drops it from the operator's eKit estate**, which is how the fault surfaced here.

**`192.168.1.137` is a registration-era address, not the AP's current one.** `/ip address print` shows the router's **WAN is `ether1` = `192.168.1.55/24` (DHCP), default route via `192.168.1.1`** — so `192.168.1.0/24` is the *uplink* subnet. The router's live ARP puts `3C:FF:D8:68:75:00` at **`10.10.0.22 reachable`**, and the `192.168.1.137` row it also holds belongs to **AP361's** MAC (`A0:44:5C:F2:9A:70`) and is flagged `stale`. Two consequences: (a) the eKit panel's management-IP field is showing a pre-rewiring value and must not be used to address these APs; (b) the APs still carry a **static nameserver of `192.168.1.1`** from the old network — which now silently *works* for a bypassed AP only because `192.168.1.1` is a live host on the WAN, and gets destination-NATed to the portal for a captive one.

**AP361's bypass arrived between two reads.** `/ip hotspot ip-binding` now has a second row — `mac-address=A0:44:5C:F2:9A:70 server=all type=bypassed`, comment `syntropy-ap-d09fae1caadd4907ba38b468c2ba36e6` — and `/ip hotspot host` flipped that MAC from `H` to **`P`**. The plane explains it: the Oct-7 record `c81ef2e2-…` is **gone**, replaced at **11:33:19Z** by `d09fae1c-aadd-4907-ba38-b468c2ba36e6` with `applied_at 11:33:20.6Z` — i.e. the operator deleted and re-added AP361 in the app, and the push landed in **1.1 s**. HU-1 is still open (the old row's absence was never explained), but the remediation path is now proven on the device rather than inferred from code.

**Remaining gap is AP263 alone.** Its record `64f6ca37-aef6-4c2f-9595-03dc1cb88b78` still carries `applied: true` from **2026-10-07T10:12:09Z** with **no** matching `ip-binding` row, and its hotspot host flag is still **`H`**. This is the §13.3 write, now with a same-MAC precedent that worked:

```text
POST /v1/routers/bbccb1b3-ad51-463b-a6bc-3fec691eb21b/access-points/64f6ca37-aef6-4c2f-9595-03dc1cb88b78/bypass
```

Alternatively — and this is what fixed AP361 — **delete and re-add `AP263` in the app**. The retry route is preferable only in that it preserves the record's history; note it does *not* repair the false `applied` flag, because `RetryAccessPointBypass` writes `applied_at` from the push outcome exactly like the first push.

## 14. AP361 in FAT mode — device-side bridging verification — 2026-10-12 ≈14:35–15:05

Read-only. **No AP-side write was made, and no credential is recorded anywhere in this doc or in memory.**

### 14.1 How the FAT-mode web platform was read (reproducible, and two traps worth knowing)

The device at `https://10.10.0.25/` answers `Server: WLAN`, certificate CN `21500868714EQ7002187.huawei.com` (that is AP361's serial), login page `/view/login.html`. Its nav tree contains *Leader AP Configuration*, *Single AP Configuration Guide*-style pages and `FitAPAccountManage` — the **Fat AP / Cloud AP web platform** (`V200R025C10` asset set), not the eKit cloud panel.

* **Login** (`/service/login.js` → `sendRequest` → `WEB_SubmitRequest(…, "login", …)`): `POST /login.cgi`, body `UserName=admin&Password=<pw>&LanguageType=0`, header `content-type: application/x-www-form-urlencoded; text/xml; charset=utf-8`. Password goes in **plaintext, built by raw string concatenation — nothing is hashed**. Success body is `0` (the `resetFlag` parsed by `successCallback`) plus `Set-Cookie: SessionID=<32 chars>`.
* **Trap 1 — encoding.** `curl --data-urlencode` sends `Password=Ummin%40…`; the AP does not decode it and answers **`ErrorMsg=1008`**, which `getErrorMsg` renders as the generic *"user name or password is incorrect / no right to log in / wrong-password count reached the limit, user locked"*. A mis-encoded password is indistinguishable from a wrong one, and the same message covers lockout — so the first `1008` was not evidence about the credential. Byte-exact body → `0`. (For reference, Huawei's own default for a **Fat AP** is user `admin` / password `admin@huawei.com`; **a cloud AP has no default** and is set at first login — EDOC1100457374 "Logging In to the Web Platform".)
* **Trap 2 — reads.** `POST /config.cgi` with header `Token: <tTag>` (`var tTag = "…"` embedded in `/view/main/default.html`, `var htmlID = 1000`) and the body `packageNetConfMsg(…, MIB_GET_FLAG)` builds verbatim: `htmlID=1000&MessageID=<n>&TimeoutFlag=false<rpc message-id="<n>" xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">` + LF + `<get><filter type="subtree"><featurename istop="true" type="mib">…</featurename></filter></get></rpc>]]>]]>`. Responses come back **gzip-encoded even when the request sends no `Accept-Encoding`**, and the **session dies in roughly 2–4 minutes**, after which `config.cgi` replies `400 Bad Request` — which reads like a malformed request but is stale auth. Working method: run the device's own `/util/ajax.js` inside Node behind a fake `XMLHttpRequest` (so the AP builds its own bytes) with login → token → query in one shot, and `gunzip` the reply.

### 14.2 Verdict: FAT AP, and genuinely L2-bridged — MikroTik is the DHCP and portal authority

Device side (`hwIfIpEntry`, `hwL2IfEntry`, `hwL2VlanMIBEntry`, `hwSsidProfileEntry`, `ifXEntry`):

| ifIndex | Interface | Address | `hwIfIpMethod` | Reading |
| --- | --- | --- | --- | --- |
| 7 | **Vlanif1** | `10.10.0.25/255.255.255.0` | **2** (dynamic) | The AP's own address is **the MikroTik `hs-dhcp` lease** (router lease row 29, flag `D`, no hostname). In routing mode the AP would hold a WAN-side `192.168.1.x`; it does not. |
| 8 | Vlanif100 | `169.254.2.1/24` | 1 (static) | Factory wireless-management interface (Huawei doc: wireless = `169.254.2.1`). |
| 4 | Ethernet0/0/47 | `169.254.3.1/24` | 1 (static) | Factory wired-management interface (doc default `169.254.1.1`; this build uses `.3.1`). |
| 9 | **LoopBack1023** | `192.168.254.254/255.255.255.**255**` | 1 | Internal /32 for the on-device services. **Not** a routed LAN gateway — a routing-mode LAN would be a `/24` here and its clients would hold `192.168.254.x` leases. None do. |

| L2 evidence | Value | Why it settles bridging |
| --- | --- | --- |
| `hwL2VlanMIBEntry` | **one VLAN only**: index `1`, `hwL2VlanIfIndex=7` (Vlanif1), `hwL2VlanType=2`, `hwL2VlanMacLearn=1`, aging 300 | There is no separate user VLAN, so SSID traffic and the uplink share one broadcast domain. |
| `hwL2IfEntry` | `GigabitEthernet0/0/0` ifIndex 3, **`hwL2IfPVID=1`**, `hwL2IfMacAddressLearn=1`; `Wlan-Radio0/0/0` ifIndex 5, `hwL2IfPVID=0` | Uplink port is untagged in VLAN 1 — exactly the "transparent at Layer 2" shape the doc describes. |
| `hwSsidProfileEntry` | one profile: name `default`, `hwSsidText=**HUAWEI-WLAN**`, `hwSsidHide=1`, `hwSsidMaxStaNum=64`, `hwSsidAssocTimeout=5` | The FAT conversion left the **factory SSID** broadcasting. Feeds decision T6 (SSID consolidation) — the printed-card SSID is not what phones see on this AP. |

Router side, same window (all read-only, over the OOB bridge ControlMaster):

```text
/ip hotspot ip-binding   → 1 P A0:44:5C:F2:9A:70 all   ;;; syntropy-ap-d09fae1caadd4907ba38b468c2ba36e6
/interface bridge host   → ether4 learns A0:44:5C:F2:9A:70 (AP) + 4E:8D:9D:8F:CF:08 + 6A:79:97:9F:C7:8D (client MACs)
/ip hotspot host         → 21 H 4E:8D:9D:8F:CF:08 10.10.0.20 hs-syntropy   |   22 H 6A:79:97:9F:C7:8D 10.10.0.29
/ip dhcp-server lease    → 24 D 10.10.0.29 6A:79:97:9F:C7:8D Infinix-SMART-7-HD hs-dhcp bound
                            33 D 10.10.0.20 4E:8D:9D:8F:CF:08 hs-dhcp bound   (+ 29 D 10.10.0.25 = the AP)
/ip firewall connection  → udp 10.10.0.29:4503 → 10.10.0.1:53  reply-src=10.10.0.1   (client IP as source: no NAT)
```

**Conclusion.** The clients behind AP361 keep their **own MACs** across the AP (learned on `ether4`), take **`hs-pool` leases from `hs-dhcp`**, appear as **individual hotspot hosts with flag `H`** (so the MikroTik portal governs each of them), and their packets reach the router with **their own source address** — no NAT, no AP-side DHCP, no second subnet. Combined with §13.2, the L2-bridge requirement is now verified from **both** ends of the link.

### 14.3 What this closes and what it opens

* **Closes §13.3's leftover item.** AP361 no longer queries the dead `192.168.1.1`; its DNS flow is `udp 10.10.0.25:61079 → 10.10.0.1:53`. Nothing to correct on the AP.
* **Open HU-2.** `tcp 10.10.0.25:57095 → 190.92.198.197:10032 established`, `timeout=23h21m`. The port and endpoint are the eKit cloud, but a 23-hour remaining timeout means the entry predates the FAT conversion (RouterOS keeps established flows up to 3 days). Whether a cloud agent is still running on AP361 is **not resolved from these reads** — the mode pages we reached are Fat-AP pages, so the likely answer is "no, this is a stale conn", but that is inference. Confirm by re-sampling the connection after its timeout expires, or from the eKit app.
* **Open HU-3 (clock).** `hwSysLocalClock` = `2026-10-12 14:57:05` while true UTC was 14:06 and site local (`Africa/Lagos`, the router agrees) 15:06. So the AP is neither UTC nor GMT+1: **≈9½ min behind site time**, and the AP is running its own NTP toward `102.205.44.16` (`udp 10.10.0.25:123 → 102.205.44.16:123`). Same class of defect as the Tenda item fixed in §11.1; matters only for log correlation.
* **Not read on the device.** `hwVapProfileEntry` (VAP → `hwVapServiceVlan`, and `hwVapOptinon82InsertSwitch`) — the leaf names exist in the SSID page's JS (`ap_ssid.js`) but the containing table's OID was not found, so the per-VAP VLAN binding is inferred from the VLAN table (only VLAN 1 exists, and it is the uplink's PVID). The two "truly bridged" failure modes — AP-side NAT and AP-side DHCP — are excluded directly, not inferred.
* **Available for the pending decisions:** the AP has per-profile knobs `hwAPTrafficProfileOptimizeProxyARP` and `…OptimizeSuppressionMc/Uc/Bc`, i.e. Huawei's multicast-suppression caution (from the same doc family) and the `arp=proxy-arp` question (M12/Q5) both have a device-side lever if we ever bind a traffic profile.
* **Blast radius of the reads:** zero writes, one extra HTTPS session on the AP (`Maximum users allowed: 5`). One credential-attempt failure occurred, caused by my encoding bug rather than a wrong password; the AP's own error text documents lockout after repeated wrong passwords, so **future scripted access should reuse a login it already holds rather than re-authenticate**.
* **Consequence of §13.3's bypass, now demonstrated:** because AP361 is bypassed, its admin UI is reachable from the customer L2 — which is what made this verification possible and is exactly the exposure item **M-new** (move AP management off the customer bridge) is about.

## 15. Sources

**Tenda (primary):**
- OAP1200 *802.11AC Indoor/Outdoor Wi-Fi Access Point User Guide*, doc version V1.0, 2023-11-15, 121 pp. — §2.1.2 p.12–13 (AP mode), §4.1 p.23–25 (LAN setup: IP Address Type, Static vs DHCP, Ethernet Mode), §4.2 p.26–28 (DHCP server: default disabled, pool 192.168.0.100/.200, lease recommendation 1 day, non-overlap warning), §5.9 p.77–81 (QVLAN, reboot on apply), §6.1 p.82–84 (Deployment mode Local/Cloud), §6.2 p.85–86 (Traffic control), §7.1 p.98–99 (Date & Time: Sync with Internet Time / Manual, default Manual), §7.2 p.100–106 (reboot, reset, backup/restore), §7.6 p.116–117 (Uplink detection: "the AP stops its wireless service"), §A.1 p.118 (factory defaults). PDF: https://www.tenda.cz/sites/Upload/OAP1200/OAP1200_UG.pdf
- Tenda OAP1200V2.0 material index (PDF not machine-reachable from the viewer page): https://www.tendacn.com/us/material/show/105076
- Tenda OAP1200 product help: https://www.tendacn.com/dk/product/help/OAP1200
- Tenda AC1200 Wave2 ceiling AP user guide (cross-check for the same UI family): https://static.tenda.com.cn/other/qrcoder/UserFiles/file/20230303/20230303150633_3530.pdf

**MikroTik (primary, RouterOS documentation):**
- HotSpot – Captive portal (hotspot on the bridge interface, profile `login-by`/`use-radius`/`dns-name`/`hotspot-address`/`html-directory`, walled garden, `ip-binding type=bypassed`): https://help.mikrotik.com/docs/spaces/ROS/pages/56459266/HotSpot+-+Captive+portal
- DHCP (`/ip pool`, `/ip dhcp-server` incl. `lease-time`, `authoritative`, `disabled`, `/ip dhcp-server network`, empty-bridge limitation, short-lease write-amplification warning): https://help.mikrotik.com/docs/spaces/ROS/pages/24805500/DHCP
- ARP (interface `arp=` modes: `disabled`, `enabled`, `local-proxy-arp`, `proxy-arp`, `reply-only`): https://help.mikrotik.com/docs/spaces/ROS/pages/100892687/ARP
- RADIUS (`/radius add … address/service/secret/timeout/src-address/authentication-port/accounting-port/accounting-backup/realm`; `/radius incoming` listen port default 1700, PoD unsupported): https://help.mikrotik.com/docs/spaces/ROS/pages/328097/RADIUS
- NTP (`/system ntp client`, `mode=unicast/broadcast/multicast/manycast`, FQDN needs working `/ip dns`): https://help.mikrotik.com/docs/spaces/ROS/pages/40992869/NTP

**Huawei (primary, AP documentation + the device's own web bundle):**
- Fat AP and Cloud AP V200R024C10 / V200R025C10 *Web-based Configuration Guide* — "Logging In to the Web Platform" (default Fat-AP user/password, `http server enable`, `local-user … service-type http`, `display http server` output, self-signed certificate note): https://support.huawei.com/enterprise/en/doc/EDOC1100457374/58549fb0/logging-in-to-the-web-platform
- Fat AP *Web-based Configuration Guide* — L2 "Bridging" internet-access mode (AP transmits DHCP transparently at Layer 2, upstream router is the sole DHCP/DNS authority, AP address changes on apply, default `192.168.1.1` reachable via the management SSID, multicast-suppression caution on AP-facing switch ports). Reached via the support portal viewer (JS-rendered; read with a browser, not `WebFetch`).
- AP361 web-platform assets read during §14 (device-served, unmodified): `/view/login.html`, `/service/login.js`, `/util/ajax.js` (`packageNetConfMsg`, `WEB_SubmitRequest`, `submitAjax` — the `Token: tTag` header and gzip behaviour), `/view/main/default.html` (`tTag`, `htmlID`), `/util/commonMibLib.js` (`hwIfIpEntry`, `hwL2IfEntry`, `hwL2VlanMIBEntry`, `ifEntry`/`ifXEntry` positions), `/service/configuration/wlanConfiguration/SSIDConfig.js` (`hwVapServiceVlan`, `hwVapOptinon82InsertSwitch`, `hwAPTrafficProfileOptimizeProxyARP`, `…OptimizeSuppressionMc`), `/service/advanced/ip/nat.js`, `/view/main/menu.js`. Certificate CN gives the serial: `21500868714EQ7002187.huawei.com`.

**Syntropy repo (code + prior documents):**
- `services/api/internal/fleet/rsc.go:774-801` (hotspot bridge + DHCP + pool), `:806-819` (mgmt OOB bridge), `:505-516` (hotspot profile), `:525-527` (per-tier user profiles), `:1327-1339` (walled garden), `:620` (identity = NAS id), `:1031-1035` (NTP)
- `services/api/internal/fleet/network_config.go:67-82`, `:154-204` (typed ops)
- `services/api/internal/fleet/access_points.go:34-59` (AP bypass ops)
- `services/api/internal/fleet/tether.go:62-75` (anti-sharing), `services/api/internal/fleet/coaclient.go:20` (CoA port 3799)
- `services/api/internal/radiuswriter/provision.go`, `attrs.go`
- `docs/research/2026-08-09-captive-portal-grandstream-ap.md` (precedent: role table, AP checklist, common mistakes)
- `docs/audits/2026-09-26-routeros-hotspot-best-practices.md` §6 (multi-AP, one SSID), `docs/audits/2026-10-04-router-bootstrap-best-practices-audit.md`, `docs/implementation/2026-10-04-router-bootstrap-remediation-plan.md`, `docs/audits/2026-10-07-captive-portal-e2e-rca-remediation.md`, `docs/ops/router-debug-runbook.md` §5, `docs/design/2026-08-26-captive-portal-e2e-system-design.md:96,658`

**Live device evidence (this investigation):** `/tmp/tenda_watch/{log_events.txt,leases.jsonl,rtt.log,fine_link.log,telemetry.log,reboots.log,uptime_trace.log}`; device modules read from its own web UI bundle: `/js/network/lan_dhcps.js`, `/js/network/lan_dhcp_client.js`, `/js/status/system_status.js`, `/js/tool/system_log.js`, `/js/libs/bundle.js`, `/common/lang/b28n.js`.
