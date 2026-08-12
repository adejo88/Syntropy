"use client";

import type { LucideIcon } from "lucide-react";
import { Check, PlusCircle } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { cn } from "@/lib/utils";

export type FacetOption = {
  label: string;
  value: string;
  icon?: LucideIcon;
};

export function DataTableFacetedFilter({
  title,
  options,
  selected,
  onSelectedChange,
}: {
  title: string;
  options: FacetOption[];
  selected: string[];
  onSelectedChange: (next: string[]) => void;
}) {
  const selectedSet = new Set(selected);

  function toggle(value: string, checked: boolean) {
    const next = new Set(selectedSet);
    if (checked) next.add(value);
    else next.delete(value);
    onSelectedChange([...next]);
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="outline" size="sm" />}>
        <PlusCircle className="size-3.5" />
        {title}
        {selected.length > 0 ? (
          <Badge variant="secondary" className="rounded-none px-1 font-mono">
            {selected.length}
          </Badge>
        ) : null}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-48">
        <DropdownMenuLabel className="text-xs uppercase tracking-wider">
          {title}
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        {options.map((option) => {
          const Icon = option.icon;
          return (
            <DropdownMenuCheckboxItem
              key={option.value}
              checked={selectedSet.has(option.value)}
              onCheckedChange={(checked) => toggle(option.value, !!checked)}
            >
              {Icon ? <Icon className={cn("size-3.5")} /> : null}
              {option.label}
            </DropdownMenuCheckboxItem>
          );
        })}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
