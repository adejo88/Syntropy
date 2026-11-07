"use client";

import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import {
  Ban,
  Check,
  Copy,
  KeyRound,
  Plus,
  RefreshCw,
  Search,
  ShieldAlert,
  Sparkles,
} from "lucide-react";
import { AdminShell } from "@/components/admin/admin-shell";
import { PlatformGuard } from "@/components/admin/platform-guard";
import { useAdminSession } from "@/components/admin/use-admin-session";
import {
  authFailed,
  formatWhen,
  listActivationCodes,
  message,
  mintActivationCodes,
  voidActivationCode,
  type ActivationCodeRow,
} from "@/lib/platform-api";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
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
import { Skeleton } from "@/components/ui/skeleton";

type FilterStatus = "all" | "pending" | "redeemed" | "voided";

export default function PlatformActivationCodesPage() {
  const { token, logout } = useAdminSession();

  return (
    <PlatformGuard>
      <AdminShell
        title="Activation Codes"
        subtitle="Mint and govern invite codes for tenant workspace onboarding"
        onLogout={logout}
      >
        <ActivationCodesContent
          token={token ?? ""}
          onForbidden={() => logout("Session expired or unauthorized")}
        />
      </AdminShell>
    </PlatformGuard>
  );
}

function ActivationCodesContent({
  token,
  onForbidden,
}: {
  token: string;
  onForbidden: () => void;
}) {
  const [codes, setCodes] = useState<ActivationCodeRow[] | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  // Modals
  const [mintOpen, setMintOpen] = useState(false);
  const [revealOpen, setRevealOpen] = useState(false);
  const [voidConfirmId, setVoidConfirmId] = useState<string | null>(null);

  // Mint Form State
  const [mintCount, setMintCount] = useState(1);
  const [mintDays, setMintDays] = useState(30);
  const [mintNote, setMintNote] = useState("");

  // Minted Codes Reveal State
  const [mintedCodes, setMintedCodes] = useState<
    Array<{ id: string; code: string; expires_at: string }>
  >([]);
  const [copiedAll, setCopiedAll] = useState(false);
  const [copiedCodeId, setCopiedCodeId] = useState<string | null>(null);

  // Filters
  const [statusFilter, setStatusFilter] = useState<FilterStatus>("all");
  const [search, setSearch] = useState("");

  const loadCodes = useCallback(
    async (isRefresh = false) => {
      if (!token) return;
      if (isRefresh) setRefreshing(true);
      else setLoading(true);
      setError(null);
      try {
        const rows = await listActivationCodes(token);
        setCodes(rows);
      } catch (err) {
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load activation codes."));
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [token, onForbidden],
  );

  useEffect(() => {
    const t = window.setTimeout(() => {
      void loadCodes(false);
    }, 0);
    return () => window.clearTimeout(t);
  }, [loadCodes]);

  async function handleMintSubmit(e: FormEvent) {
    e.preventDefault();
    if (!token) return;
    setBusy(true);
    setError(null);
    try {
      const created = await mintActivationCodes(
        {
          count: mintCount,
          expires_in_days: mintDays,
          note: mintNote.trim() || undefined,
        },
        token,
      );
      setMintedCodes(created);
      setMintOpen(false);
      setRevealOpen(true);
      setMintCount(1);
      setMintDays(30);
      setMintNote("");
      await loadCodes(false);
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not mint activation codes."));
    } finally {
      setBusy(false);
    }
  }

  async function handleConfirmVoid(id: string) {
    if (!token) return;
    setBusy(true);
    setError(null);
    try {
      await voidActivationCode(id, token);
      setVoidConfirmId(null);
      await loadCodes(false);
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not void activation code."));
    } finally {
      setBusy(false);
    }
  }

  const copyCode = (id: string, text: string) => {
    navigator.clipboard.writeText(text);
    setCopiedCodeId(id);
    setTimeout(() => setCopiedCodeId(null), 2000);
  };

  const copyAllMinted = () => {
    const text = mintedCodes.map((c) => c.code).join("\n");
    navigator.clipboard.writeText(text);
    setCopiedAll(true);
    setTimeout(() => setCopiedAll(false), 2000);
  };

  const filteredCodes = useMemo(() => {
    if (!codes) return [];
    return codes.filter((c) => {
      const matchesSearch =
        search === "" ||
        c.code_hint.toLowerCase().includes(search.toLowerCase()) ||
        (c.note && c.note.toLowerCase().includes(search.toLowerCase())) ||
        (c.redeemed_email &&
          c.redeemed_email.toLowerCase().includes(search.toLowerCase()));

      const matchesStatus =
        statusFilter === "all" || c.status.toLowerCase() === statusFilter;

      return matchesSearch && matchesStatus;
    });
  }, [codes, search, statusFilter]);

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h2 className="text-xl font-semibold tracking-tight uppercase">
            Tenant Activation Codes
          </h2>
          <p className="mt-1 text-xs text-muted-foreground max-w-2xl">
            Controlled onboarding tokens. Each code authorizes one new company
            to complete signup and provision initial hardware.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => void loadCodes(true)}
            disabled={loading || refreshing}
            className="h-9 px-3 gap-1.5"
          >
            <RefreshCw
              className={`size-3.5 ${refreshing ? "animate-spin" : ""}`}
            />
            <span>Refresh</span>
          </Button>
          <Button
            size="sm"
            onClick={() => setMintOpen(true)}
            className="h-9 px-3 gap-1.5 uppercase font-semibold text-xs tracking-wider"
          >
            <Plus className="size-3.5" />
            <span>Mint Codes</span>
          </Button>
        </div>
      </div>

      {error ? (
        <Alert variant="destructive">
          <ShieldAlert className="size-4" />
          <AlertTitle>Operation Notice</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}

      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between border-b border-border pb-4">
        <div className="relative flex-1 max-w-md">
          <Search className="absolute left-0 top-1/2 -translate-y-1/2 size-4 text-muted-foreground pointer-events-none" />
          <input
            type="text"
            placeholder="Search by code hint, note, or redeemed email…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="w-full border-0 border-b border-input bg-transparent pl-7 pr-3 py-1.5 text-sm placeholder:text-muted-foreground outline-none transition-colors focus:border-b-primary focus-visible:outline-none"
          />
        </div>

        <div className="flex items-center gap-1">
          {(
            [
              { id: "all", label: "All" },
              { id: "pending", label: "Pending" },
              { id: "redeemed", label: "Redeemed" },
              { id: "voided", label: "Voided" },
            ] as const
          ).map((tab) => {
            const active = statusFilter === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => setStatusFilter(tab.id)}
                className={`px-3 py-1 text-xs font-semibold uppercase tracking-wider transition-colors rounded-none border ${
                  active
                    ? "border-primary bg-primary/10 text-primary"
                    : "border-transparent text-muted-foreground hover:text-foreground hover:bg-muted/40"
                }`}
              >
                {tab.label}
              </button>
            );
          })}
        </div>
      </div>

      {loading && !codes ? (
        <div className="border border-border bg-card p-6 space-y-4">
          <Skeleton className="h-6 w-1/3" />
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </div>
      ) : null}

      {!loading && codes && filteredCodes.length === 0 ? (
        <div className="border border-border bg-card p-12 text-center space-y-3">
          <KeyRound className="mx-auto size-8 text-muted-foreground" />
          <p className="text-sm font-medium text-foreground">
            No activation codes found
          </p>
          <p className="text-xs text-muted-foreground max-w-sm mx-auto">
            {search || statusFilter !== "all"
              ? "No codes match the current filter query."
              : "No activation codes have been minted yet. Click 'Mint Codes' to issue tokens."}
          </p>
        </div>
      ) : null}

      {!loading && codes && filteredCodes.length > 0 ? (
        <div className="border border-border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Code Hint</TableHead>
                <TableHead>Status</TableHead>
                <TableHead>Expiry</TableHead>
                <TableHead>Note / Purpose</TableHead>
                <TableHead>Redeemed Details</TableHead>
                <TableHead className="text-right">Action</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filteredCodes.map((code) => {
                const isPending = code.status === "pending";
                const isRedeemed = code.status === "redeemed";

                return (
                  <TableRow key={code.id}>
                    <TableCell className="font-mono font-semibold">
                      {code.code_hint}
                    </TableCell>

                    <TableCell>
                      <Badge
                        variant="outline"
                        className={
                          isPending
                            ? "border-primary/40 text-primary font-mono text-[10px]"
                            : isRedeemed
                              ? "border-emerald-500/40 text-emerald-600 font-mono text-[10px]"
                              : "border-muted-foreground/30 text-muted-foreground font-mono text-[10px]"
                        }
                      >
                        {code.status}
                      </Badge>
                    </TableCell>

                    <TableCell className="font-mono text-xs text-muted-foreground">
                      {formatWhen(code.expires_at)}
                    </TableCell>

                    <TableCell className="text-xs text-muted-foreground">
                      {code.note || "—"}
                    </TableCell>

                    <TableCell className="text-xs">
                      {isRedeemed ? (
                        <div className="font-mono">
                          <span className="text-foreground">
                            {code.redeemed_email || "Account created"}
                          </span>
                          {code.redeemed_at && (
                            <span className="block text-[10px] text-muted-foreground">
                              {formatWhen(code.redeemed_at)}
                            </span>
                          )}
                        </div>
                      ) : (
                        <span className="text-muted-foreground">—</span>
                      )}
                    </TableCell>

                    <TableCell className="text-right">
                      {isPending ? (
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => setVoidConfirmId(code.id)}
                          className="h-8 px-2 text-xs text-destructive hover:bg-destructive/10"
                          title="Void code"
                        >
                          <Ban className="size-3.5 mr-1" />
                          <span>Void</span>
                        </Button>
                      ) : (
                        <span className="text-muted-foreground text-xs">—</span>
                      )}
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </div>
      ) : null}

      {/* Mint Codes Modal */}
      <Dialog open={mintOpen} onOpenChange={setMintOpen}>
        <DialogContent>
          <form onSubmit={(e) => void handleMintSubmit(e)}>
            <DialogHeader>
              <DialogTitle className="uppercase font-semibold tracking-wider flex items-center gap-2">
                <Sparkles className="size-4 text-primary" />
                <span>Mint Activation Codes</span>
              </DialogTitle>
              <DialogDescription className="text-xs leading-relaxed pt-2">
                Generate a batch of high-entropy activation codes. Once minted,
                full plaintext codes are displayed once and never stored.
              </DialogDescription>
            </DialogHeader>

            <div className="space-y-4 py-4">
              <div>
                <label className="block text-xs font-semibold uppercase tracking-wider text-muted-foreground mb-1.5">
                  Number of codes (1 &ndash; 50)
                </label>
                <input
                  type="number"
                  min={1}
                  max={50}
                  value={mintCount}
                  onChange={(e) => setMintCount(Number(e.target.value))}
                  required
                  className="w-full border border-input bg-transparent px-3 py-2 text-sm outline-none focus:border-primary font-mono"
                />
              </div>

              <div>
                <label className="block text-xs font-semibold uppercase tracking-wider text-muted-foreground mb-1.5">
                  Valid for (Days)
                </label>
                <input
                  type="number"
                  min={1}
                  max={365}
                  value={mintDays}
                  onChange={(e) => setMintDays(Number(e.target.value))}
                  required
                  className="w-full border border-input bg-transparent px-3 py-2 text-sm outline-none focus:border-primary font-mono"
                />
              </div>

              <div>
                <label className="block text-xs font-semibold uppercase tracking-wider text-muted-foreground mb-1.5">
                  Optional Note / Reference
                </label>
                <input
                  type="text"
                  placeholder="e.g. Abuja WISP partner pilot"
                  value={mintNote}
                  onChange={(e) => setMintNote(e.target.value)}
                  className="w-full border border-input bg-transparent px-3 py-2 text-sm placeholder:text-muted-foreground outline-none focus:border-primary"
                />
              </div>
            </div>

            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => setMintOpen(false)}
              >
                Cancel
              </Button>
              <Button
                type="submit"
                size="sm"
                disabled={busy}
                className="uppercase tracking-wider font-semibold text-xs"
              >
                {busy ? "Minting…" : "Mint Batch"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      {/* Minted Codes Reveal Modal */}
      <Dialog open={revealOpen} onOpenChange={setRevealOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle className="uppercase font-semibold tracking-wider flex items-center gap-2">
              <KeyRound className="size-4 text-emerald-500" />
              <span>Newly Minted Codes</span>
            </DialogTitle>
            <DialogDescription className="text-xs leading-relaxed pt-1 text-amber-500">
              Copy these codes now. Full keys are cryptographically peppered on
              the server and cannot be viewed again.
            </DialogDescription>
          </DialogHeader>

          <div className="space-y-2 py-3 max-h-60 overflow-y-auto">
            {mintedCodes.map((item) => (
              <div
                key={item.id}
                className="flex items-center justify-between p-2.5 border border-border bg-muted/40 font-mono text-sm"
              >
                <span className="font-semibold text-foreground tracking-wide">
                  {item.code}
                </span>
                <button
                  type="button"
                  onClick={() => copyCode(item.id, item.code)}
                  className="p-1 text-muted-foreground hover:text-foreground transition-colors"
                  title="Copy code"
                >
                  {copiedCodeId === item.id ? (
                    <Check className="size-4 text-emerald-500" />
                  ) : (
                    <Copy className="size-4" />
                  )}
                </button>
              </div>
            ))}
          </div>

          <DialogFooter className="flex-col sm:flex-row gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={copyAllMinted}
              className="gap-1.5 text-xs uppercase"
            >
              {copiedAll ? (
                <Check className="size-3.5 text-emerald-500" />
              ) : (
                <Copy className="size-3.5" />
              )}
              <span>{copiedAll ? "Copied All!" : "Copy All Codes"}</span>
            </Button>
            <Button
              type="button"
              size="sm"
              onClick={() => setRevealOpen(false)}
              className="uppercase tracking-wider text-xs"
            >
              Done
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Void Confirmation Modal */}
      <Dialog
        open={voidConfirmId !== null}
        onOpenChange={(open) => !open && setVoidConfirmId(null)}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle className="uppercase font-semibold tracking-wider text-destructive">
              Confirm Void Activation Code
            </DialogTitle>
            <DialogDescription className="text-xs leading-relaxed pt-2">
              Voiding this code immediately revokes its redemption rights.
              Prospective operators will not be able to use it during onboarding.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              variant="outline"
              size="sm"
              onClick={() => setVoidConfirmId(null)}
            >
              Cancel
            </Button>
            <Button
              variant="destructive"
              size="sm"
              disabled={busy}
              onClick={() => {
                if (voidConfirmId) void handleConfirmVoid(voidConfirmId);
              }}
            >
              {busy ? "Voiding…" : "Void Code"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
