import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { acceptDefaultsSpec, serviceLabel, type Stage2Spec } from "./stage2-model.ts";

describe("acceptDefaultsSpec", () => {
  it("enables hotspot complete site kit and leaves PPPoE/IPoE off", () => {
    const defaults: Stage2Spec = {
      wan_interface: "ether1",
      wan_type: "dhcp",
      services: [
        { mode: "hotspot", enabled: true, dns_name: "login.hotspot", gateway_cidr: "10.20.0.1/24" },
        { mode: "pppoe", enabled: false, beta: true, gateway_cidr: "10.21.0.1/24" },
        { mode: "ipoe", enabled: false, beta: true, gateway_cidr: "10.22.0.1/24" },
      ],
    };
    const next = acceptDefaultsSpec(defaults);
    const hs = next.services?.find((s) => s.mode === "hotspot");
    assert.equal(hs?.enabled, true);
    assert.equal(hs?.complete_site_kit, true);
    assert.equal(next.services?.find((s) => s.mode === "pppoe")?.enabled, false);
    assert.equal(next.services?.find((s) => s.mode === "ipoe")?.enabled, false);
  });
});

describe("serviceLabel", () => {
  it("names the three modes", () => {
    assert.match(serviceLabel("hotspot"), /Hotspot/);
    assert.match(serviceLabel("pppoe"), /PPPoE/);
    assert.match(serviceLabel("ipoe"), /IPoE/);
  });
});
