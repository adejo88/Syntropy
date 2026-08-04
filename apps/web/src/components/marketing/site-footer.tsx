import Link from "next/link";
import { Separator } from "@/components/ui/separator";

export function SiteFooter() {
  return (
    <footer className="border-t border-border bg-card/40">
      <div className="w-full px-6 py-12 sm:px-10 lg:px-16 xl:px-24">
        <div className="grid gap-8 sm:grid-cols-2 lg:grid-cols-4">
          <div className="space-y-3 sm:col-span-2">
            <p className="flex items-center gap-2 font-semibold">
              <span className="size-2 rounded-full bg-primary" aria-hidden />
              Syntropy
            </p>
            <p className="max-w-sm text-sm text-muted-foreground">
              Order in the network. The unified engine for network commerce — by
              Salanium Technologies.
            </p>
          </div>
          <div>
            <p className="text-sm font-medium text-foreground">Product</p>
            <ul className="mt-3 space-y-2 text-sm text-muted-foreground">
              <li>
                <Link href="#features" className="hover:text-primary">
                  Features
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
            <p className="text-sm font-medium text-foreground">Company</p>
            <ul className="mt-3 space-y-2 text-sm text-muted-foreground">
              <li>Salanium Technologies</li>
              <li>
                <a
                  href="https://github.com/salanium/syntropy"
                  className="hover:text-primary"
                >
                  GitHub
                </a>
              </li>
            </ul>
          </div>
        </div>
        <Separator className="my-8" />
        <p className="text-xs text-muted-foreground">
          © {new Date().getFullYear()} Salanium Technologies. Syntropy is a
          product of Salanium Technologies.
        </p>
      </div>
    </footer>
  );
}
