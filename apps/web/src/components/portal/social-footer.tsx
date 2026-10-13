"use client";

import type { ReactNode } from "react";
import { Globe } from "lucide-react";

export function toWhatsAppHref(raw: string, siteName?: string): string {
  const d = raw.replace(/\D/g, "");
  const n = d.length === 11 && d.startsWith("0") ? `234${d.slice(1)}` : d;
  const msg = siteName
    ? `Hello, I am at ${siteName} Wi-Fi hotspot and need assistance with my internet connection.`
    : "Hello, I am connecting to your Wi-Fi hotspot and need assistance.";
  return `https://wa.me/${n}?text=${encodeURIComponent(msg)}`;
}

export function SocialFooter({
  whatsapp,
  facebook,
  instagram,
  tiktok,
  x,
  website,
}: {
  whatsapp?: string | null;
  facebook?: string | null;
  instagram?: string | null;
  tiktok?: string | null;
  x?: string | null;
  website?: string | null;
}) {
  const socials = [
    whatsapp
      ? {
          href: toWhatsAppHref(whatsapp),
          label: "WhatsApp",
          icon: <WhatsAppMark />,
        }
      : null,
    facebook
      ? { href: facebook, label: "Facebook", icon: <FacebookMark /> }
      : null,
    instagram
      ? { href: instagram, label: "Instagram", icon: <InstagramMark /> }
      : null,
    tiktok
      ? { href: tiktok, label: "TikTok", icon: <TikTokMark /> }
      : null,
    x ? { href: x, label: "X", icon: <XMark /> } : null,
    website
      ? {
          href: website,
          label: "Website",
          icon: <Globe className="size-4 text-muted-foreground" />,
        }
      : null,
  ].filter(Boolean) as { href: string; label: string; icon: ReactNode }[];

  if (socials.length === 0) return null;
  return (
    <nav aria-label="Venue Social Links" className="flex items-center justify-center gap-2.5 pt-2">
      {socials.map((s) => (
        <a
          key={s.label}
          href={s.href}
          target="_blank"
          rel="noreferrer"
          aria-label={s.label}
          className="flex size-10 items-center justify-center rounded-none border border-border/60 bg-card/60 hover:bg-card/90 hover:border-border transition-colors text-foreground"
        >
          {s.icon}
        </a>
      ))}
    </nav>
  );
}

export function WhatsAppMark() {
  return (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden>
      <path
        fill="#25D366"
        d="M12.04 2C6.58 2 2.15 6.4 2.15 11.83c0 1.74.46 3.45 1.34 4.95L2 22l5.39-1.4a10.1 10.1 0 0 0 4.65 1.14h.01c5.46 0 9.89-4.4 9.89-9.83C21.94 6.4 17.5 2 12.04 2Z"
      />
      <path
        fill="#fff"
        d="M17.2 14.37c-.27-.14-1.6-.79-1.85-.88-.25-.09-.43-.14-.61.14-.18.27-.7.88-.86 1.06-.16.18-.32.2-.59.07-.27-.14-1.13-.42-2.16-1.33-.8-.71-1.34-1.59-1.5-1.86-.16-.27-.02-.42.12-.55.12-.12.27-.32.41-.48.14-.16.18-.27.27-.45.09-.18.05-.34-.02-.48-.07-.14-.61-1.47-.84-2.01-.22-.53-.45-.46-.61-.46h-.52c-.18 0-.48.07-.73.34-.25.27-.96.94-.96 2.29 0 1.35.98 2.66 1.12 2.84.14.18 1.93 2.95 4.68 4.14.65.28 1.16.45 1.56.58.65.21 1.25.18 1.72.11.52-.08 1.6-.65 1.83-1.28.23-.63.23-1.17.16-1.28-.07-.11-.25-.18-.52-.32Z"
      />
    </svg>
  );
}

function FacebookMark() {
  return (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden>
      <path
        fill="#1877F2"
        d="M24 12.07C24 5.41 18.63 0 12 0S0 5.41 0 12.07C0 18.1 4.39 23.09 10.13 24v-8.44H7.08v-3.49h3.05V9.41c0-3.03 1.79-4.7 4.53-4.7 1.31 0 2.68.24 2.68.24v2.97h-1.51c-1.49 0-1.95.93-1.95 1.89v2.27h3.32l-.53 3.49h-2.79V24C19.61 23.09 24 18.1 24 12.07Z"
      />
    </svg>
  );
}

function InstagramMark() {
  return (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden>
      <linearGradient id="ig" x1="0" y1="24" x2="24" y2="0">
        <stop stopColor="#f9ce34" />
        <stop offset=".5" stopColor="#ee2a7b" />
        <stop offset="1" stopColor="#6228d7" />
      </linearGradient>
      <path
        fill="url(#ig)"
        d="M12 2.16c3.2 0 3.58.01 4.85.07 3.25.15 4.77 1.69 4.92 4.92.06 1.27.07 1.65.07 4.85s-.01 3.58-.07 4.85c-.15 3.23-1.66 4.77-4.92 4.92-1.27.06-1.64.07-4.85.07s-3.58-.01-4.85-.07c-3.26-.15-4.77-1.7-4.92-4.92-.06-1.27-.07-1.64-.07-4.85s.01-3.58.07-4.85C2.38 3.92 3.9 2.38 7.15 2.23 8.42 2.17 8.8 2.16 12 2.16Zm0-2.16C8.74 0 8.33.01 7.05.07 2.7.27.27 2.69.07 7.05.01 8.33 0 8.74 0 12s.01 3.67.07 4.95c.2 4.36 2.62 6.78 6.98 6.98C8.33 23.99 8.74 24 12 24s3.67-.01 4.95-.07c4.35-.2 6.78-2.62 6.98-6.98.06-1.28.07-1.69.07-4.95s-.01-3.67-.07-4.95C23.73 2.69 21.31.27 16.95.07 15.67.01 15.26 0 12 0Z"
      />
      <circle cx="12" cy="12" r="3.2" fill="#fff" />
    </svg>
  );
}

function TikTokMark() {
  return (
    <svg viewBox="0 0 24 24" className="size-4 fill-foreground" aria-hidden>
      <path d="M19.59 6.69a4.83 4.83 0 0 1-3.77-4.25V2h-3.45v13.67a2.89 2.89 0 0 1-5.2 1.74 2.89 2.89 0 0 1 2.31-4.64c.29 0 .58.04.85.12V9.38a6.33 6.33 0 0 0-.85-.06A6.34 6.34 0 0 0 3.14 15.7a6.34 6.34 0 0 0 10.82 4.48c.32-.32.6-.68.82-1.07V10.7a8.27 8.27 0 0 0 4.81 1.54v-3.45a4.84 4.84 0 0 1-.8-.1c-.39-.1-.78-.27-1.18-.5Z" />
    </svg>
  );
}

function XMark() {
  return (
    <svg viewBox="0 0 24 24" className="size-4 fill-foreground" aria-hidden>
      <path
        d="M18.9 1.5h3.4l-7.4 8.5L24 22.5h-7.4l-5.8-7.6-6.6 7.6H.8l7.9-9.1L0 1.5h7.6l5.3 7 6-7Zm-1.2 18.9h1.9L6.4 3.4H4.4l13.3 17Z"
      />
    </svg>
  );
}
