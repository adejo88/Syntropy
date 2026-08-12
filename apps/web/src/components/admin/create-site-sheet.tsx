"use client";

import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Building2, Loader2, Plus } from "lucide-react";
import { authFetch } from "@/lib/api";
import { siteSchema, type SiteValues } from "@/lib/validation/site";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { Input } from "@/components/ui/input";
import { Alert, AlertDescription } from "@/components/ui/alert";
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form";

const formInputStyle =
  "h-10 rounded-none border-0 border-b border-border/60 bg-transparent px-0 text-sm text-foreground placeholder:text-muted-foreground/50 focus-visible:border-b-primary focus-visible:ring-0 focus-visible:ring-offset-0 focus:outline-none shadow-none";

export function CreateSiteSheet({
  token,
  onSuccess,
}: {
  token: string;
  onSuccess: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [apiError, setApiError] = useState<string | null>(null);
  const form = useForm<SiteValues>({
    resolver: zodResolver(siteSchema),
    defaultValues: { name: "", timezone: "Africa/Lagos" },
  });

  const handleSubmit = async (values: SiteValues) => {
    setApiError(null);
    try {
      const res = await authFetch("/v1/sites", token, {
        method: "POST",
        body: JSON.stringify(values),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setApiError(
          body.error?.message ||
            body.message ||
            `Failed to create site (${res.status})`,
        );
        return;
      }

      form.reset({ name: "", timezone: "Africa/Lagos" });
      setOpen(false);
      onSuccess();
    } catch {
      setApiError("Network error. Could not reach Syntropy API.");
    }
  };

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger>
        <Button size="sm">
          <Plus className="size-4" />
          Add Site
        </Button>
      </SheetTrigger>
      <SheetContent
        side="right"
        className="flex w-full flex-col justify-between border-l border-border bg-background p-8 sm:max-w-md"
      >
        <Form {...form}>
          <form
            onSubmit={form.handleSubmit(handleSubmit)}
            className="flex h-full flex-col justify-between space-y-6"
          >
            <div className="space-y-6">
              <SheetHeader className="space-y-2 border-b border-border/40 p-0 pb-5 text-left">
                <div className="flex items-center gap-3">
                  <div className="rounded-lg bg-primary/10 p-2 text-primary">
                    <Building2 className="size-5" />
                  </div>
                  <div>
                    <SheetTitle className="text-base font-bold tracking-wider text-foreground uppercase">
                      ADD PHYSICAL SITE
                    </SheetTitle>
                    <SheetDescription className="text-xs text-muted-foreground">
                      Create a new physical or logical location for your hotspot
                      router fleet.
                    </SheetDescription>
                  </div>
                </div>
              </SheetHeader>

              {apiError && (
                <Alert variant="destructive">
                  <AlertDescription className="text-xs">{apiError}</AlertDescription>
                </Alert>
              )}

              <div className="space-y-6 pt-2">
                <FormField
                  control={form.control}
                  name="name"
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>
                        SITE NAME <span className="text-destructive">*</span>
                      </FormLabel>
                      <FormControl>
                        <Input
                          placeholder="e.g. Campus Main Gate, Hostel Block A"
                          className={formInputStyle}
                          {...field}
                        />
                      </FormControl>
                      <FormDescription>
                        Enter a clear name to identify this location in reporting
                        and router mapping.
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <FormField
                  control={form.control}
                  name="timezone"
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>
                        TIMEZONE <span className="text-destructive">*</span>
                      </FormLabel>
                      <FormControl>
                        <Input
                          placeholder="Africa/Lagos"
                          className={formInputStyle}
                          {...field}
                        />
                      </FormControl>
                      <FormDescription>
                        IANA timezone string used for midnight resetting and daily
                        revenue aggregation.
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </div>
            </div>

            <div className="mt-auto grid w-full grid-cols-2 gap-3.5 border-t border-border/40 pt-6">
              <Button
                type="button"
                variant="secondary"
                onClick={() => setOpen(false)}
                className="h-11 w-full text-xs font-semibold tracking-wider uppercase"
              >
                DISCARD
              </Button>
              <Button
                type="submit"
                disabled={form.formState.isSubmitting}
                className="h-11 w-full text-xs font-semibold tracking-wider uppercase"
              >
                {form.formState.isSubmitting && (
                  <Loader2 className="size-4 animate-spin" />
                )}
                {form.formState.isSubmitting ? "SAVING..." : "SAVE SITE"}
              </Button>
            </div>
          </form>
        </Form>
      </SheetContent>
    </Sheet>
  );
}
