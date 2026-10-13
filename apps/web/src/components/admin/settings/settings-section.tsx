"use client";

import type { ReactNode } from "react";
import { Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";

export function SettingsSection({
  title,
  description,
  scope = "Organization-wide",
  children,
}: {
  title: string;
  description: string;
  scope?: string;
  children: ReactNode;
}) {
  return (
    <section className="space-y-6">
      <header className="space-y-2 border-b pb-6">
        <p className="text-xs font-medium text-muted-foreground">{scope}</p>
        <h2
          id="settings-heading"
          tabIndex={-1}
          className="font-heading text-2xl font-semibold tracking-wider uppercase outline-none"
        >
          {title}
        </h2>
        <p className="max-w-2xl text-sm leading-relaxed text-muted-foreground">
          {description}
        </p>
      </header>
      {children}
    </section>
  );
}

export function SettingsSaveBar({
  dirty,
  saving,
  onDiscard,
  label = "Save changes",
  error,
  saved,
}: {
  dirty: boolean;
  saving: boolean;
  onDiscard: () => void;
  label?: string;
  error?: string | null;
  saved?: boolean;
}) {
  return (
    <div className="sticky bottom-0 z-10 space-y-3 border-t bg-background/95 py-4 pb-[max(1rem,env(safe-area-inset-bottom))] backdrop-blur-sm">
      {error && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p role="status" className="text-sm text-muted-foreground">
          {saving
            ? "Saving…"
            : dirty
              ? "Unsaved changes"
              : saved
                ? "Changes saved"
                : "No unsaved changes"}
        </p>
        <div className="flex gap-2">
          <Button
            type="button"
            variant="outline"
            disabled={!dirty || saving}
            onClick={onDiscard}
          >
            Discard
          </Button>
          <Button type="submit" disabled={!dirty || saving}>
            {saving && <Loader2 className="size-4 animate-spin" />}
            {saving ? "Saving…" : label}
          </Button>
        </div>
      </div>
    </div>
  );
}

export function SettingsLoadState({
  loading,
  error,
  retry,
}: {
  loading: boolean;
  error: string | null;
  retry: () => void;
}) {
  if (loading)
    return (
      <div aria-busy="true" aria-label="Loading settings" className="space-y-4">
        <Skeleton className="h-16 w-2/3" />
        <Skeleton className="h-48 w-full" />
      </div>
    );
  if (error)
    return (
      <Alert variant="destructive">
        <AlertDescription className="flex flex-wrap items-center justify-between gap-3">
          {error}
          <Button variant="outline" onClick={retry}>
            Try again
          </Button>
        </AlertDescription>
      </Alert>
    );
  return null;
}
