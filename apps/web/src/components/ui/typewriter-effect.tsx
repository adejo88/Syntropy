"use client";

import { useEffect, useState } from "react";
import { cn } from "@/lib/utils";

export type TypewriterWord = {
  text: string;
  className?: string;
};

type TypewriterEffectProps = {
  words: TypewriterWord[];
  className?: string;
  cursorClassName?: string;
};

export function TypewriterEffect({
  words,
  className,
  cursorClassName,
}: TypewriterEffectProps) {
  const [mounted, setMounted] = useState(false);
  const [displayedWords, setDisplayedWords] = useState<
    { text: string; className?: string }[]
  >([]);

  useEffect(() => {
    setMounted(true);
  }, []);

  // Split words into characters for smooth typing reveal
  const wordsArray = words.map((word) => ({
    ...word,
    text: word.text.split(""),
  }));

  return (
    <div
      className={cn(
        "inline-flex flex-wrap items-center justify-center gap-x-2.5",
        className,
      )}
    >
      {wordsArray.map((word, wordIdx) => (
        <span key={`word-${wordIdx}`} className="inline-block whitespace-nowrap">
          {word.text.map((char, charIdx) => {
            const totalPreviousChars = wordsArray
              .slice(0, wordIdx)
              .reduce((acc, curr) => acc + curr.text.length, 0);
            const globalCharIndex = totalPreviousChars + charIdx;

            return (
              <span
                key={`char-${charIdx}`}
                className={cn(
                  "inline-block transition-all ease-out",
                  word.className,
                  mounted
                    ? "opacity-100 translate-y-0 scale-100"
                    : "opacity-0 translate-y-2 scale-90",
                )}
                style={{
                  transitionDuration: "0.2s",
                  transitionDelay: `${globalCharIndex * 0.04}s`,
                }}
              >
                {char}
              </span>
            );
          })}
        </span>
      ))}
      <span
        className={cn(
          "inline-block h-8 w-[3px] sm:h-12 lg:h-14 bg-primary animate-pulse ml-0.5",
          cursorClassName,
        )}
      />
    </div>
  );
}

export function TypewriterEffectSmooth({
  words,
  className,
  cursorClassName,
}: TypewriterEffectProps) {
  const [mounted, setMounted] = useState(false);

  useEffect(() => {
    setMounted(true);
  }, []);

  return (
    <div
      className={cn(
        "inline-flex flex-wrap items-center justify-center gap-x-2.5",
        className,
      )}
    >
      {words.map((word, idx) => (
        <span
          key={`smooth-word-${idx}`}
          className={cn("inline-block whitespace-nowrap", word.className)}
        >
          {word.text}
        </span>
      ))}
      <span
        className={cn(
          "inline-block h-8 w-[3px] sm:h-12 lg:h-14 bg-primary animate-pulse ml-0.5",
          cursorClassName,
        )}
      />
    </div>
  );
}
