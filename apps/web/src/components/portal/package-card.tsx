"use client";

import { Loader2 } from "lucide-react";
import { formatNaira, type PortalPackage } from "@/lib/api";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";

type PackageCardProps = {
  pkg: PortalPackage;
  buying: boolean;
  onBuy: (pkg: PortalPackage) => void;
};

export function PackageCard({ pkg, buying, onBuy }: PackageCardProps) {
  return (
    <Card size="sm">
      <CardHeader>
        <div className="flex items-start justify-between gap-3">
          <div>
            <CardTitle className="normal-case tracking-tight text-lg">
              {pkg.name}
            </CardTitle>
            <CardDescription className="mt-1 font-mono text-xs">
              {Math.round(pkg.duration_sec / 60)} min · {pkg.rate_limit}
              {pkg.service_type === "pppoe" ? " · PPPoE" : ""}
            </CardDescription>
          </div>
          <Badge variant="secondary" className="text-primary">
            {formatNaira(pkg.price_kobo)}
          </Badge>
        </div>
      </CardHeader>
      <CardFooter>
        <Button
          type="button"
          className="min-h-11 w-full"
          size="lg"
          disabled={buying}
          onClick={() => onBuy(pkg)}
        >
          {buying ? (
            <>
              <Loader2 className="size-4 animate-spin" aria-hidden />
              Starting…
            </>
          ) : (
            "Pay & connect"
          )}
        </Button>
      </CardFooter>
    </Card>
  );
}
