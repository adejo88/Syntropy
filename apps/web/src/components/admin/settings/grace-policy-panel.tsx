"use client";

import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { authFetch, type OrgProfile } from "@/lib/api";
import {
  gracePolicySchema,
  type GracePolicyValues,
} from "@/lib/validation/settings";
import { durationInput, durationSeconds } from "@/lib/settings";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  SettingsSection,
  SettingsLoadState,
  SettingsSaveBar,
} from "./settings-section";
import { useSettingsResource } from "./use-settings-resource";
import { useSettingsEdit } from "./settings-change-guard";
import { settingsResponse, loadOrganization } from "./settings-api";

export function GracePolicyPanel({
  token,
  canWrite,
}: {
  token: string;
  canWrite: boolean;
}) {
  const resource = useSettingsResource(token, loadOrganization);
  return (
    <SettingsSection
      title="Payment grace"
      description="Give guests temporary internet access to complete a bank transfer, and choose how long payment confirmations are accepted."
    >
      <SettingsLoadState {...resource} retry={() => void resource.reload()} />
      {resource.data && !resource.loading && !resource.error && (
        <GraceForm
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

function DurationField({
  id,
  title,
  help,
  seconds,
  onChange,
  error,
  presets,
}: {
  id: string;
  title: string;
  help: string;
  seconds: number;
  onChange: (seconds: number) => void;
  error?: string;
  presets: number[];
}) {
  const [unit, setUnit] = useState(durationInput(seconds).unit);
  const value = Number.isFinite(seconds)
    ? unit === "minutes"
      ? seconds / 60
      : seconds
    : "";
  return (
    <div className="space-y-3">
      <Label htmlFor={id}>{title}</Label>
      <p id={`${id}-help`} className="text-sm text-muted-foreground">
        {help}
      </p>
      <div className="flex gap-2">
        <Input
          id={id}
          type="number"
          step="any"
          value={value}
          onChange={(event) =>
            onChange(
              event.target.value === ""
                ? NaN
                : durationSeconds(Number(event.target.value), unit),
            )
          }
          aria-invalid={!!error}
          aria-describedby={`${id}-help ${id}-error`}
          className="max-w-40"
        />
        <select
          value={unit}
          aria-label={`${title} unit`}
          onChange={(event) =>
            setUnit(event.target.value as "minutes" | "seconds")
          }
          className="h-11 rounded-none border bg-background px-3 text-base focus-visible:outline-2 focus-visible:outline-ring"
        >
          <option value="minutes">Minutes</option>
          <option value="seconds">Seconds</option>
        </select>
      </div>
      <p id={`${id}-error`} className="text-sm text-destructive">
        {error}
      </p>
      <div className="flex flex-wrap gap-2">
        {presets.map((minutes) => (
          <Button
            key={minutes}
            type="button"
            variant={seconds === minutes * 60 ? "secondary" : "outline"}
            onClick={() => {
              setUnit("minutes");
              onChange(minutes * 60);
            }}
          >
            {minutes < 60 ? `${minutes} min` : `${minutes / 60} hr`}
          </Button>
        ))}
      </div>
    </div>
  );
}

function GraceForm({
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
  const baseline = {
    enabled: org.grace_policy?.enabled ?? false,
    max_duration_sec: org.grace_policy?.max_duration_sec ?? 300,
    payment_intent_ttl_sec: org.grace_policy?.payment_intent_ttl_sec ?? 3600,
    late_fulfill_days: org.grace_policy?.late_fulfill_days ?? 7,
  };
  const form = useForm<GracePolicyValues>({
    resolver: zodResolver(gracePolicySchema),
    defaultValues: baseline,
    mode: "onBlur",
  });
  const values = useWatch({ control: form.control }) as GracePolicyValues;
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const { isDirty, isSubmitting, errors } = form.formState;
  useSettingsEdit(isDirty, isSubmitting);
  const save = form.handleSubmit(
    async (data) => {
      if (!isDirty) return;
      setError(null);
      try {
        const updated = await settingsResponse<OrgProfile>(
          await authFetch("/v1/orgs/me", token, {
            method: "PATCH",
            body: JSON.stringify({
              grace_policy: { ...org.grace_policy, ...data },
            }),
          }),
        );
        onSaved(updated);
        form.reset(data);
        setSaved(true);
      } catch (err) {
        setError(
          err instanceof Error ? err.message : "Could not save your policy.",
        );
      }
    },
    () => {
      const first = [
        "max_duration_sec",
        "payment_intent_ttl_sec",
        "late_fulfill_days",
      ].find(
        (name) => form.getFieldState(name as keyof GracePolicyValues).invalid,
      );
      if (first) document.getElementById(first)?.focus();
    },
  );
  return (
    <form onSubmit={save} className="max-w-3xl space-y-8">
      <fieldset disabled={!canWrite || isSubmitting} className="space-y-8">
        <label className="flex cursor-pointer items-start gap-3 rounded-none border p-4">
          <input
            type="checkbox"
            {...form.register("enabled")}
            className="mt-1 size-5 accent-primary focus-visible:outline-2 focus-visible:outline-ring"
          />
          <span>
            <span className="block text-base font-medium">
              Allow temporary internet access
            </span>
            <span className="mt-1 block text-sm text-muted-foreground">
              Guests can open their banking app while a transfer is pending.
              This does not change the confirmation windows below.
            </span>
          </span>
        </label>
        <DurationField
          id="max_duration_sec"
          title="Temporary access duration"
          help="Up to 24 hours. A stored value of zero uses the service default of 5 minutes."
          seconds={values.max_duration_sec}
          onChange={(value) => {
            setSaved(false);
            form.setValue("max_duration_sec", value, {
              shouldDirty: true,
              shouldValidate: true,
            });
          }}
          error={errors.max_duration_sec?.message}
          presets={[3, 5, 10, 15]}
        />
        <div className="border-t pt-6">
          <DurationField
            id="payment_intent_ttl_sec"
            title="Payment confirmation window"
            help="How long a payment intent stays valid. Between 1 minute and 48 hours."
            seconds={values.payment_intent_ttl_sec}
            onChange={(value) => {
              setSaved(false);
              form.setValue("payment_intent_ttl_sec", value, {
                shouldDirty: true,
                shouldValidate: true,
              });
            }}
            error={errors.payment_intent_ttl_sec?.message}
            presets={[30, 60, 120]}
          />
        </div>
        <div className="space-y-2 border-t pt-6">
          <Label htmlFor="late_fulfill_days">Late confirmation window</Label>
          <p id="late-help" className="text-sm text-muted-foreground">
            Days to accept delayed bank confirmations, from 0 to 30.
          </p>
          <div className="flex items-center gap-3">
            <Input
              id="late_fulfill_days"
              type="number"
              min={0}
              max={30}
              className="max-w-40"
              {...form.register("late_fulfill_days", { valueAsNumber: true })}
              aria-invalid={!!errors.late_fulfill_days}
              aria-describedby="late-help late-error"
            />
            <span className="text-sm text-muted-foreground">days</span>
          </div>
          <p id="late-error" className="text-sm text-destructive">
            {errors.late_fulfill_days?.message}
          </p>
        </div>
      </fieldset>
      <details className="rounded-none border p-4">
        <summary className="cursor-pointer text-sm font-medium">
          How payment grace works
        </summary>
        <p className="mt-3 text-sm leading-relaxed text-muted-foreground">
          Temporary access helps guests make a transfer. The payment intent has
          its own confirmation deadline. A separate late-confirmation window
          allows delayed payment notifications to be considered. Saving updates
          the organization policy; it does not verify router connectivity.
        </p>
      </details>
      {canWrite && (
        <SettingsSaveBar
          dirty={isDirty}
          saving={isSubmitting}
          saved={saved}
          error={error}
          onDiscard={() => {
            form.reset(baseline);
            setError(null);
          }}
        />
      )}
    </form>
  );
}
