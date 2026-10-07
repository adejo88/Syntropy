"use client";

import { useState } from "react";
import { Loader2 } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Button } from "@/components/ui/button";
import type { RouterAction } from "@/lib/router-actions";

// UI-10/UI-13: the single confirmation primitive for router management.
// Class C actions show an impact statement; class D additionally requires
// typing the router name (the irreversible-op pattern). Retires
// window.confirm from management surfaces.

export function ConfirmActionDialog({
  open,
  onOpenChange,
  action,
  routerName,
  busy = false,
  confirmLabel,
  onConfirm,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  action: RouterAction;
  routerName: string;
  busy?: boolean;
  confirmLabel?: string;
  onConfirm: () => void;
}) {
  const [typed, setTyped] = useState("");
  const typedOk =
    action.confirm !== "typed" ||
    typed.trim().toLowerCase() === routerName.trim().toLowerCase();

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen) setTyped("");
    onOpenChange(nextOpen);
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>
            {confirmLabel ?? action.label} — {routerName}
          </DialogTitle>
          <DialogDescription>{action.impact}</DialogDescription>
        </DialogHeader>

        {action.confirm === "typed" ? (
          <div className="space-y-2">
            <Label htmlFor="confirm-router-name" className="text-xs font-medium">
              Type{" "}
              <span className="font-mono text-foreground">{routerName}</span> to
              confirm
            </Label>
            <Input
              id="confirm-router-name"
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
              placeholder={routerName}
              autoComplete="off"
              autoFocus
            />
          </div>
        ) : null}

        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
          >
            Cancel
          </Button>
          <Button
            type="button"
            variant={action.safetyClass === "D" ? "destructive" : "default"}
            disabled={busy || !typedOk}
            onClick={onConfirm}
          >
            {busy ? <Loader2 className="size-4 animate-spin" /> : null}
            {confirmLabel ?? action.label}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
