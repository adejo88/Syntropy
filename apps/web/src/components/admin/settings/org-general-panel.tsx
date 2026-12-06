"use client";

import { useState } from "react";
import Link from "next/link";
import { Copy } from "lucide-react";
import { authFetch, type OrgProfile } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Card, CardContent } from "@/components/ui/card";
import {
  SettingsSection,
  SettingsSaveBar,
  SettingsLoadState,
} from "./settings-section";
import { useSettingsResource } from "./use-settings-resource";
import { useSettingsEdit } from "./settings-change-guard";
import {
  settingsResponse,
  copySetting,
  loadOrganization,
} from "./settings-api";

export function OrgGeneralPanel({
  token,
  canWrite,
}: {
  token: string;
  canWrite: boolean;
}) {
  const resource = useSettingsResource(token, loadOrganization);
  return (
    <SettingsSection title="General">
      <SettingsLoadState {...resource} retry={() => void resource.reload()} />
      {resource.data && !resource.loading && !resource.error && (
        <OrganizationForm
          key={resource.data.id}
          org={resource.data}
          token={token}
          canWrite={canWrite}
          onSaved={resource.setData}
        />
      )}
    </SettingsSection>
  );
}

function OrganizationForm({
  org,
  token,
  canWrite,
  onSaved,
}: {
  org: OrgProfile;
  token: string;
  canWrite: boolean;
  onSaved: (org: OrgProfile) => void;
}) {
  const [name, setName] = useState(org.name);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const dirty = name.trim() !== org.name;
  useSettingsEdit(dirty, saving);
  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!dirty || saving) return;
    if (!name.trim()) {
      setError("Enter an organization name.");
      document.getElementById("organization-name")?.focus();
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const updated = await settingsResponse<OrgProfile>(
        await authFetch("/v1/orgs/me", token, {
          method: "PATCH",
          body: JSON.stringify({ name: name.trim() }),
        }),
      );
      onSaved(updated);
      setName(updated.name);
      setSaved(true);
    } catch (err) {
      setError(
        err instanceof Error
          ? err.message
          : "Could not save your organization name.",
      );
    } finally {
      setSaving(false);
    }
  };
  return (
    <div className="max-w-3xl space-y-8">
      <form onSubmit={submit} className="space-y-6">
        <Card className="shadow-none">
          <CardContent className="space-y-6">
            <fieldset disabled={!canWrite || saving} className="space-y-2">
              <Label htmlFor="organization-name">Organization name</Label>
              <Input
                id="organization-name"
                value={name}
                onChange={(event) => {
                  setName(event.target.value);
                  setSaved(false);
                }}
                aria-invalid={!!error && !name.trim()}
                aria-describedby={
                  error && !name.trim() ? "organization-name-error" : undefined
                }
              />
              {error && !name.trim() && (
                <p
                  id="organization-name-error"
                  className="text-sm text-destructive"
                >
                  {error}
                </p>
              )}
            </fieldset>
            <div className="space-y-4">
              <h3 className="text-base font-semibold tracking-tight">
                Organization details
              </h3>
              <dl className="divide-y rounded-md border">
                <div className="flex flex-wrap justify-between gap-3 p-4">
                  <dt className="text-sm text-muted-foreground">Status</dt>
                  <dd className="text-sm capitalize">
                    {org.status || "Unavailable"}
                  </dd>
                </div>
                <div className="flex flex-wrap justify-between gap-3 p-4">
                  <dt className="text-sm text-muted-foreground">
                    Organization ID
                  </dt>
                  <dd className="flex min-w-0 items-center gap-2">
                    <code className="break-all text-sm">{org.id}</code>
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label="Copy organization ID"
                      onClick={() =>
                        void copySetting(org.id, "Organization ID")
                      }
                    >
                      <Copy className="size-4" />
                    </Button>
                  </dd>
                </div>
                {org.owner_email && (
                  <div className="flex flex-wrap justify-between gap-3 p-4">
                    <dt className="text-sm text-muted-foreground">Owner</dt>
                    <dd className="break-all text-sm">{org.owner_email}</dd>
                  </div>
                )}
              </dl>
            </div>
          </CardContent>
        </Card>
        {canWrite && (
          <SettingsSaveBar
            dirty={dirty}
            saving={saving}
            saved={saved}
            error={error}
            onDiscard={() => {
              setName(org.name);
              setError(null);
            }}
          />
        )}
      </form>
      <div className="space-y-3 border-t pt-6">
        <h3 className="text-sm font-medium">Related</h3>
        <div className="flex flex-wrap gap-3">
          {[
            ["/admin/sites", "Sites"],
            ["/admin/settings?tab=payments", "Payment providers"],
            ["/admin/settings?tab=notifications", "Notifications"],
            ["/admin/audit", "Audit log"],
          ].map(([href, label]) => (
            <Link
              key={href}
              href={href}
              className="inline-flex min-h-11 items-center text-sm font-medium underline-offset-4 hover:underline"
            >
              {label}
            </Link>
          ))}
        </div>
      </div>
    </div>
  );
}
