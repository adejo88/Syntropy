"use client";

import { useEffect } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Clock, Loader2, Timer } from "lucide-react";
import { toast } from "sonner";
import { authFetch, type GracePolicy, type OrgProfile } from "@/lib/api";
import {
  gracePolicySchema,
  type GracePolicyValues,
} from "@/lib/validation/settings";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

export function GracePolicyPanel({
  token,
  org,
  onSaved,
}: {
  token: string;
  org: OrgProfile | null;
  onSaved: (org: OrgProfile) => void;
}) {
  const form = useForm<GracePolicyValues>({
    resolver: zodResolver(gracePolicySchema),
    defaultValues: {
      enabled: true,
      max_duration_sec: 300,
      payment_intent_ttl_sec: 3600,
      late_fulfill_days: 7,
    },
  });
  const enabled = form.watch("enabled");
  const maxSec = String(form.watch("max_duration_sec") ?? "");
  const intentTtl = String(form.watch("payment_intent_ttl_sec") ?? "");
  const lateDays = String(form.watch("late_fulfill_days") ?? "");
  const saving = form.formState.isSubmitting;

  useEffect(() => {
    const gp = org?.grace_policy;
    if (!gp) return;
    const t = window.setTimeout(() => {
      form.reset({
        enabled: gp.enabled ?? true,
        max_duration_sec: gp.max_duration_sec ?? 300,
        payment_intent_ttl_sec: gp.payment_intent_ttl_sec ?? 3600,
        late_fulfill_days: gp.late_fulfill_days ?? 7,
      });
    }, 0);
    return () => window.clearTimeout(t);
  }, [org?.grace_policy, form]);

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    const ok = await form.trigger();
    if (!ok) return;
    const values = form.getValues();
    try {
      const grace_policy: GracePolicy = {
        enabled: values.enabled,
        max_duration_sec: values.max_duration_sec,
        payment_intent_ttl_sec: values.payment_intent_ttl_sec,
        late_fulfill_days: values.late_fulfill_days,
      };
      const res = await authFetch("/v1/orgs/me", token, {
        method: "PATCH",
        body: JSON.stringify({ grace_policy }),
      });
      if (!res.ok) {
        toast.error("Failed to update grace policy");
        return;
      }
      const body = await res.json();
      onSaved(body);
      toast.success("Grace policy saved");
    } catch {
      toast.error("Network error");
    }
  };

  const setEnabled = (v: boolean) => form.setValue("enabled", v);
  const setMaxSec = (v: string) =>
    form.setValue("max_duration_sec", Number(v) || 0, { shouldValidate: true });
  const setIntentTtl = (v: string) =>
    form.setValue("payment_intent_ttl_sec", Number(v) || 0, {
      shouldValidate: true,
    });
  const setLateDays = (v: string) =>
    form.setValue("late_fulfill_days", Number(v) || 0, { shouldValidate: true });

  return (
    <div className="space-y-6 w-full max-w-5xl">
      <div>
        <h3 className="text-lg font-semibold tracking-tight flex items-center gap-2">
          <Timer className="size-5 text-primary" />
          Bank transfer grace (3 clocks)
        </h3>
        <p className="text-sm text-muted-foreground mt-1">
          Controls how long customers get temporary access while NIBSS / bank
          transfer settles on Paystack.
        </p>
      </div>

      <form onSubmit={save} className="space-y-6">
        <div className="flex items-center justify-between border border-border p-4 bg-card/40">
          <div>
            <Label htmlFor="grace-on" className="text-sm font-semibold">
              Enable grace access
            </Label>
            <p className="text-xs text-muted-foreground mt-0.5">
              When off, bank transfer checkouts wait for full payment confirmation.
            </p>
          </div>
          <input
            id="grace-on"
            type="checkbox"
            className="size-4 accent-primary"
            checked={enabled}
            onChange={(e) => setEnabled(e.target.checked)}
          />
        </div>

        <div className="grid gap-4 sm:grid-cols-3">
          <ClockCard
            n={1}
            title="Grace window"
            description="Instant rate-limited access after bank-transfer intent."
            label="Max duration (seconds)"
            value={maxSec}
            onChange={setMaxSec}
            min={60}
            max={900}
            hint="Typical: 300 (5 min)"
          />
          <ClockCard
            n={2}
            title="Intent expiry"
            description="How long the payment intent stays open for settlement."
            label="TTL (seconds)"
            value={intentTtl}
            onChange={setIntentTtl}
            min={300}
            max={86400}
            hint="Typical: 3600 (1 hour)"
          />
          <ClockCard
            n={3}
            title="Late fulfill"
            description="Days to still accept a delayed bank credit."
            label="Days"
            value={lateDays}
            onChange={setLateDays}
            min={1}
            max={30}
            hint="Typical: 7 days"
          />
        </div>

        <Button type="submit" disabled={saving}>
          {saving && <Loader2 className="size-4 animate-spin" />}
          Save grace policy
        </Button>
      </form>
    </div>
  );
}

function ClockCard({
  n,
  title,
  description,
  label,
  value,
  onChange,
  min,
  max,
  hint,
}: {
  n: number;
  title: string;
  description: string;
  label: string;
  value: string;
  onChange: (v: string) => void;
  min: number;
  max: number;
  hint: string;
}) {
  return (
    <Card size="sm">
      <CardHeader className="pb-2">
        <CardDescription className="text-[10px] font-semibold uppercase tracking-widest text-primary">
          Clock {n}
        </CardDescription>
        <CardTitle className="normal-case text-base tracking-tight flex items-center gap-2">
          <Clock className="size-4 text-muted-foreground" />
          {title}
        </CardTitle>
        <CardDescription className="text-xs">{description}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-2">
        <Label className="text-xs">{label}</Label>
        <Input
          type="number"
          min={min}
          max={max}
          step={1}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        />
        <p className="text-[10px] text-muted-foreground">{hint}</p>
      </CardContent>
    </Card>
  );
}
