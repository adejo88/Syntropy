"use client";

import * as React from "react";
import {
  FlexRender,
  useTable,
  type ColumnFiltersState,
  type ColumnVisibilityState,
  type RowData,
  type SortingState,
} from "@tanstack/react-table";
import { Columns3, Search, X } from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { cn } from "@/lib/utils";
import { dataTableFeatures } from "@/components/data-table/features";
import { DataTableFacetedFilter } from "@/components/data-table/data-table-faceted-filter";
import { DataTablePagination } from "@/components/data-table/data-table-pagination";

export type DataTableFacet<TData extends RowData> = {
  columnId: keyof TData & string;
  title: string;
  options: { label: string; value: string; icon?: LucideIcon }[];
};

export type DataTableProps<TData extends RowData> = {
  columns: readonly unknown[];
  data: TData[];
  searchKeys?: (keyof TData & string)[];
  searchPlaceholder?: string;
  facets?: DataTableFacet<TData>[];
  getRowId?: (row: TData) => string;
  loading?: boolean;
  emptyMessage?: string;
  toolbarExtra?: React.ReactNode;
  variant?: "default" | "flat";
  columnLabels?: Partial<Record<keyof TData & string, string>>;
};

function getCellString(row: unknown, key: string): string {
  const value = (row as Record<string, unknown>)[key];
  if (value == null) return "";
  return String(value);
}

export function DataTable<TData extends RowData>({
  columns,
  data,
  searchKeys,
  searchPlaceholder = "Search…",
  facets,
  getRowId,
  loading,
  emptyMessage = "No results.",
  toolbarExtra,
  variant = "default",
  columnLabels,
}: DataTableProps<TData>) {
  const [sorting, setSorting] = React.useState<SortingState>([]);
  const [columnVisibility, setColumnVisibility] =
    React.useState<ColumnVisibilityState>({});
  const [columnFilters, setColumnFilters] = React.useState<ColumnFiltersState>(
    [],
  );
  const [pagination, setPagination] = React.useState({
    pageIndex: 0,
    pageSize: 10,
  });
  const [search, setSearch] = React.useState("");
  const [facetState, setFacetState] = React.useState<Record<string, string[]>>(
    {},
  );

  function resetPage() {
    setPagination((prev) =>
      prev.pageIndex === 0 ? prev : { ...prev, pageIndex: 0 },
    );
  }

  const viewData = React.useMemo(() => {
    let rows = data;
    const q = search.trim().toLowerCase();
    if (q && searchKeys?.length) {
      rows = rows.filter((row) =>
        searchKeys.some((key) =>
          getCellString(row, key).toLowerCase().includes(q),
        ),
      );
    }
    for (const [columnId, values] of Object.entries(facetState)) {
      if (!values.length) continue;
      rows = rows.filter((row) =>
        values.includes(getCellString(row, columnId)),
      );
    }
    return rows;
  }, [data, search, searchKeys, facetState]);

  const table = useTable({
    features: dataTableFeatures,
    data: viewData,
    columns: columns as never,
    state: {
      sorting,
      columnVisibility,
      columnFilters,
      pagination,
    },
    getRowId: getRowId ? (row) => getRowId(row) : undefined,
    onSortingChange: setSorting,
    onColumnFiltersChange: setColumnFilters,
    onColumnVisibilityChange: setColumnVisibility,
    onPaginationChange: setPagination,
  });

  const hideable = table
    .getAllColumns()
    .filter(
      (column) =>
        typeof column.accessorFn !== "undefined" && column.getCanHide(),
    );

  return (
    <div className="flex w-full flex-col gap-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
          {searchKeys?.length ? (
            <div className="relative min-w-[12rem] flex-1 sm:max-w-xs">
              <Label htmlFor="table-search" className="sr-only">
                Search
              </Label>
              <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
              <Input
                id="table-search"
                value={search}
                onChange={(e) => {
                  setSearch(e.target.value);
                  resetPage();
                }}
                placeholder={searchPlaceholder}
                className="h-9 pl-8"
              />
              {search ? (
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-xs"
                  className="absolute top-1/2 right-1 -translate-y-1/2"
                  onClick={() => {
                    setSearch("");
                    resetPage();
                  }}
                >
                  <X className="size-3.5" />
                  <span className="sr-only">Clear search</span>
                </Button>
              ) : null}
            </div>
          ) : null}
          {facets?.map((facet) => (
            <DataTableFacetedFilter
              key={facet.columnId}
              title={facet.title}
              options={facet.options}
              selected={facetState[facet.columnId] ?? []}
              onSelectedChange={(next) => {
                setFacetState((prev) => ({ ...prev, [facet.columnId]: next }));
                resetPage();
              }}
            />
          ))}
        </div>
        <div className="flex flex-wrap items-center justify-end gap-2">
          {hideable.length > 0 ? (
            <DropdownMenu>
              <DropdownMenuTrigger
                render={<Button variant="outline" size="sm" />}
              >
                <Columns3 className="size-3.5" />
                Columns
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="w-44">
                {hideable.map((column) => (
                  <DropdownMenuCheckboxItem
                    key={
                      columnLabels?.[column.id as keyof TData & string] ??
                      column.id
                    }
                    className="capitalize"
                    checked={column.getIsVisible()}
                    onCheckedChange={(value) =>
                      column.toggleVisibility(!!value)
                    }
                  >
                    {columnLabels?.[column.id as keyof TData & string] ??
                      column.id}
                  </DropdownMenuCheckboxItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
          ) : null}
          {toolbarExtra}
        </div>
      </div>

      <div
        className={cn(
          "overflow-hidden",
          variant === "flat" ? "border-y" : "rounded-none border",
        )}
      >
        <Table>
          <TableHeader
            className={cn(
              "sticky top-0 z-10",
              variant === "flat" ? "bg-background" : "bg-muted/60",
            )}
          >
            {table.getHeaderGroups().map((headerGroup) => (
              <TableRow key={headerGroup.id}>
                {headerGroup.headers.map((header) => (
                  <TableHead key={header.id} colSpan={header.colSpan}>
                    {header.isPlaceholder ? null : (
                      <FlexRender header={header} />
                    )}
                  </TableHead>
                ))}
              </TableRow>
            ))}
          </TableHeader>
          <TableBody>
            {loading && data.length === 0 ? (
              Array.from({ length: 5 }).map((_, i) => (
                <TableRow key={`sk-${i}`}>
                  <TableCell colSpan={columns.length}>
                    <Skeleton className="h-6 w-full" />
                  </TableCell>
                </TableRow>
              ))
            ) : table.getRowModel().rows.length ? (
              table.getRowModel().rows.map((row) => (
                <TableRow key={row.id}>
                  {row.getVisibleCells().map((cell) => (
                    <TableCell key={cell.id}>
                      <FlexRender cell={cell} />
                    </TableCell>
                  ))}
                </TableRow>
              ))
            ) : (
              <TableRow>
                <TableCell
                  colSpan={columns.length}
                  className="h-24 text-center text-sm text-muted-foreground"
                >
                  {emptyMessage}
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>

      <DataTablePagination table={table} />
    </div>
  );
}
