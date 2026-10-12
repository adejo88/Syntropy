"use client";

import { useState, type ReactNode } from "react";
import Link from "next/link";
import { ExternalLink, Upload } from "lucide-react";
import {
  authFetch,
  type PortalBranding,
  type Site,
  type Router,
} from "@/lib/api";
import { brandingSchema } from "@/lib/validation/settings";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { PortalPreview } from "./portal-preview";
import { PORTAL_THEME_PRESETS } from "@/components/portal/portal-chrome";
import {
  SettingsSection,
  SettingsLoadState,
  SettingsSaveBar,
} from "./settings-section";
import { useSettingsResource } from "./use-settings-resource";
import { useSettingsEdit } from "./settings-change-guard";
import { settingsResponse } from "./settings-api";
import { cn } from "@/lib/utils";

export const THEME_PRESETS = Object.entries(PORTAL_THEME_PRESETS).map(
  ([id, preset]) => ({ id, name: preset.name, primary: preset.primary }),
);
const DEFAULTS: PortalBranding = {
  primary_color: "#0069A8",
  accent_color: "#0069A8",
  theme_preset: "syntropy",
  welcome_message: "Welcome to Wi-Fi",
  tagline: "Choose a plan or enter your voucher",
  default_tab: "plans",
  show_logo: true,
  enable_online_payment: true,
  show_ndpa_badge: false,
};
function normalize(raw: Site["branding"]): PortalBranding {
  return { ...DEFAULTS, ...(raw ?? {}) };
}
async function loadSites(token: string, signal: AbortSignal) {
  const body = await settingsResponse<{ items: Site[] }>(
    await authFetch("/v1/sites", token, { signal }),
  );
  return body.items ?? [];
}
async function loadRouters(token: string, signal: AbortSignal) {
  const body = await settingsResponse<{ items: Router[] }>(
    await authFetch("/v1/routers", token, { signal }),
  );
  return body.items ?? [];
}

export function PortalBrandingPanel({
  token,
  canWrite,
}: {
  token: string;
  canWrite: boolean;
}) {
  const sites = useSettingsResource(token, loadSites);
  const routers = useSettingsResource(token, loadRouters);
  const [selected, setSelected] = useState("");
  const request = useSettingsEdit(false);
  const site =
    sites.data?.find((item) => item.id === selected) ?? sites.data?.[0];
  return (
    <SettingsSection
      title="Portal appearance"
      scope="Site-specific"
      description="Customize what guests see when they connect. Choose a site before editing or publishing."
    >
      <SettingsLoadState {...sites} retry={() => void sites.reload()} />
      {!sites.loading &&
        !sites.error &&
        (!site ? (
          <div className="space-y-4 rounded-none border p-6">
            <h3 className="text-base font-medium">
              Create a site to customize its portal
            </h3>
            <p className="text-sm text-muted-foreground">
              Appearance is configured separately for each site.
            </p>
            <Link
              href="/admin/sites"
              className="inline-flex min-h-11 items-center text-sm font-medium underline underline-offset-4"
            >
              Manage sites
            </Link>
          </div>
        ) : (
          <>
            <div className="max-w-md space-y-2">
              <Label htmlFor="portal-site">Site</Label>
              <select
                id="portal-site"
                value={site.id}
                onChange={(event) => {
                  const id = event.target.value;
                  request(() => setSelected(id));
                }}
                className="h-11 w-full rounded-none border bg-background px-3 text-base focus-visible:outline-2 focus-visible:outline-ring"
              >
                {sites.data?.map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.name}
                  </option>
                ))}
              </select>
              <p className="text-sm text-muted-foreground">
                Applies to portals for {site.name}.
              </p>
            </div>
            <div className="space-y-2">
              {routers.loading ? (
                <p className="text-sm text-muted-foreground">
                  Loading portal links…
                </p>
              ) : routers.error ? (
                <p className="text-sm text-muted-foreground">
                  Portal links could not be loaded.{" "}
                  <Button variant="link" onClick={() => void routers.reload()}>
                    Retry
                  </Button>
                </p>
              ) : routers.data?.some(
                  (router) => router.site_id === site.id && router.portal_slug,
                ) ? (
                <div className="flex flex-wrap gap-3">
                  {routers.data
                    .filter(
                      (router) =>
                        router.site_id === site.id && router.portal_slug,
                    )
                    .map((router) => (
                      <a
                        key={router.id}
                        href={`/p/${encodeURIComponent(router.portal_slug)}`}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex min-h-11 items-center gap-2 text-sm font-medium underline underline-offset-4"
                      >
                        Open {router.name} portal
                        <ExternalLink className="size-4" />
                      </a>
                    ))}
                </div>
              ) : (
                <p className="text-sm text-muted-foreground">
                  This site has no router portal to open yet.
                </p>
              )}
            </div>
            <PortalEditor
              key={site.id}
              site={site}
              token={token}
              canWrite={canWrite}
              onUpdated={(updated) =>
                sites.setData(
                  sites.data!.map((item) =>
                    item.id === updated.id ? updated : item,
                  ),
                )
              }
            />
          </>
        ))}
    </SettingsSection>
  );
}

function Group({
  id,
  title,
  description,
  open = false,
  children,
}: {
  id: string;
  title: string;
  description: string;
  open?: boolean;
  children: ReactNode;
}) {
  return (
    <details
      id={id}
      open={open || undefined}
      className="group rounded-none border"
    >
      <summary className="cursor-pointer list-none p-4 focus-visible:outline-2 focus-visible:outline-ring">
        <span className="flex items-center justify-between gap-3 text-base font-semibold">
          {title}
          <span
            aria-hidden
            className="text-muted-foreground group-open:rotate-45"
          >
            +
          </span>
        </span>
        <span className="mt-1 block text-sm text-muted-foreground">
          {description}
        </span>
      </summary>
      <div className="space-y-5 border-t p-4">{children}</div>
    </details>
  );
}

function PortalEditor({
  site,
  token,
  canWrite,
  onUpdated,
}: {
  site: Site;
  token: string;
  canWrite: boolean;
  onUpdated: (site: Site) => void;
}) {
  const [baseline, setBaseline] = useState(() => normalize(site.branding));
  const [branding, setBranding] = useState(baseline);
  const [saving, setSaving] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [saved, setSaved] = useState(false);
  const [uploadMessage, setUploadMessage] = useState("");
  const [view, setView] = useState<"edit" | "preview">("edit");
  const [preview, setPreview] = useState<"plans" | "voucher" | "connected">(
    "plans",
  );
  const dirty = JSON.stringify(branding) !== JSON.stringify(baseline);
  useSettingsEdit(dirty, saving || uploading);
  const change = (
    key: keyof PortalBranding,
    value: string | boolean | string[],
  ) => {
    setBranding((current) => ({ ...current, [key]: value }));
    setSaved(false);
  };
  const field = (
    key: keyof PortalBranding,
    label: string,
    type = "text",
    help?: string,
  ) => (
    <div className="space-y-2">
      <Label htmlFor={`brand-${key}`}>{label}</Label>
      <Input
        id={`brand-${key}`}
        type={type}
        value={String(branding[key] ?? "")}
        onChange={(event) => change(key, event.target.value)}
        aria-invalid={!!errors[key]}
        aria-describedby={`brand-${key}-help brand-${key}-error`}
      />
      <p id={`brand-${key}-help`} className="text-sm text-muted-foreground">
        {help}
      </p>
      <p id={`brand-${key}-error`} className="text-sm text-destructive">
        {errors[key]}
      </p>
    </div>
  );
  const toggle = (
    key: "show_logo" | "enable_online_payment" | "show_ndpa_badge",
    label: string,
    help?: string,
  ) => (
    <label className="flex min-h-11 cursor-pointer items-start gap-3">
      <input
        type="checkbox"
        checked={branding[key] === true}
        onChange={(event) => {
          change(key, event.target.checked);
          if (key === "enable_online_payment" && !event.target.checked)
            change("default_tab", "voucher");
        }}
        className="mt-1 size-5 accent-primary focus-visible:outline-2 focus-visible:outline-ring"
      />
      <span>
        <span className="block text-base font-medium">{label}</span>
        {help && (
          <span className="mt-1 block text-sm text-muted-foreground">
            {help}
          </span>
        )}
      </span>
    </label>
  );
  const upload = async (file: File) => {
    if (!canWrite || uploading || saving) return;
    setError(null);
    if (
      !["image/png", "image/jpeg", "image/webp"].includes(file.type) ||
      file.size === 0 ||
      file.size > 512 * 1024
    ) {
      setError("Use a PNG, JPEG or WebP logo up to 512 KB.");
      return;
    }
    setUploading(true);
    try {
      const body = new FormData();
      body.append("file", file);
      const result = await settingsResponse<{ url: string }>(
        await authFetch(`/v1/sites/${site.id}/media/logo`, token, {
          method: "POST",
          body,
        }),
      );
      const published = { ...baseline, logo_url: result.url };
      setBaseline(published);
      setBranding((current) => ({ ...current, logo_url: result.url }));
      onUpdated({ ...site, branding: published });
      setUploadMessage(
        "Logo uploaded and updated on the public portal. Discard cannot undo this upload.",
      );
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Could not upload the logo.",
      );
    } finally {
      setUploading(false);
    }
  };
  const publish = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!dirty || saving || uploading || !canWrite) return;
    setError(null);
    const payload = {
      ...branding,
    };
    const parsed = brandingSchema.safeParse(payload);
    if (!parsed.success) {
      const invalid = Object.fromEntries(
        parsed.error.issues.map((issue) => [
          String(issue.path[0]),
          issue.message,
        ]),
      );
      setErrors(invalid);
      setView("edit");
      requestAnimationFrame(() => {
        const input = document.getElementById(
          `brand-${Object.keys(invalid)[0]}`,
        );
        let parent = input?.parentElement;
        while (parent) {
          if (parent instanceof HTMLDetailsElement) parent.open = true;
          parent = parent.parentElement;
        }
        input?.focus();
      });
      return;
    }
    setErrors({});
    setSaving(true);
    try {
      const updated = await settingsResponse<Site>(
        await authFetch(`/v1/sites/${site.id}/branding`, token, {
          method: "PUT",
          body: JSON.stringify({ ...payload, ...parsed.data }),
        }),
      );
      const published = normalize(updated.branding);
      setBaseline(published);
      setBranding(published);
      setSaved(true);
      onUpdated(updated);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Could not publish these changes.",
      );
    } finally {
      setSaving(false);
    }
  };
  return (
    <form onSubmit={publish} className="space-y-5">
      <div
        className="portal-view-toggle flex gap-2"
        role="group"
        aria-label="Portal editor view"
      >
        <Button
          id="portal-edit-view"
          type="button"
          variant={view === "edit" ? "secondary" : "outline"}
          aria-pressed={view === "edit"}
          onClick={() => {
            setView("edit");
          }}
        >
          Edit
        </Button>
        <Button
          type="button"
          variant={view === "preview" ? "secondary" : "outline"}
          aria-pressed={view === "preview"}
          onClick={() => setView("preview")}
        >
          Preview
        </Button>
      </div>
      <div className="portal-editor-layout grid min-w-0 items-start gap-6">
        <fieldset
          disabled={!canWrite || saving || uploading}
          className={cn(
            "portal-fields min-w-0 space-y-4",
            view === "preview" && "portal-hidden",
          )}
        >
          <Group
            id="appearance"
            title="Appearance"
            description="Colors, logo and images"
            open
          >
            <div className="grid grid-cols-2 gap-2">
              {THEME_PRESETS.map((preset) => (
                <Button
                  key={preset.id}
                  type="button"
                  variant={
                    branding.theme_preset === preset.id
                      ? "secondary"
                      : "outline"
                  }
                  aria-pressed={branding.theme_preset === preset.id}
                  className="justify-start"
                  onClick={() => {
                    setBranding((current) => ({
                      ...current,
                      primary_color: preset.primary,
                      accent_color: preset.primary,
                      theme_preset: preset.id,
                    }));
                    setSaved(false);
                  }}
                >
                  <span
                    aria-hidden
                    className="size-4 shrink-0 rounded-full border"
                    style={{ backgroundColor: preset.primary }}
                  />
                  {preset.name}
                </Button>
              ))}
            </div>
            {field(
              "primary_color",
              "Primary color",
              "text",
              "Use a hex color such as #00B8A9.",
            )}
            {field(
              "accent_color",
              "Accent color",
              "text",
              "Use a hex color for buttons and highlights.",
            )}
            {toggle("show_logo", "Show site logo")}
            <div className="space-y-2">
              <Label htmlFor="portal-logo-upload">Upload logo</Label>
              <p
                id="portal-upload-help"
                className="text-sm text-muted-foreground"
              >
                PNG, JPEG or WebP · up to 512 KB. Uploading replaces the public
                logo immediately, before publishing other changes.
              </p>
              <div className="flex items-center gap-2">
                <Upload className="size-4 shrink-0" />
                <input
                  id="portal-logo-upload"
                  type="file"
                  accept="image/png,image/jpeg,image/webp"
                  aria-describedby="portal-upload-help"
                  className="min-w-0 w-full text-sm file:mr-3 file:min-h-11 file:cursor-pointer file:rounded-none file:border file:bg-background file:px-3 file:text-foreground"
                  onChange={(event) => {
                    const file = event.target.files?.[0];
                    if (file) void upload(file);
                    event.target.value = "";
                  }}
                />
              </div>
              {uploading && (
                <p role="status" className="text-sm">
                  Uploading logo…
                </p>
              )}
              {uploadMessage && (
                <p role="status" className="text-sm">
                  {uploadMessage}
                </p>
              )}
            </div>
            <details className="rounded-none border p-3">
              <summary className="cursor-pointer text-sm font-medium">
                Advanced image URLs
              </summary>
              <div className="mt-4 space-y-4">
                {field("logo_url", "Logo URL")}
                {field("banner_url", "Banner URL")}
                {field("background_url", "Background URL")}
              </div>
            </details>
          </Group>
          <Group
            id="welcome"
            title="Welcome content"
            description="Headings and welcome copy"
          >
            {field("welcome_message", "Welcome heading")}
            {field("tagline", "Tagline or instructions")}
            {field("announcement_banner", "Announcement (optional)")}
          </Group>
          <Group
            id="checkout"
            title="Checkout"
            description="Online purchases and voucher redemption"
          >
            {toggle(
              "enable_online_payment",
              "Allow online checkout",
              "Disabling checkout leaves voucher redemption available.",
            )}
            {branding.enable_online_payment && (
              <div className="space-y-2">
                <Label htmlFor="brand-default_tab">
                  First screen guests see
                </Label>
                <select
                  id="brand-default_tab"
                  value={
                    branding.default_tab === "voucher" ? "voucher" : "plans"
                  }
                  onChange={(event) =>
                    change("default_tab", event.target.value)
                  }
                  className="h-11 w-full rounded-none border bg-background px-3 text-base"
                >
                  <option value="plans">Available plans</option>
                  <option value="voucher">Voucher redemption</option>
                </select>
              </div>
            )}
          </Group>
          <Group
            id="support"
            title="Support & links"
            description="Contact details and social profiles"
          >
            {field("support_phone", "Support phone", "tel")}
            {field("support_whatsapp", "WhatsApp support phone", "tel")}
            {field("location_note", "Help desk location or opening hours")}
            {field("website_url", "Website URL")}
            {field("facebook_url", "Facebook URL")}
            {field("instagram_url", "Instagram URL")}
            {field("x_url", "X URL")}
            {field("tiktok_url", "TikTok URL")}
          </Group>
          <Group
            id="terms"
            title="Terms & privacy"
            description="Guest terms and privacy notice"
          >
            {field("terms_url", "Terms URL")}
            <div className="space-y-2">
              <Label htmlFor="brand-custom_terms_text">Custom terms text</Label>
              <textarea
                id="brand-custom_terms_text"
                className="min-h-32 w-full rounded-none border bg-background p-3 text-base focus-visible:outline-2 focus-visible:outline-ring"
                value={branding.custom_terms_text ?? ""}
                onChange={(event) =>
                  change("custom_terms_text", event.target.value)
                }
              />
            </div>
            {toggle(
              "show_ndpa_badge",
              "Show the portal privacy badge",
              "Displaying this badge is not verification or certification of compliance.",
            )}
          </Group>
        </fieldset>
        <div
          className={cn(
            "portal-preview-panel min-w-0",
            view === "edit" && "portal-hidden",
          )}
        >
          <PortalPreview
            dirty={dirty}
            branding={branding}
            siteName={site.name}
            previewState={
              branding.enable_online_payment === false && preview === "plans"
                ? "voucher"
                : preview
            }
            onPreviewState={setPreview}
          />
          <p className="mt-4 text-sm text-muted-foreground">
            Sample plan and session data. The preview does not show every
            support or legal field.
          </p>
        </div>
      </div>
      {canWrite && (
        <>
          <p className="text-sm text-muted-foreground">
            Publishing updates the public portal for {site.name}. Other sites
            are unaffected.
          </p>
          <SettingsSaveBar
            dirty={dirty}
            saving={saving || uploading}
            saved={saved}
            error={error}
            label="Publish changes"
            onDiscard={() => {
              setBranding(baseline);
              setErrors({});
              setError(null);
              setSaved(false);
            }}
          />
        </>
      )}
    </form>
  );
}
