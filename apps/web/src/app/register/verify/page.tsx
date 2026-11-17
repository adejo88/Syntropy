"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { CheckCircle2, Loader2 } from "lucide-react";
import { apiBase } from "@/lib/api";
import { AuthShell } from "@/components/auth/auth-shell";
import { Button, buttonVariants } from "@/components/ui/button";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { cn } from "@/lib/utils";

type State = "ready" | "missing" | "busy" | "done" | "invalid" | "error";

export default function VerifyRegistrationPage() {
  const token = useRef<string>("");
  const [state, setState] = useState<State>("ready");
  const headingRef = useRef<HTMLHeadingElement>(null);

  // Keep the token in memory only and take it out of the address bar and
  // history straight away.
  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const t = params.get("t") ?? "";
    token.current = t;
    if (t) window.history.replaceState(null, "", window.location.pathname);
    // eslint-disable-next-line react-hooks/set-state-in-effect -- the URL is only readable after mount
    else setState("missing");
  }, []);

  useEffect(() => {
    if (state === "done" || state === "invalid") headingRef.current?.focus();
  }, [state]);

  // A button, not an automatic POST: mail scanners that open links must not
  // be able to confirm on the applicant's behalf.
  async function confirm() {
    setState("busy");
    try {
      const res = await fetch(`${apiBase()}/v1/public/registrations/verify`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ token: token.current }),
      });
      if (res.ok) setState("done");
      else if (res.status === 400) setState("invalid");
      else setState("error");
    } catch {
      setState("error");
    }
  }

  if (state === "done") {
    return (
      <AuthShell title="Email confirmed">
        <div className="space-y-4" aria-live="polite">
          <h2 ref={headingRef} tabIndex={-1} className="flex items-center gap-2 text-lg font-semibold outline-none">
            <CheckCircle2 className="size-5 text-primary" aria-hidden /> Thanks, your email is confirmed
          </h2>
          <p className="text-sm">
            Your application is now with our team. We usually reply within one business day. If it&apos;s
            approved, you&apos;ll get an email with a link to set your password.
          </p>
          <Link href="/" className={cn(buttonVariants({ variant: "secondary" }), "w-full justify-center")}>
            Back to home
          </Link>
        </div>
      </AuthShell>
    );
  }

  if (state === "invalid" || state === "missing") {
    return (
      <AuthShell title="This link doesn't work">
        <div className="space-y-4" aria-live="polite">
          <h2 ref={headingRef} tabIndex={-1} className="text-lg font-semibold outline-none">
            The link is invalid, has expired, or was already used
          </h2>
          <p className="text-sm">
            Confirmation links work once and expire after 24 hours. If you&apos;ve already confirmed, there&apos;s
            nothing more to do. Otherwise, send the registration form again to get a new link.
          </p>
          <Link href="/register" className={cn(buttonVariants(), "w-full justify-center")}>
            Register your company
          </Link>
        </div>
      </AuthShell>
    );
  }

  return (
    <AuthShell title="Confirm your email" description="One last step before our team reviews your application.">
      <div className="space-y-4">
        {state === "error" ? (
          <Alert variant="destructive" role="alert">
            <AlertTitle>Something went wrong</AlertTitle>
            <AlertDescription>We couldn&apos;t confirm your email. Try again in a moment.</AlertDescription>
          </Alert>
        ) : null}
        <Button className="h-11 w-full" onClick={() => void confirm()} disabled={state === "busy"}>
          {state === "busy" ? <Loader2 className="size-4 animate-spin" aria-hidden /> : null}
          Confirm my email
        </Button>
      </div>
    </AuthShell>
  );
}
