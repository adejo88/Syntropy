export type Stage2Mode = "hotspot" | "pppoe" | "ipoe";
export type Stage2WANType = "dhcp" | "static" | "pppoe_client";

export type Stage2Service = {
  mode: Stage2Mode;
  enabled: boolean;
  beta?: boolean;
  interfaces?: string[];
  vlan_id?: number;
  bridge_name?: string;
  gateway_cidr?: string;
  pool_ranges?: string;
  complete_site_kit?: boolean;
  dns_name?: string;
  https?: boolean;
  certificate?: string;
  walled_garden?: string[];
  branding?: string;
  service_name?: string;
  local_address?: string;
};

export type Stage2Wifi = {
  enabled: boolean;
  ssid?: string;
  iface?: string;
  country?: string;
};

export type Stage2Spec = {
  version?: number;
  display_name?: string;
  identity?: string;
  site_id?: string;
  wan_interface: string;
  wan_type?: Stage2WANType;
  wan_address?: string;
  wan_gateway?: string;
  wan_dns?: string;
  wan_pppoe_user?: string;
  wan_pppoe_password?: string;
  wan_pppoe_password_set?: boolean;
  mgmt_port?: string;
  timezone?: string;
  ntp_servers?: string;
  syslog_enabled?: boolean;
  services?: Stage2Service[];
  wifi?: Stage2Wifi | null;
  hotspot_dns_name?: string;
  hs_gateway_cidr?: string;
  hs_pool_ranges?: string;
  bridge_ports?: string[];
  complete_site_kit?: boolean;
  nas_identifier?: string;
  portal_slug?: string;
  portal_host?: string;
  allow_unlisted_interfaces?: boolean;
};

export type Stage2Issue = {
  field: string;
  code: string;
  message: string;
  severity: "error" | "warning" | string;
};

export type Stage2DiffLine = {
  field: string;
  before: string;
  after: string;
};

export type Stage2StepMeta = {
  id: string;
  name: string;
  beta?: boolean;
  op_count: number;
};

export type RouterIface = {
  name: string;
  type: string;
  running: boolean;
  is_wan_candidate?: boolean;
  disabled?: boolean;
  source?: string;
};

export type SiteBrief = { id: string; name: string; timezone: string };

export type Stage2ApplyInfo = {
  id: string;
  spec_version: number;
  spec_hash: string;
  status: string;
  current_step: number;
  attempt: number;
  last_error_class?: string;
  last_error?: string;
  created_at: string;
  finished_at?: string | null;
};

export type RouterHealth = {
  tunnel_online: boolean;
  api_ready: boolean;
  radius_ready: boolean;
  portal_ready: boolean;
  config_ready: boolean;
  verified_ready_at?: string | null;
  degraded_at?: string | null;
  updated_at: string;
};

export type Stage2WizardView = {
  wizard_ready: boolean;
  wizard_blocked_reason?: string;
  provision_status: string;
  stage2_cursor: number;
  stage_detail?: string;
  online: boolean;
  board_name?: string | null;
  os_version?: string | null;
  wireless: boolean;
  inventory: RouterIface[];
  inventory_source?: string;
  inventory_at?: string | null;
  spec: Stage2Spec;
  defaults: Stage2Spec;
  applied?: Stage2Spec | null;
  diff?: Stage2DiffLine[];
  issues?: Stage2Issue[];
  warnings?: string[];
  can_apply: boolean;
  can_apply_dry_run: boolean;
  last_apply?: Stage2ApplyInfo;
  health?: RouterHealth;
  day2: boolean;
  sites?: SiteBrief[];
  site_name?: string;
  site_timezone?: string;
};

export type Stage2Preview = {
  spec: Stage2Spec;
  diff: Stage2DiffLine[];
  plan: { steps: Stage2StepMeta[]; warnings?: string[] };
  issues: Stage2Issue[];
  valid: boolean;
  day2: boolean;
  warnings?: string[];
};

export type Stage2ApplyResult = {
  dry_run: boolean;
  queued: boolean;
  apply_id?: string;
  provision_status: string;
  plan: { steps: Stage2StepMeta[] };
  diff?: Stage2DiffLine[];
  issues?: Stage2Issue[];
  message: string;
};


/** Accept-defaults: server defaults plus a complete-site-kit on hotspot. */
export function acceptDefaultsSpec(defaults: Stage2Spec): Stage2Spec {
  const next: Stage2Spec = {
    ...defaults,
    services: (defaults.services ?? []).map((s) =>
      s.mode === "hotspot"
        ? { ...s, enabled: true, complete_site_kit: true }
        : { ...s, enabled: false },
    ),
  };
  return next;
}

export function serviceLabel(mode: Stage2Mode): string {
  switch (mode) {
    case "hotspot":
      return "Hotspot (voucher, RADIUS)";
    case "pppoe":
      return "PPPoE server (RADIUS)";
    case "ipoe":
      return "IPoE / DHCP (RADIUS)";
    default:
      return mode;
  }
}

export const STAGE2_STEPS = [
  { id: "identity", label: "Identity" },
  { id: "wan", label: "WAN" },
  { id: "services", label: "Services" },
  { id: "addressing", label: "Addresses" },
  { id: "portal", label: "Portal" },
  { id: "ops", label: "Operations" },
  { id: "preview", label: "Preview" },
] as const;

export type Stage2StepId = (typeof STAGE2_STEPS)[number]["id"];
