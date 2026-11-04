export function ErrorLine({ error }: { error: string | null }) {
  if (!error) return null;
  return (
    <p role="alert" className="text-sm text-destructive">
      {error}
    </p>
  );
}

export function Pager({
  total,
  limit,
  offset,
  onOffset,
}: {
  total: number;
  limit: number;
  offset: number;
  onOffset: (next: number) => void;
}) {
  if (total <= limit) return <p className="text-xs text-muted-foreground">{total} total</p>;
  const end = Math.min(offset + limit, total);
  return (
    <div className="flex items-center gap-3 text-xs text-muted-foreground">
      <span>
        {offset + 1}–{end} of {total}
      </span>
      <button type="button" className="text-primary disabled:opacity-40" disabled={offset === 0} onClick={() => onOffset(Math.max(0, offset - limit))}>
        Previous
      </button>
      <button type="button" className="text-primary disabled:opacity-40" disabled={end >= total} onClick={() => onOffset(offset + limit)}>
        Next
      </button>
    </div>
  );
}

export function Stat({ label, value, href, onClick }: { label: string; value: string | number; href?: string; onClick?: (e: { preventDefault: () => void }) => void }) {
  const inner = (
    <>
      <p className="text-xs text-muted-foreground">{label}</p>
      <p className="mt-1 text-2xl font-semibold">{value}</p>
    </>
  );
  return href ? (
    <a href={href} onClick={onClick} className="block rounded-md border border-border bg-card p-4">
      {inner}
    </a>
  ) : (
    <div className="rounded-md border border-border bg-card p-4">{inner}</div>
  );
}
