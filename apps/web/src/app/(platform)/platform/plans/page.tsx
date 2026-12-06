"use client";

import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import {
  CreditCard,
  Edit2,
  Layers,
  Network,
  Plus,
  Power,
  RefreshCw,
  Search,
  Server,
  ShieldAlert,
  Trash2,
} from "lucide-react";
import { toast } from "sonner";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import {
  authFailed,
  createPlan,
  deletePlan,
  formatKobo,
  listPlans,
  message,
  updatePlan,
  type CreatePlanPayload,
  type PlanRow,
  type UpdatePlanPayload,
} from "@/lib/platform-api";
import { formatNaira } from "@/lib/platform-api";
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";

export default function PlatformPlansPage() {
  const { token, logout } = usePlatformSession();

  return (
      <PlatformShell
        title="Platform Plans"
        subtitle="Configure and manage subscription tiers, hardware quotas, and pricing"
        onLogout={logout}
      >
        <PlansContent
          token={token ?? ""}
          onForbidden={() => logout("Session expired or unauthorized")}
        />
      </PlatformShell>
  );
}

type FilterTab = "all" | "active" | "archived";

function PlansContent({
  token,
  onForbidden,
}: {
  token: string;
  onForbidden: () => void;
}) {
  const [plans, setPlans] = useState<PlanRow[] | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Filters
  const [tab, setTab] = useState<FilterTab>("all");
  const [search, setSearch] = useState("");

  // Modals state
  const [createOpen, setCreateOpen] = useState(false);
  const [editTarget, setEditTarget] = useState<PlanRow | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<PlanRow | null>(null);
  const [toggleTarget, setToggleTarget] = useState<PlanRow | null>(null);

  // Form states
  const [createLoading, setCreateLoading] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);
  const [createForm, setCreateForm] = useState({
    code: "",
    amountNaira: "25000",
    maxSites: "1",
    maxRouters: "2",
    active: true,
  });

  const [editLoading, setEditLoading] = useState(false);
  const [editError, setEditError] = useState<string | null>(null);
  const [editForm, setEditForm] = useState({
    amountNaira: "",
    maxSites: "",
    maxRouters: "",
    active: true,
  });

  const [actionLoading, setActionLoading] = useState(false);

  const fetchPlans = useCallback(
    (isRefresh = false) => {
      if (!token) return;
      if (isRefresh) setRefreshing(true);
      else setLoading(true);
      setError(null);

      listPlans(token)
        .then((rows) => {
          setPlans(rows);
          setLoading(false);
          setRefreshing(false);
        })
        .catch((err: unknown) => {
          setLoading(false);
          setRefreshing(false);
          if (authFailed(err)) {
            onForbidden();
            return;
          }
          setError(message(err, "Could not load plans."));
        });
    },
    [token, onForbidden],
  );

  useEffect(() => {
    const t = window.setTimeout(() => {
      fetchPlans(false);
    }, 0);
    return () => window.clearTimeout(t);
  }, [fetchPlans]);

  // Derived filtered plans
  const filteredPlans = useMemo(() => {
    if (!plans) return [];
    return plans.filter((p) => {
      if (tab === "active" && !p.active) return false;
      if (tab === "archived" && p.active) return false;
      if (search.trim()) {
        const query = search.trim().toLowerCase();
        if (!p.code.toLowerCase().includes(query)) return false;
      }
      return true;
    });
  }, [plans, tab, search]);

  // Metric counts
  const stats = useMemo(() => {
    if (!plans) return { total: 0, active: 0, archived: 0, minNaira: 0, maxNaira: 0 };
    const active = plans.filter((p) => p.active).length;
    const archived = plans.filter((p) => !p.active).length;
    const amounts = plans
      .map((p) => p.amount_kobo)
      .filter((a): a is number => a !== null && a > 0);
    const minNaira = amounts.length > 0 ? Math.min(...amounts) : 0;
    const maxNaira = amounts.length > 0 ? Math.max(...amounts) : 0;
    return { total: plans.length, active, archived, minNaira, maxNaira };
  }, [plans]);

  // Handlers
  function openCreate() {
    setCreateForm({
      code: "",
      amountNaira: "25000",
      maxSites: "1",
      maxRouters: "2",
      active: true,
    });
    setCreateError(null);
    setCreateOpen(true);
  }

  async function handleCreate(e: FormEvent) {
    e.preventDefault();
    if (!token) return;

    const code = createForm.code.trim().toLowerCase();
    const amountNairaNum = Number(createForm.amountNaira.trim());
    const maxSitesNum = Number(createForm.maxSites.trim());
    const maxRoutersNum = Number(createForm.maxRouters.trim());

    // Matches syntropy_platform_create_plan / planCodeRE on the API.
    if (!/^[a-z0-9][a-z0-9-]{1,47}$/.test(code)) {
      setCreateError(
        "Plan code must be 2–48 characters: lowercase letters, digits, and hyphens (e.g. starter-monthly).",
      );
      return;
    }
    const unbilled = createForm.amountNaira.trim() === "";
    if (!unbilled && (isNaN(amountNairaNum) || amountNairaNum <= 0)) {
      setCreateError("Price must be a positive naira amount, or left blank for an unbilled plan.");
      return;
    }
    if (isNaN(maxSitesNum) || maxSitesNum < 1) {
      setCreateError("Max sites quota must be at least 1.");
      return;
    }
    if (isNaN(maxRoutersNum) || maxRoutersNum < 1) {
      setCreateError("Max routers quota must be at least 1.");
      return;
    }

    setCreateLoading(true);
    setCreateError(null);

    const payload: CreatePlanPayload = {
      code,
      interval: "monthly",
      amount_kobo: unbilled ? null : Math.round(amountNairaNum * 100),
      currency: "NGN",
      max_sites: maxSitesNum,
      max_routers: maxRoutersNum,
      active: createForm.active,
    };

    try {
      const created = await createPlan(payload, token);
      setPlans((curr) => (curr ? [...curr, created] : [created]));
      setCreateOpen(false);
      toast.success(`Plan "${created.code}" created successfully`);
    } catch (err: unknown) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setCreateError(message(err, "Failed to create plan."));
    } finally {
      setCreateLoading(false);
    }
  }

  function openEdit(p: PlanRow) {
    setEditTarget(p);
    setEditForm({
      amountNaira: p.amount_kobo != null ? String(p.amount_kobo / 100) : "",
      maxSites: String(p.max_sites),
      maxRouters: String(p.max_routers),
      active: p.active,
    });
    setEditError(null);
  }

  async function handleEdit(e: FormEvent) {
    e.preventDefault();
    if (!token || !editTarget) return;

    const amountNairaNum = Number(editForm.amountNaira.trim());
    const maxSitesNum = Number(editForm.maxSites.trim());
    const maxRoutersNum = Number(editForm.maxRouters.trim());

    const unbilled = editForm.amountNaira.trim() === "";
    if (!unbilled && (isNaN(amountNairaNum) || amountNairaNum <= 0)) {
      setEditError("Price must be a positive naira amount, or left blank for an unbilled plan.");
      return;
    }
    if (isNaN(maxSitesNum) || maxSitesNum < 1) {
      setEditError("Max sites quota must be at least 1.");
      return;
    }
    if (isNaN(maxRoutersNum) || maxRoutersNum < 1) {
      setEditError("Max routers quota must be at least 1.");
      return;
    }

    setEditLoading(true);
    setEditError(null);

    const payload: UpdatePlanPayload = {
      amount_kobo: unbilled ? undefined : Math.round(amountNairaNum * 100),
      max_sites: maxSitesNum,
      max_routers: maxRoutersNum,
      active: editForm.active,
    };

    try {
      const updated = await updatePlan(editTarget.id, payload, token);
      setPlans((curr) =>
        curr ? curr.map((p) => (p.id === updated.id ? updated : p)) : [updated],
      );
      setEditTarget(null);
      toast.success(`Plan "${updated.code}" updated successfully`);
    } catch (err: unknown) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      const code = (err as { code?: string }).code;
      if (code === "PLAN_IN_USE") setEditError("This plan is in use: its price cannot change. You can still change caps or archive it.");
      else if (code === "PLAN_PROTECTED") setEditError("The operator plan cannot be changed that way.");
      else setEditError(message(err, "Failed to update plan."));
    } finally {
      setEditLoading(false);
    }
  }

  async function handleToggleActive(p: PlanRow) {
    if (!token) return;
    setActionLoading(true);
    try {
      const nextActive = !p.active;
      const updated = await updatePlan(p.id, { active: nextActive }, token);
      setPlans((curr) =>
        curr ? curr.map((item) => (item.id === updated.id ? updated : item)) : null,
      );
      setToggleTarget(null);
      toast.success(
        nextActive
          ? `Plan "${p.code}" activated`
          : `Plan "${p.code}" archived`,
      );
    } catch (err: unknown) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      toast.error(message(err, "Failed to change plan status."));
    } finally {
      setActionLoading(false);
    }
  }

  async function handleDeleteConfirm() {
    if (!token || !deleteTarget) return;
    setActionLoading(true);
    try {
      await deletePlan(deleteTarget.id, token);
      setPlans((curr) => (curr ? curr.filter((p) => p.id !== deleteTarget.id) : null));
      const deletedCode = deleteTarget.code;
      setDeleteTarget(null);
      toast.success(`Plan "${deletedCode}" removed successfully`);
    } catch (err: unknown) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      const code = (err as { code?: string }).code;
      if (code === "PLAN_IN_USE") toast.error("This plan is in use and cannot be deleted. Archive it instead.");
      else if (code === "PLAN_PROTECTED") toast.error("The operator plan cannot be deleted.");
      else toast.error(message(err, "Could not delete plan."));
    } finally {
      setActionLoading(false);
    }
  }

  return (
    <div className="space-y-6">
      {/* Top Banner / Controls */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h2 className="text-xl font-semibold tracking-tight uppercase">
            Platform Subscription Plans
          </h2>
          <p className="mt-1 text-xs text-muted-foreground max-w-2xl">
            Configure multi-tenant SaaS tiers, hardware quota limits, and pricing.
            Active plans are available for customer organizations to subscribe to.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => fetchPlans(true)}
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
            onClick={openCreate}
            className="h-9 px-3.5 gap-1.5"
          >
            <Plus className="size-3.5" />
            <span>Create Plan</span>
          </Button>
        </div>
      </div>

      {/* Summary KPI Badges */}
      {!loading && plans && (
        <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
          <div className="border border-border bg-card p-4">
            <span className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
              Total Tiers
            </span>
            <div className="mt-1 text-2xl font-bold font-mono tracking-tight text-foreground">
              {stats.total}
            </div>
            <p className="mt-0.5 text-[11px] text-muted-foreground">Catalog tiers</p>
          </div>
          <div className="border border-border bg-card p-4">
            <span className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
              Active Plans
            </span>
            <div className="mt-1 text-2xl font-bold font-mono tracking-tight text-emerald-600">
              {stats.active}
            </div>
            <p className="mt-0.5 text-[11px] text-muted-foreground">Available to tenants</p>
          </div>
          <div className="border border-border bg-card p-4">
            <span className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
              Archived Plans
            </span>
            <div className="mt-1 text-2xl font-bold font-mono tracking-tight text-muted-foreground">
              {stats.archived}
            </div>
            <p className="mt-0.5 text-[11px] text-muted-foreground">Grandfathered tiers</p>
          </div>
          <div className="border border-border bg-card p-4">
            <span className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
              Price Range
            </span>
            <div className="mt-1 text-lg font-bold font-mono tracking-tight text-foreground truncate">
              {stats.minNaira > 0 ? formatNaira(stats.minNaira)  : "Not billed"} –{" "}
              {stats.maxNaira > 0 ? formatNaira(stats.maxNaira)  : "Not billed"}
            </div>
            <p className="mt-0.5 text-[11px] text-muted-foreground">Monthly billing</p>
          </div>
        </div>
      )}

      {/* Filter Tabs and Search Bar */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between border-b border-border pb-3">
        <div className="flex items-center gap-1.5">
          <Button
            variant={tab === "all" ? "default" : "ghost"}
            size="sm"
            onClick={() => setTab("all")}
            className="h-8 text-xs font-semibold uppercase tracking-wider"
          >
            All Plans ({plans ? plans.length : 0})
          </Button>
          <Button
            variant={tab === "active" ? "default" : "ghost"}
            size="sm"
            onClick={() => setTab("active")}
            className="h-8 text-xs font-semibold uppercase tracking-wider"
          >
            Active ({stats.active})
          </Button>
          <Button
            variant={tab === "archived" ? "default" : "ghost"}
            size="sm"
            onClick={() => setTab("archived")}
            className="h-8 text-xs font-semibold uppercase tracking-wider"
          >
            Archived ({stats.archived})
          </Button>
        </div>

        <div className="relative w-full sm:w-64">
          <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 size-3.5 text-muted-foreground" />
          <Input
            type="search"
            placeholder="Search plan code…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="h-8 pl-8 text-xs"
          />
        </div>
      </div>

      {error ? (
        <Alert variant="destructive">
          <ShieldAlert className="size-4" />
          <AlertTitle>Catalog Fetch Failed</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}

      {loading && (
        <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
          <Skeleton className="h-72 w-full" />
          <Skeleton className="h-72 w-full" />
          <Skeleton className="h-72 w-full" />
        </div>
      )}

      {!loading && !error && filteredPlans.length === 0 ? (
        <div className="border border-border bg-card p-12 text-center space-y-3">
          <CreditCard className="mx-auto size-8 text-muted-foreground" />
          <p className="text-sm font-medium text-foreground">
            No plans found
          </p>
          <p className="text-xs text-muted-foreground max-w-sm mx-auto">
            {search.trim() || tab !== "all"
              ? "No plans match your current search or tab filter."
              : "No subscription plans are configured. Click 'Create Plan' to add your first tier."}
          </p>
          {(!plans || plans.length === 0) && (
            <Button size="sm" onClick={openCreate} className="mt-2">
              <Plus className="size-3.5 mr-1" />
              <span>Create First Plan</span>
            </Button>
          )}
        </div>
      ) : null}

      {/* Plan Cards Grid */}
      {!loading && filteredPlans.length > 0 ? (
        <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
          {filteredPlans.map((p) => {
            const naira = p.amount_kobo != null ? formatNaira(p.amount_kobo) : "Not billed";
            const kobo = formatKobo(p.amount_kobo);

            return (
              <Card
                key={p.id}
                className={`relative flex flex-col justify-between transition-colors ${
                  !p.active ? "opacity-75 bg-muted/20" : ""
                }`}
              >
                <div>
                  <CardHeader>
                    <div className="flex items-center justify-between mb-2">
                      <span className="font-mono text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                        Plan Code
                      </span>
                      <Badge
                        variant={p.active ? "outline" : "secondary"}
                        className={
                          p.active
                            ? "border-emerald-500/40 text-emerald-600 bg-emerald-500/10"
                            : ""
                        }
                      >
                        {p.active ? "Active" : "Archived"}
                      </Badge>
                    </div>
                    <CardTitle className="text-xl font-bold font-mono tracking-tight text-foreground">
                      {p.code}
                    </CardTitle>
                    <CardDescription className="uppercase tracking-widest text-xs">
                      Billed {p.interval}
                    </CardDescription>
                  </CardHeader>

                  <CardContent className="space-y-6">
                    <div className="border-b border-border pb-4">
                      <div className="flex items-baseline gap-2">
                        <span className="text-3xl font-bold tracking-tight font-mono">
                          {naira}
                        </span>
                        <span className="text-xs text-muted-foreground font-mono">
                          / {p.interval}
                        </span>
                      </div>
                      {p.amount_kobo != null && (
                        <p className="text-[11px] text-muted-foreground font-mono mt-1">
                          {kobo}
                        </p>
                      )}
                    </div>

                    <div className="space-y-3 text-xs">
                      <div className="flex items-center justify-between text-muted-foreground">
                        <span className="flex items-center gap-2">
                          <Network className="size-3.5 text-primary" />
                          <span>Venue Sites Quota</span>
                        </span>
                        <span className="font-mono font-semibold text-foreground">
                          {p.max_sites === 0 ? "Unlimited" : p.max_sites}
                        </span>
                      </div>

                      <div className="flex items-center justify-between text-muted-foreground">
                        <span className="flex items-center gap-2">
                          <Server className="size-3.5 text-primary" />
                          <span>Router Fleet Quota</span>
                        </span>
                        <span className="font-mono font-semibold text-foreground">
                          {p.max_routers === 0 ? "Unlimited" : p.max_routers}
                        </span>
                      </div>
                    </div>
                  </CardContent>
                </div>

                {/* Card Action Footer */}
                <CardFooter className="border-t border-border bg-muted/10 p-3 flex items-center justify-between gap-2">
                  <div className="text-[11px] font-mono text-muted-foreground truncate">
                    ID: {p.id.slice(0, 8)}…{p.id.slice(-4)}
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    <Button
                      variant="outline"
                      size="xs"
                      onClick={() => openEdit(p)}
                      className="h-7 px-2 gap-1 text-[11px]"
                      title="Edit plan price and quotas"
                    >
                      <Edit2 className="size-3" />
                      <span>Edit</span>
                    </Button>
                    <Button
                      variant="ghost"
                      size="xs"
                      onClick={() => setToggleTarget(p)}
                      className="h-7 px-2 gap-1 text-[11px]"
                      title={p.active ? "Archive this plan" : "Activate this plan"}
                    >
                      <Power className="size-3" />
                      <span>{p.active ? "Archive" : "Activate"}</span>
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-xs"
                      onClick={() => setDeleteTarget(p)}
                      className="size-7 text-muted-foreground hover:text-destructive hover:bg-destructive/10"
                      title="Delete unused plan"
                    >
                      <Trash2 className="size-3" />
                    </Button>
                  </div>
                </CardFooter>
              </Card>
            );
          })}
        </div>
      ) : null}

      {/* CREATE PLAN DIALOG */}
      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="sm:max-w-md">
          <form onSubmit={handleCreate}>
            <DialogHeader>
              <DialogTitle className="flex items-center gap-2">
                <Layers className="size-4 text-primary" />
                <span>Create Platform Plan</span>
              </DialogTitle>
              <DialogDescription>
                Define a new subscription tier for tenant organizations.
              </DialogDescription>
            </DialogHeader>

            <div className="space-y-4 py-4 text-xs">
              {createError && (
                <Alert variant="destructive">
                  <ShieldAlert className="size-4" />
                  <AlertTitle>Could not create plan</AlertTitle>
                  <AlertDescription>{createError}</AlertDescription>
                </Alert>
              )}

              <div className="space-y-1.5">
                <Label htmlFor="plan-code">Plan Code</Label>
                <Input
                  id="plan-code"
                  placeholder="e.g. starter-monthly, enterprise-monthly"
                  value={createForm.code}
                  onChange={(e) =>
                    setCreateForm((f) => ({ ...f, code: e.target.value }))
                  }
                  required
                  pattern="[a-z0-9][a-z0-9-]{1,47}"
                  title="Lowercase letters, digits, and hyphens only (2–48 characters)"
                  className="font-mono text-xs"
                />
                <p className="text-[11px] text-muted-foreground">
                  Unique lower-case slug (letters, digits, hyphens). No spaces or underscores.
                </p>
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="plan-price">Price (NGN)</Label>
                <Input
                  id="plan-price"
                  type="number"
                  min="1"
                  step="any"
                  placeholder="Leave blank for unbilled"
                  value={createForm.amountNaira}
                  onChange={(e) =>
                    setCreateForm((f) => ({ ...f, amountNaira: e.target.value }))
                  }
                  className="font-mono text-xs"
                />
                <p className="text-[11px] text-muted-foreground font-mono">
                  {createForm.amountNaira.trim() === ""
                    ? "Unbilled plan (operator / complimentary)"
                    : Number(createForm.amountNaira) > 0
                      ? `Calculated: ${(Number(createForm.amountNaira) * 100).toLocaleString()} kobo`
                      : "Enter a positive naira amount, or leave blank"}
                </p>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label htmlFor="plan-sites">Max Sites Quota</Label>
                  <Input
                    id="plan-sites"
                    type="number"
                    min="1"
                    value={createForm.maxSites}
                    onChange={(e) =>
                      setCreateForm((f) => ({ ...f, maxSites: e.target.value }))
                    }
                    required
                    className="font-mono text-xs"
                  />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="plan-routers">Max Routers Quota</Label>
                  <Input
                    id="plan-routers"
                    type="number"
                    min="1"
                    value={createForm.maxRouters}
                    onChange={(e) =>
                      setCreateForm((f) => ({ ...f, maxRouters: e.target.value }))
                    }
                    required
                    className="font-mono text-xs"
                  />
                </div>
              </div>

              <div className="flex items-center gap-2 pt-2">
                <Checkbox
                  id="plan-active"
                  checked={createForm.active}
                  onCheckedChange={(checked) =>
                    setCreateForm((f) => ({ ...f, active: Boolean(checked) }))
                  }
                />
                <Label
                  htmlFor="plan-active"
                  className="text-xs font-normal cursor-pointer"
                >
                  Make plan active and visible to organizations immediately
                </Label>
              </div>
            </div>

            <DialogFooter className="gap-2 sm:gap-0">
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => setCreateOpen(false)}
                disabled={createLoading}
              >
                Cancel
              </Button>
              <Button type="submit" size="sm" disabled={createLoading}>
                {createLoading ? "Creating…" : "Create Plan"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      {/* EDIT PLAN DIALOG */}
      <Dialog
        open={Boolean(editTarget)}
        onOpenChange={(open) => !open && setEditTarget(null)}
      >
        <DialogContent className="sm:max-w-md">
          <form onSubmit={handleEdit}>
            <DialogHeader>
              <DialogTitle className="flex items-center gap-2">
                <Edit2 className="size-4 text-primary" />
                <span>Edit Plan: {editTarget?.code}</span>
              </DialogTitle>
              <DialogDescription>
                Update pricing, hardware quotas, or active availability.
              </DialogDescription>
            </DialogHeader>

            <div className="space-y-4 py-4 text-xs">
              {editError && (
                <Alert variant="destructive">
                  <ShieldAlert className="size-4" />
                  <AlertTitle>Could not save plan</AlertTitle>
                  <AlertDescription>{editError}</AlertDescription>
                </Alert>
              )}

              <div className="space-y-1.5">
                <Label htmlFor="edit-price">Price (NGN)</Label>
                <Input
                  id="edit-price"
                  type="number"
                  min="1"
                  step="any"
                  placeholder="Leave blank for unbilled"
                  value={editForm.amountNaira}
                  onChange={(e) =>
                    setEditForm((f) => ({ ...f, amountNaira: e.target.value }))
                  }
                  className="font-mono text-xs"
                />
                <p className="text-[11px] text-muted-foreground font-mono">
                  {editForm.amountNaira.trim() === ""
                    ? "Unbilled — leave blank to keep or set no price"
                    : Number(editForm.amountNaira) > 0
                      ? `Calculated: ${(Number(editForm.amountNaira) * 100).toLocaleString()} kobo`
                      : "Enter a positive naira amount, or leave blank"}
                </p>
                <p className="text-[11px] text-muted-foreground">
                  If this plan already has subscribers, changing the price is refused; create a new plan instead.
                </p>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label htmlFor="edit-sites">Max Sites Quota</Label>
                  <Input
                    id="edit-sites"
                    type="number"
                    min="1"
                    value={editForm.maxSites}
                    onChange={(e) =>
                      setEditForm((f) => ({ ...f, maxSites: e.target.value }))
                    }
                    required
                    className="font-mono text-xs"
                  />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="edit-routers">Max Routers Quota</Label>
                  <Input
                    id="edit-routers"
                    type="number"
                    min="1"
                    value={editForm.maxRouters}
                    onChange={(e) =>
                      setEditForm((f) => ({ ...f, maxRouters: e.target.value }))
                    }
                    required
                    className="font-mono text-xs"
                  />
                </div>
              </div>

              <div className="flex items-center gap-2 pt-2">
                <Checkbox
                  id="edit-active"
                  checked={editForm.active}
                  onCheckedChange={(checked) =>
                    setEditForm((f) => ({ ...f, active: Boolean(checked) }))
                  }
                />
                <Label
                  htmlFor="edit-active"
                  className="text-xs font-normal cursor-pointer"
                >
                  Active plan (visible in checkout & onboarding)
                </Label>
              </div>
            </div>

            <DialogFooter className="gap-2 sm:gap-0">
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => setEditTarget(null)}
                disabled={editLoading}
              >
                Cancel
              </Button>
              <Button type="submit" size="sm" disabled={editLoading}>
                {editLoading ? "Saving…" : "Save Changes"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      {/* TOGGLE ACTIVE CONFIRMATION DIALOG */}
      <Dialog
        open={Boolean(toggleTarget)}
        onOpenChange={(open) => !open && setToggleTarget(null)}
      >
        <DialogContent className="sm:max-w-sm">
          <DialogHeader>
            <DialogTitle>
              {toggleTarget?.active ? "Archive Plan?" : "Activate Plan?"}
            </DialogTitle>
            <DialogDescription>
              {toggleTarget?.active
                ? `Archiving "${toggleTarget?.code}" prevents new organizations from subscribing to it. Existing subscribers remain unaffected.`
                : `Activating "${toggleTarget?.code}" makes it immediately visible and subscribable to organizations.`}
            </DialogDescription>
          </DialogHeader>

          <DialogFooter className="gap-2 sm:gap-0 mt-3">
            <Button
              variant="outline"
              size="sm"
              onClick={() => setToggleTarget(null)}
              disabled={actionLoading}
            >
              Cancel
            </Button>
            <Button
              variant={toggleTarget?.active ? "secondary" : "default"}
              size="sm"
              onClick={() => toggleTarget && handleToggleActive(toggleTarget)}
              disabled={actionLoading}
            >
              {actionLoading
                ? "Updating…"
                : toggleTarget?.active
                ? "Confirm Archive"
                : "Confirm Activate"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* DELETE PLAN CONFIRMATION DIALOG */}
      <Dialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => !open && setDeleteTarget(null)}
      >
        <DialogContent className="sm:max-w-sm">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2 text-destructive">
              <Trash2 className="size-4" />
              <span>Delete Plan: {deleteTarget?.code}?</span>
            </DialogTitle>
            <DialogDescription>
              This will permanently delete this plan from the catalog. If any
              organizations are currently subscribed to this plan, the deletion
              will be blocked, and you should archive it instead.
            </DialogDescription>
          </DialogHeader>

          <DialogFooter className="gap-2 sm:gap-0 mt-3">
            <Button
              variant="outline"
              size="sm"
              onClick={() => setDeleteTarget(null)}
              disabled={actionLoading}
            >
              Cancel
            </Button>
            <Button
              variant="destructive"
              size="sm"
              onClick={handleDeleteConfirm}
              disabled={actionLoading}
            >
              {actionLoading ? "Deleting…" : "Delete Plan"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
