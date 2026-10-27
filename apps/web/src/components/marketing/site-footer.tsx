import Link from "next/link";
import { Separator } from "@/components/ui/separator";
import { SyntropyIcon } from "@/components/brand/syntropy-logo";

export function SiteFooter() {
  return (
    <footer className="border-t border-border bg-card/40">
      <div className="w-full px-6 py-12 sm:px-10 lg:px-16 xl:px-24">
        <div className="grid gap-10 sm:grid-cols-2 lg:grid-cols-5">
          <div className="space-y-3 sm:col-span-2">
            <div className="flex items-center gap-2.5 font-semibold text-foreground">
              <SyntropyIcon size={22} />
              <span>Syntropy</span>
            </div>
            <p className="max-w-sm text-sm leading-relaxed text-muted-foreground">
              Order in the network. The unified control plane for MikroTik
              hotspots, FreeRADIUS, vouchers, and BYOK payments — by Salanium
              Technologies.
            </p>
          </div>
          <div>
            <p className="text-sm font-medium text-foreground">Product</p>
            <ul className="mt-3 space-y-2 text-sm text-muted-foreground">
              <li>
                <Link href="#features" className="hover:text-primary">
                  Platform
                </Link>
              </li>
              <li>
                <Link href="#suite" className="hover:text-primary">
                  Suite
                </Link>
              </li>
              <li>
                <Link href="#models" className="hover:text-primary">
                  Engagement models
                </Link>
              </li>
              <li>
                <Link href="/admin" className="hover:text-primary">
                  Operator console
                </Link>
              </li>
              <li>
                <Link href="/agent" className="hover:text-primary">
                  Agent desk
                </Link>
              </li>
            </ul>
          </div>
          <div>
            <p className="text-sm font-medium text-foreground">Solutions</p>
            <ul className="mt-3 space-y-2 text-sm text-muted-foreground">
              <li>
                <Link href="#solutions" className="hover:text-primary">
                  Cafés & venues
                </Link>
              </li>
              <li>
                <Link href="#solutions" className="hover:text-primary">
                  Campuses & estates
                </Link>
              </li>
              <li>
                <Link href="#solutions" className="hover:text-primary">
                  WISPs & resellers
                </Link>
              </li>
              <li>
                <Link href="#how" className="hover:text-primary">
                  How it works
                </Link>
              </li>
            </ul>
          </div>
          <div>
            <p className="text-sm font-medium text-foreground">Company</p>
            <ul className="mt-3 space-y-2 text-sm text-muted-foreground">
              <li>Salanium Technologies</li>
              <li>
                <Link href="/get-started" className="hover:text-primary">
                  Request access
                </Link>
              </li>
              <li>
                <Link href="/login" className="hover:text-primary">
                  Sign in
                </Link>
              </li>
            </ul>
          </div>
        </div>
        <Separator className="my-8" />
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <p className="text-xs text-muted-foreground">
            © {new Date().getFullYear()} Salanium Technologies. Syntropy is a
            product of Salanium Technologies.
          </p>
          <p className="font-mono text-[10px] tracking-wide text-muted-foreground uppercase">
            MikroTik · FreeRADIUS · WireGuard · Paystack · Monnify · OPay
          </p>
        </div>
      </div>
    </footer>
  );
}
