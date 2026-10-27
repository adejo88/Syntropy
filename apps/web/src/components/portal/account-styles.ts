import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";

export const button = cn(
  buttonVariants({ variant: "default", size: "lg" }),
  "w-full rounded-none text-xs font-mono uppercase tracking-widest font-bold shadow-none cursor-pointer bg-primary text-primary-foreground hover:bg-primary/90",
);

export const secondary = cn(
  buttonVariants({ variant: "outline", size: "default" }),
  "rounded-none text-xs font-mono uppercase tracking-wider font-semibold border-border/80 bg-card hover:bg-muted/40 cursor-pointer",
);

export const input =
  "h-11 w-full rounded-none border border-border bg-background px-3 text-sm font-mono tracking-wider text-foreground outline-none transition-colors focus:border-primary focus:ring-1 focus:ring-primary placeholder:text-muted-foreground/60";

export const panel =
  "space-y-4 rounded-none border border-border/80 bg-card p-4 sm:p-5 shadow-none";
