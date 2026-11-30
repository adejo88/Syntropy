"use client";

import { useEffect, useState } from "react";
import { cn } from "@/lib/utils";

type TextGenerateEffectProps = {
  words: string;
  className?: string;
  filter?: boolean;
  duration?: number;
};

export function TextGenerateEffect({
  words,
  className,
  filter = true,
  duration = 0.05,
}: TextGenerateEffectProps) {
  const [mounted, setMounted] = useState(false);
  const wordsArray = words.split(" ");

  useEffect(() => {
    setMounted(true);
  }, []);

  return (
    <span className={cn("inline-block", className)}>
      {wordsArray.map((word, idx) => (
        <span
          key={word + idx}
          className={cn(
            "inline-block transition-all ease-out",
            mounted
              ? "opacity-100 blur-0 translate-y-0"
              : "opacity-0 blur-sm translate-y-1",
          )}
          style={{
            transitionDuration: `${0.3}s`,
            transitionDelay: `${idx * duration}s`,
          }}
        >
          {word}&nbsp;
        </span>
      ))}
    </span>
  );
}
