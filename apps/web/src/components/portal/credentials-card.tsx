"use client";

import { CheckCircle2, Copy } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Separator } from "@/components/ui/separator";

type CredentialsCardProps = {
  title: string;
  description: string;
  username: string;
  password: string;
  restoreToken?: string | null;
  framedPool?: string | null;
};

export function CredentialsCard({
  title,
  description,
  username,
  password,
  restoreToken,
  framedPool,
}: CredentialsCardProps) {
  function copy(text: string, label: string) {
    void navigator.clipboard.writeText(text).then(() => {
      toast.success(`${label} copied`);
    });
  }

  return (
    <Card className="ring-success/30" size="sm">
      <CardHeader>
        <CardTitle className="flex items-center gap-2 normal-case tracking-tight text-base text-success">
          <CheckCircle2 className="size-5" aria-hidden />
          {title}
        </CardTitle>
        <CardDescription>{description}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        <CredRow
          label="Username"
          value={username}
          onCopy={() => copy(username, "Username")}
        />
        <CredRow
          label="Password"
          value={password}
          onCopy={() => copy(password, "Password")}
        />
        {framedPool ? (
          <CredRow
            label="Framed pool"
            value={framedPool}
            onCopy={() => copy(framedPool, "Framed pool")}
          />
        ) : null}
        {restoreToken ? (
          <>
            <Separator />
            <CredRow
              label="Restore token"
              value={restoreToken}
              onCopy={() => copy(restoreToken, "Restore token")}
            />
          </>
        ) : null}
      </CardContent>
    </Card>
  );
}

function CredRow({
  label,
  value,
  onCopy,
}: {
  label: string;
  value: string;
  onCopy: () => void;
}) {
  return (
    <div className="space-y-1.5">
      <p className="text-xs text-muted-foreground">{label}</p>
      <div className="flex items-center gap-2">
        <code className="min-w-0 flex-1 break-all border border-border bg-background px-3 py-2.5 font-mono text-sm">
          {value}
        </code>
        <Button
          type="button"
          variant="outline"
          size="icon-lg"
          className="shrink-0"
          onClick={onCopy}
          aria-label={`Copy ${label}`}
        >
          <Copy className="size-4" />
        </Button>
      </div>
    </div>
  );
}
