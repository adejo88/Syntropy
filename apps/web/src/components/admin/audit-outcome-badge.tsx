import { CircleCheck, CircleX, ShieldAlert } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { cn } from "@/lib/utils";

export function AuditOutcomeBadge({
  outcome = "success",
}: {
  outcome?: string;
}) {
  const Icon =
    outcome === "failure"
      ? CircleX
      : outcome === "denied"
        ? ShieldAlert
        : CircleCheck;
  return (
    <Badge
      variant={outcome === "failure" ? "destructive" : "outline"}
      className={cn(
        outcome === "success" && "text-success",
        outcome === "denied" && "text-amber-700 dark:text-amber-400",
      )}
    >
      <Icon aria-hidden="true" />
      {outcome === "failure" ? "Failed" : outcome}
    </Badge>
  );
}
