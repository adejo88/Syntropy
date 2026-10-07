"use client";

import { useCallback, useEffect, useState } from "react";
import {
  Check,
  Copy,
  Loader2,
  Plus,
  RefreshCw,
  ShieldOff,
  Ticket,
} from "lucide-react";
import { toast } from "sonner";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import {
  listActivationCodes,
  mintActivationCodes,
  voidActivationCode,
  type ActivationCode,
} from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Input } from "@/components/ui/input";
import {
  Card,
  CardContent,
} from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";

function statusVariant(status: ActivationCode["status"]) {
  switch (status) {
    case "pending":
      return "default";
    case "redeemed":
      return "secondary";
    case "claimed":
      return "outline";
    case "voided":
      return "destructive";
    default:
      return "outline";
  }
}

function formatDate(iso?: string | null) {
  if (!iso) return "—";
  return new Date(iso).toLocaleString(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  });
}

export default function ActivationCodesPage() {
  const { token, logout, isPlatformAdmin } = useAdminSession();
  const [codes, setCodes] = useState<ActivationCode[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [mintOpen, setMintOpen] = useState(false);
  const [mintCount, setMintCount] = useState("1");
  const [mintDays, setMintDays] = useState("30");
  const [mintNote, setMintNote] = useState("");
  const [minting, setMinting] = useState(false);
  const [minted, setMinted] = useState<
    Array<{ id: string; code: string; expires_at: string }>
  >([]);
  const [copiedAll, setCopiedAll] = useState(false);
  const [voidingId, setVoidingId] = useState<string | null>(null);

  const load = useCallback(async () => {
    if (!token) return;
    setLoading(true);
    setError(null);
    try {
      const res = await listActivationCodes(token);
      setCodes(res.codes ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not load codes");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    if (!token) return;
    let ignore = false;
    listActivationCodes(token)
      .then((res) => {
        if (!ignore) {
          setCodes(res.codes ?? []);
          setLoading(false);
        }
      })
      .catch((e) => {
        if (!ignore) {
          setError(e instanceof Error ? e.message : "Could not load codes");
          setLoading(false);
        }
      });
    return () => {
      ignore = true;
    };
  }, [token]);

  async function handleMint() {
    if (!token) return;
    const count = Math.max(1, Math.min(50, parseInt(mintCount, 10) || 1));
    const days = Math.max(1, Math.min(365, parseInt(mintDays, 10) || 30));
    setMinting(true);
    try {
      const res = await mintActivationCodes(token, {
        count,
        expires_in_days: days,
        note: mintNote.trim() || undefined,
      });
      setMinted(res.codes ?? []);
      setMintOpen(false);
      setMintCount("1");
      setMintDays("30");
      setMintNote("");
      toast.success(`${res.codes?.length ?? 0} activation code(s) minted`);
      void load();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Could not mint codes");
    } finally {
      setMinting(false);
    }
  }

  async function handleCopyAll() {
    const text = minted.map((c) => c.code).join("\n");
    try {
      await navigator.clipboard.writeText(text);
      setCopiedAll(true);
      window.setTimeout(() => setCopiedAll(false), 2000);
    } catch {
      toast.error("Clipboard access was not permitted");
    }
  }

  async function handleVoid(id: string) {
    if (!token) return;
    try {
      await voidActivationCode(token, id);
      toast.success("Code voided");
      setVoidingId(null);
      void load();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Could not void code");
    }
  }

  if (!isPlatformAdmin) {
    return (
      <AdminShell title="Activation codes" onLogout={logout}>
        <Alert>
          <Ticket className="size-4" />
          <AlertTitle>Platform admin only</AlertTitle>
          <AlertDescription className="text-xs">
            Minting tenant activation codes requires a platform admin account.
            Sign in with the platform admin created during deployment.
          </AlertDescription>
        </Alert>
      </AdminShell>
    );
  }

  return (
    <AdminShell
      title="Activation codes"
      subtitle="Single-use codes that let a new customer self-provision at /get-started"
      onLogout={logout}
    >
      <div className="flex items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold">Tenant activation codes</h2>
          <p className="text-sm text-muted-foreground">
            Send a code to a new customer — they redeem it and choose their own
            password. Codes are shown once at mint time and stored hashed.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button variant="outline" size="sm" onClick={() => void load()}>
            <RefreshCw className="size-4" />
            Refresh
          </Button>
          <Button size="sm" onClick={() => setMintOpen(true)}>
            <Plus className="size-4" />
            Mint codes
          </Button>
        </div>
      </div>

      {error && (
        <Alert variant="destructive">
          <AlertDescription className="text-xs">{error}</AlertDescription>
        </Alert>
      )}

      <Card>
        <CardContent className="pt-6">
          {loading ? (
            <div className="flex justify-center py-10">
              <Loader2 className="size-6 animate-spin text-muted-foreground" />
            </div>
          ) : codes.length === 0 ? (
            <p className="py-10 text-center text-sm text-muted-foreground">
              No activation codes yet. Mint one to onboard your first customer.
            </p>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Code</TableHead>
                  <TableHead>Note</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Expires</TableHead>
                  <TableHead>Redeemed by</TableHead>
                  <TableHead className="w-10" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {codes.map((c) => (
                  <TableRow key={c.id}>
                    <TableCell className="font-mono text-xs">
                      {c.code_hint}
                    </TableCell>
                    <TableCell className="max-w-48 truncate text-xs text-muted-foreground">
                      {c.note || "—"}
                    </TableCell>
                    <TableCell>
                      <Badge
                        variant={statusVariant(c.status)}
                        className="uppercase"
                      >
                        {c.status}
                      </Badge>
                    </TableCell>
                    <TableCell className="text-xs">
                      {formatDate(c.expires_at)}
                    </TableCell>
                    <TableCell className="text-xs">
                      {c.redeemed_org || c.redeemed_email ? (
                        <span>
                          {c.redeemed_org || "—"}
                          {c.redeemed_email ? (
                            <span className="block text-muted-foreground">
                              {c.redeemed_email}
                            </span>
                          ) : null}
                          {c.redeemed_at ? (
                            <span className="block text-muted-foreground">
                              {formatDate(c.redeemed_at)}
                            </span>
                          ) : null}
                        </span>
                      ) : (
                        "—"
                      )}
                    </TableCell>
                    <TableCell>
                      {c.status === "pending" && (
                        <Button
                          variant="ghost"
                          size="sm"
                          className="text-muted-foreground hover:text-destructive"
                          onClick={() => setVoidingId(c.id)}
                        >
                          <ShieldOff className="size-4" />
                          Void
                        </Button>
                      )}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      {/* Mint dialog */}
      <Dialog open={mintOpen} onOpenChange={setMintOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Mint activation codes</DialogTitle>
            <DialogDescription>
              Each code works once. Full codes are shown only in the next step —
              store them where you send them from.
            </DialogDescription>
          </DialogHeader>
          <div className="grid gap-4 py-2">
            <div className="grid grid-cols-2 gap-4">
              <label className="space-y-1.5">
                <span className="text-sm font-medium">How many (1–50)</span>
                <Input
                  type="number"
                  min={1}
                  max={50}
                  value={mintCount}
                  onChange={(e) => setMintCount(e.target.value)}
                />
              </label>
              <label className="space-y-1.5">
                <span className="text-sm font-medium">Valid for (days)</span>
                <Input
                  type="number"
                  min={1}
                  max={365}
                  value={mintDays}
                  onChange={(e) => setMintDays(e.target.value)}
                />
              </label>
            </div>
            <label className="space-y-1.5">
              <span className="text-sm font-medium">
                Note (shown to the customer after they enter the code)
              </span>
              <Input
                placeholder="e.g. Salanium Technologies — onboarding"
                maxLength={200}
                value={mintNote}
                onChange={(e) => setMintNote(e.target.value)}
              />
            </label>
          </div>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setMintOpen(false)}
              disabled={minting}
            >
              Cancel
            </Button>
            <Button onClick={() => void handleMint()} disabled={minting}>
              {minting ? <Loader2 className="size-4 animate-spin" /> : null}
              Mint
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Minted codes — shown once */}
      <Dialog open={minted.length > 0} onOpenChange={(o) => !o && setMinted([])}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Your new activation codes</DialogTitle>
            <DialogDescription>
              Copy them now — these full codes are never shown again. Only a
              masked hint is kept on the server.
            </DialogDescription>
          </DialogHeader>
          <div className="max-h-72 space-y-2 overflow-y-auto rounded-md border bg-muted/30 p-3">
            {minted.map((c) => (
              <div
                key={c.id}
                className="flex items-center justify-between gap-2"
              >
                <code className="font-mono text-sm">{c.code}</code>
                <span className="text-xs text-muted-foreground">
                  expires {formatDate(c.expires_at)}
                </span>
              </div>
            ))}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setMinted([])}>
              Done
            </Button>
            <Button onClick={() => void handleCopyAll()}>
              {copiedAll ? (
                <Check className="size-4" />
              ) : (
                <Copy className="size-4" />
              )}
              {copiedAll ? "Copied" : "Copy all"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Void confirm */}
      <Dialog
        open={voidingId !== null}
        onOpenChange={(o) => !o && setVoidingId(null)}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Void this activation code?</DialogTitle>
            <DialogDescription>
              A voided code can no longer be redeemed. Only unused codes can be
              voided.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setVoidingId(null)}>
              Cancel
            </Button>
            <Button
              variant="destructive"
              onClick={() => voidingId && void handleVoid(voidingId)}
            >
              <ShieldOff className="size-4" />
              Void code
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </AdminShell>
  );
}
