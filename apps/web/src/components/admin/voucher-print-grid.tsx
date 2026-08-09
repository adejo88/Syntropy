"use client";

import { Printer } from "lucide-react";
import { Button } from "@/components/ui/button";

type VoucherPrintGridProps = {
  codes: string[];
  packageName?: string;
  orgName?: string;
};

/**
 * A4-oriented voucher grid. Uses browser print + print-only CSS.
 */
export function VoucherPrintGrid({
  codes,
  packageName,
  orgName = "Syntropy",
}: VoucherPrintGridProps) {
  if (codes.length === 0) return null;

  const handlePrint = () => {
    window.print();
  };

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between print:hidden">
        <p className="text-xs text-muted-foreground">
          {codes.length} codes ready for A4 grid print
        </p>
        <Button type="button" size="sm" variant="outline" onClick={handlePrint}>
          <Printer className="size-4" />
          Print A4 grid
        </Button>
      </div>

      <div
        id="voucher-print-area"
        className="voucher-print-area rounded-md border border-primary/30 bg-primary/5 p-4 print:border-0 print:bg-white print:p-0 print:text-black"
      >
        <div className="mb-3 hidden print:block text-center">
          <p className="text-sm font-bold tracking-wide uppercase">{orgName}</p>
          {packageName ? (
            <p className="text-xs mt-1">
              Package: {packageName} · {codes.length} vouchers
            </p>
          ) : null}
        </div>
        <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-2 print:grid-cols-4 print:gap-1.5">
          {codes.map((code, idx) => (
            <div
              key={`${code}-${idx}`}
              className="rounded border border-border bg-background p-2.5 text-center print:break-inside-avoid print:border-black print:bg-white"
            >
              {packageName ? (
                <p className="text-[9px] text-muted-foreground print:text-neutral-600 truncate mb-1">
                  {packageName}
                </p>
              ) : null}
              <p className="font-mono text-xs font-bold tracking-wide text-foreground print:text-black">
                {code}
              </p>
              <p className="text-[8px] text-muted-foreground print:text-neutral-500 mt-1">
                Redeem at hotspot portal
              </p>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
