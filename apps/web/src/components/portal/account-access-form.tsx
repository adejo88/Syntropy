"use client";

import { useState, type FormEvent } from "react";
import { ArrowLeft, Loader2, Lock, Phone, ShieldCheck } from "lucide-react";
import { accountWrite, type AccountContext } from "@/lib/customer-account";
import { isDefaultOrDarkAccent } from "@/components/portal/portal-chrome";
import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";

type Props = {
  slug: string;
  busy: boolean;
  run: (action: () => Promise<void>) => Promise<void>;
  refresh: () => Promise<void>;
  setNotice: (notice: string) => void;
  accent?: string;
};

export function AccountAccessForm({
  slug,
  busy,
  run,
  refresh,
  setNotice,
  context,
  accent,
}: Props & { context: AccountContext }) {
  const [mode, setMode] = useState<"login" | "register" | "recovery">("login");
  const [phone, setPhone] = useState("");
  const [password, setPassword] = useState("");
  const [recovery, setRecovery] = useState("");

  const isCustomAccent = Boolean(accent && !isDefaultOrDarkAccent(accent));

  function authenticate(e: FormEvent) {
    e.preventDefault();
    void run(async () => {
      if (mode === "recovery") {
        await accountWrite(slug, "/recovery/complete", {
          token: recovery.trim(),
          password,
        });
        setRecovery("");
        setMode("login");
        setNotice("Password reset. Sign in with your new password.");
      } else {
        await accountWrite(slug, `/${mode}`, { phone, password });
      }
      setPassword("");
      await refresh();
    });
  }

  return (
    <section className="w-full space-y-4">
      {/* Top Mode Segmented Controller */}
      {context.registration_enabled && mode !== "recovery" ? (
        <div className="grid grid-cols-2 gap-1 bg-muted/40 p-1 border border-border/60 rounded-none mb-1">
          <button
            type="button"
            onClick={() => {
              setMode("login");
              setPassword("");
            }}
            className={cn(
              "py-2 text-xs font-mono uppercase tracking-wider font-semibold transition-all rounded-none cursor-pointer text-center",
              mode === "login"
                ? "bg-card text-foreground shadow-xs border border-border/80 font-bold"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            Sign In
          </button>
          <button
            type="button"
            onClick={() => {
              setMode("register");
              setPassword("");
            }}
            className={cn(
              "py-2 text-xs font-mono uppercase tracking-wider font-semibold transition-all rounded-none cursor-pointer text-center",
              mode === "register"
                ? "bg-card text-foreground shadow-xs border border-border/80 font-bold"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            Create Account
          </button>
        </div>
      ) : mode === "recovery" ? (
        <div className="flex items-center justify-between pb-2 border-b border-border/60">
          <h3 className="text-xs font-mono font-bold uppercase tracking-wider text-foreground">
            Account Password Reset
          </h3>
          <button
            type="button"
            onClick={() => {
              setMode("login");
              setPassword("");
            }}
            className="inline-flex items-center gap-1 text-xs font-mono uppercase tracking-wider text-primary hover:underline cursor-pointer"
          >
            <ArrowLeft className="size-3" />
            <span>Back to Sign In</span>
          </button>
        </div>
      ) : (
        <div className="pb-1">
          <h3 className="text-xs font-mono font-bold uppercase tracking-wider text-muted-foreground">
            Sign In to Account
          </h3>
        </div>
      )}

      <form onSubmit={authenticate} className="space-y-4">
        {mode !== "recovery" ? (
          <div className="space-y-1.5">
            <label
              htmlFor="acc-phone"
              className="block text-xs font-mono font-semibold uppercase tracking-wide text-foreground"
            >
              Phone Number
            </label>
            <div className="relative">
              <input
                id="acc-phone"
                type="tel"
                autoComplete="username"
                inputMode="tel"
                value={phone}
                onChange={(e) => setPhone(e.target.value)}
                required
                maxLength={24}
                placeholder="08012345678"
                className="h-11 w-full rounded-none border border-border bg-background px-3 text-sm font-mono tracking-wider text-foreground outline-none transition-colors focus:border-primary focus:ring-1 focus:ring-primary placeholder:text-muted-foreground/60"
              />
            </div>
          </div>
        ) : (
          <div className="space-y-1.5">
            <label
              htmlFor="acc-recovery"
              className="block text-xs font-mono font-semibold uppercase tracking-wide text-foreground"
            >
              Support Reset Code
            </label>
            <input
              id="acc-recovery"
              autoComplete="off"
              value={recovery}
              onChange={(e) => setRecovery(e.target.value)}
              required
              placeholder="ENTER RESET CODE"
              className="h-11 w-full rounded-none border border-border bg-background px-3 text-sm font-mono tracking-wider uppercase text-foreground outline-none transition-colors focus:border-primary focus:ring-1 focus:ring-primary placeholder:text-muted-foreground/60"
            />
          </div>
        )}

        <div className="space-y-1.5">
          <div className="flex items-center justify-between">
            <label
              htmlFor="acc-pwd"
              className="block text-xs font-mono font-semibold uppercase tracking-wide text-foreground"
            >
              {mode === "login"
                ? "Password"
                : mode === "recovery"
                  ? "New Password"
                  : "Choose a Password"}
            </label>
            {mode === "login" && (
              <button
                type="button"
                onClick={() => {
                  setMode("recovery");
                  setPassword("");
                }}
                className="text-[11px] font-mono text-muted-foreground hover:text-foreground transition-colors cursor-pointer"
              >
                Forgot password?
              </button>
            )}
          </div>
          <input
            id="acc-pwd"
            type="password"
            autoComplete={mode === "login" ? "current-password" : "new-password"}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
            minLength={mode === "login" ? undefined : 15}
            placeholder={mode === "login" ? "••••••••" : "Min 15 characters"}
            aria-describedby={mode !== "login" ? "password-help" : undefined}
            className="h-11 w-full rounded-none border border-border bg-background px-3 text-sm font-mono tracking-wider text-foreground outline-none transition-colors focus:border-primary focus:ring-1 focus:ring-primary placeholder:text-muted-foreground/60"
          />
          {mode !== "login" && (
            <p id="password-help" className="text-[11px] font-mono text-muted-foreground leading-relaxed pt-0.5">
              Use 15–128 characters. A memorable passphrase works best.
            </p>
          )}
        </div>

        <button
          type="submit"
          disabled={busy}
          className={cn(
            buttonVariants({ variant: "default", size: "lg" }),
            "w-full rounded-none text-xs font-mono uppercase tracking-widest font-bold shadow-none cursor-pointer justify-center",
            !isCustomAccent && "bg-primary text-primary-foreground hover:bg-primary/90",
          )}
          style={isCustomAccent ? { backgroundColor: accent, color: "#ffffff" } : undefined}
        >
          {busy ? (
            <span className="inline-flex items-center gap-2">
              <Loader2 className="size-4 animate-spin" aria-hidden="true" />
              <span>Please wait…</span>
            </span>
          ) : mode === "register" ? (
            <span>Create Account</span>
          ) : mode === "recovery" ? (
            <span>Reset Password</span>
          ) : (
            <span>Sign In</span>
          )}
        </button>
      </form>

      {/* Helpful Policy Context */}
      {mode === "register" && (
        <div className="rounded-none border border-border/60 bg-muted/20 p-3 text-xs font-mono text-muted-foreground space-y-1">
          <div className="flex items-center gap-1.5 text-foreground font-semibold uppercase tracking-wider text-[11px]">
            <ShieldCheck className="size-3.5 text-primary" />
            <span>Privacy-First Account</span>
          </div>
          <p className="leading-relaxed">
            No email or SMS required. Your account holds purchased vouchers together and enables multi-device management.
          </p>
        </div>
      )}

      {mode === "recovery" && (
        <div className="rounded-none border border-border/60 bg-muted/20 p-3 text-xs font-mono text-muted-foreground space-y-1">
          <div className="flex items-center gap-1.5 text-foreground font-semibold uppercase tracking-wider text-[11px]">
            <Lock className="size-3.5 text-primary" />
            <span>Support Verification Required</span>
          </div>
          <p className="leading-relaxed">
            Contact hotspot counter support for an ownership verification code to reset your account credentials.
          </p>
        </div>
      )}
    </section>
  );
}
