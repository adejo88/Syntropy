"use client";

import { useState } from "react";
import { ChevronDown, Download, KeyRound, Loader2, Trash2 } from "lucide-react";
import { accountWrite, accountPath } from "@/lib/customer-account";
import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";

type Props = {
  slug: string;
  busy: boolean;
  run: (action: () => Promise<void>) => Promise<void>;
  refresh: () => Promise<void>;
  setNotice: (notice: string) => void;
};

export function AccountPrivacy({ slug, busy, run, refresh, setNotice }: Props) {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");

  async function reauthenticate() {
    await accountWrite(slug, "/reauth", { current_password: current });
    setCurrent("");
  }

  return (
    <details className="group rounded-none border border-border/80 bg-card p-4 sm:p-5 shadow-none transition-all">
      <summary className="flex cursor-pointer items-center justify-between text-xs font-mono font-bold uppercase tracking-wider text-foreground select-none list-none [&::-webkit-details-marker]:hidden">
        <span className="flex items-center gap-2">
          <KeyRound className="size-4 text-primary" aria-hidden="true" />
          <span>Security &amp; Data Privacy</span>
        </span>
        <ChevronDown className="size-4 text-muted-foreground transition-transform group-open:rotate-180" />
      </summary>

      <div className="pt-4 space-y-4">
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            void run(async () => {
              await accountWrite(slug, "/password", {
                current_password: current,
                new_password: next,
              });
              setCurrent("");
              setNext("");
              await refresh();
              setNotice("Password changed. Sign in again on each browser.");
            });
          }}
        >
          <div className="space-y-1.5">
            <label
              htmlFor="curr-pwd"
              className="block text-xs font-mono font-semibold uppercase tracking-wider text-foreground"
            >
              Current Password
            </label>
            <input
              id="curr-pwd"
              type="password"
              autoComplete="current-password"
              required
              value={current}
              onChange={(e) => setCurrent(e.target.value)}
              placeholder="••••••••"
              className="h-11 w-full rounded-none border border-border bg-background px-3 text-sm font-mono tracking-wider text-foreground outline-none transition-colors focus:border-primary focus:ring-1 focus:ring-primary placeholder:text-muted-foreground/60"
            />
          </div>

          <div className="space-y-1.5">
            <label
              htmlFor="new-pwd"
              className="block text-xs font-mono font-semibold uppercase tracking-wider text-foreground"
            >
              New Password (15–128 characters)
            </label>
            <input
              id="new-pwd"
              type="password"
              autoComplete="new-password"
              required
              minLength={15}
              value={next}
              onChange={(e) => setNext(e.target.value)}
              placeholder="Min 15 characters"
              className="h-11 w-full rounded-none border border-border bg-background px-3 text-sm font-mono tracking-wider text-foreground outline-none transition-colors focus:border-primary focus:ring-1 focus:ring-primary placeholder:text-muted-foreground/60"
            />
          </div>

          <button
            type="submit"
            disabled={busy || !current || !next}
            className={cn(
              buttonVariants({ variant: "default", size: "default" }),
              "w-full rounded-none text-xs font-mono uppercase tracking-widest font-bold shadow-none cursor-pointer justify-center h-11 bg-primary text-primary-foreground hover:bg-primary/90",
            )}
          >
            {busy ? (
              <span className="inline-flex items-center gap-2">
                <Loader2 className="size-4 animate-spin" aria-hidden="true" />
                <span>Updating Password…</span>
              </span>
            ) : (
              <span>Update Password</span>
            )}
          </button>
        </form>

        <div className="rounded-none border border-border/60 bg-muted/20 p-3 text-xs font-mono text-muted-foreground space-y-1 leading-relaxed">
          <p>
            Enter your current password above to export your GDPR/NDPA records or permanently close your account.
          </p>
        </div>

        <div className="flex flex-col sm:flex-row gap-2 pt-1">
          <button
            type="button"
            className={cn(
              buttonVariants({ variant: "outline", size: "default" }),
              "flex-1 rounded-none text-xs font-mono uppercase tracking-wider font-semibold border-border/80 bg-card hover:bg-muted/40 cursor-pointer h-10 gap-1.5 justify-center",
            )}
            disabled={busy || !current}
            onClick={() =>
              void run(async () => {
                await reauthenticate();
                window.location.assign(accountPath(slug, "/export"));
              })
            }
          >
            <Download className="size-3.5" aria-hidden="true" />
            <span>Export My Data</span>
          </button>

          <button
            type="button"
            className={cn(
              buttonVariants({ variant: "outline", size: "default" }),
              "flex-1 rounded-none text-xs font-mono uppercase tracking-wider font-semibold border-destructive/40 text-destructive hover:bg-destructive/10 cursor-pointer h-10 gap-1.5 justify-center",
            )}
            disabled={busy || !current}
            onClick={() =>
              void run(async () => {
                await reauthenticate();
                await accountWrite(slug, "/closure");
                await refresh();
                setNotice("Your account has been closed.");
              })
            }
          >
            <Trash2 className="size-3.5" aria-hidden="true" />
            <span>Close Account</span>
          </button>
        </div>
      </div>
    </details>
  );
}
