"use client";

import { Suspense, useCallback, useEffect, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { CheckCircle2, Circle, Loader2, XCircle } from "lucide-react";
import { apiBase } from "@/lib/api";
import { setAdminToken, setRefreshToken } from "@/lib/auth-storage";
import { AuthShell } from "@/components/auth/auth-shell";
import { Button } from "@/components/ui/button";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { cn } from "@/lib/utils";

type Step = {
  id: string;
  label: string;
  status: string;
  detail?: string;
};

type Job = {
  id: string;
  status: string;
  steps: Step[];
  percent: number;
  error_message?: string | null;
};

function ProvisioningInner() {
  const router = useRouter();
  const params = useSearchParams();
  const jobId = params.get("job") || "";
  const completeToken = params.get("c") || "";
  const [job, setJob] = useState<Job | null>(null);
  const [pollError, setError] = useState<string | null>(null);
  // A missing job id is derived from the URL, not stored from an effect.
  const error = jobId ? pollError : "Missing job id. Start from Get started.";
  const [completing, setCompleting] = useState(false);

  // Promise chain so a synchronous failure can't set state inside the effect.
  const poll = useCallback(() => {
    if (!jobId) return Promise.resolve();
    return Promise.resolve()
      .then(() =>
        fetch(`${apiBase()}/v1/onboarding/jobs/${jobId}`, {
          headers: { "X-Onboarding-Token": completeToken },
        }),
      )
      .then(async (res) => {
        if (!res.ok) {
          setError("Could not load provision status");
          return;
        }
        const body: Job = await res.json();
        setJob(body);
      })
      .catch(() => setError("Network error while polling provision job"));
  }, [jobId, completeToken]);

  useEffect(() => {
    if (!jobId) return;
    void poll();
    const id = window.setInterval(() => void poll(), 1500);
    return () => window.clearInterval(id);
  }, [jobId, poll]);

  useEffect(() => {
    if (job?.status !== "ready" || completing) return;
    const go = async () => {
      setCompleting(true);
      try {
        const res = await fetch(
          `${apiBase()}/v1/onboarding/jobs/${jobId}/complete`,
          {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ complete_token: completeToken }),
          },
        );
        const body = await res.json().catch(() => ({}));
        if (!res.ok) {
          setError(body.error?.message || "Could not complete login");
          setCompleting(false);
          return;
        }
        const access = typeof body.access_token === "string" ? body.access_token.trim() : "";
        if (!access) {
          router.replace("/login");
          return;
        }
        setAdminToken(access);
        if (typeof body.refresh_token === "string" && body.refresh_token) {
          setRefreshToken(body.refresh_token);
        }
        router.replace("/admin");
      } catch {
        setError("Network error completing onboarding");
        setCompleting(false);
      }
    };
    void go();
  }, [job?.status, jobId, completeToken, router, completing]);

  const retry = async () => {
    setError(null);
    const res = await fetch(
      `${apiBase()}/v1/onboarding/jobs/${jobId}/retry`,
      { method: "POST", headers: { "X-Onboarding-Token": completeToken } },
    );
    if (!res.ok) {
      setError("Retry failed");
      return;
    }
    void poll();
  };

  return (
    <AuthShell
      title="Setting up your workspace"
      description="Creating your organization and network profile. Edge (FreeRADIUS, hub-agent, host WireGuard) is pre-deployed on the VPS — not installed during signup."
    >
      <div className="space-y-5">
        {error && (
          <Alert variant="destructive">
            <AlertTitle className="text-xs">Error</AlertTitle>
            <AlertDescription className="text-xs">{error}</AlertDescription>
          </Alert>
        )}

        <div className="space-y-1">
          <div className="flex justify-between text-[11px] text-muted-foreground">
            <span>Progress</span>
            <span className="font-mono">{job?.percent ?? 0}%</span>
          </div>
          <div className="h-2 overflow-hidden rounded-full bg-muted">
            <div
              className="h-full bg-primary transition-all duration-500"
              style={{ width: `${job?.percent ?? 0}%` }}
            />
          </div>
        </div>

        <ul className="space-y-3">
          {(job?.steps ?? []).map((s) => (
            <li key={s.id} className="flex gap-3 text-sm">
              <StepIcon status={s.status} />
              <div className="min-w-0">
                <p
                  className={cn(
                    "font-medium",
                    s.status === "failed" && "text-destructive",
                  )}
                >
                  {s.label}
                </p>
                {s.detail ? (
                  <p className="text-[11px] text-muted-foreground break-words">
                    {s.detail}
                  </p>
                ) : null}
              </div>
            </li>
          ))}
        </ul>

        {job?.status === "failed" && (
          <Button type="button" className="w-full" onClick={() => void retry()}>
            Retry provision
          </Button>
        )}

        {(job?.status === "ready" || completing) && (
          <p className="flex items-center justify-center gap-2 text-xs text-emerald-500">
            <Loader2 className="size-3.5 animate-spin" />
            Opening your control center…
          </p>
        )}
      </div>
    </AuthShell>
  );
}

function StepIcon({ status }: { status: string }) {
  if (status === "ok")
    return <CheckCircle2 className="size-5 shrink-0 text-emerald-500" />;
  if (status === "failed")
    return <XCircle className="size-5 shrink-0 text-destructive" />;
  if (status === "running")
    return <Loader2 className="size-5 shrink-0 animate-spin text-primary" />;
  return <Circle className="size-5 shrink-0 text-muted-foreground/50" />;
}

export default function ProvisioningPage() {
  return (
    <Suspense
      fallback={
        <AuthShell title="Provisioning…" description="Loading status">
          <Loader2 className="mx-auto size-6 animate-spin text-muted-foreground" />
        </AuthShell>
      }
    >
      <ProvisioningInner />
    </Suspense>
  );
}
