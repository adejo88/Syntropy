"use client";

import { useEffect, useState, useCallback } from "react";
import { cn } from "@/lib/utils";

type FlipWordsProps = {
  words: string[];
  duration?: number;
  className?: string;
};

export function FlipWords({
  words,
  duration = 3000,
  className,
}: FlipWordsProps) {
  const [currentWordIndex, setCurrentWordIndex] = useState(0);
  const [isAnimating, setIsAnimating] = useState(false);

  const startAnimation = useCallback(() => {
    setIsAnimating(true);
    setTimeout(() => {
      setCurrentWordIndex((prev) => (prev + 1) % words.length);
      setIsAnimating(false);
    }, 400);
  }, [words.length]);

  useEffect(() => {
    const interval = setInterval(() => {
      startAnimation();
    }, duration);

    return () => clearInterval(interval);
  }, [duration, startAnimation]);

  const currentWord = words[currentWordIndex];

  return (
    <span
      className={cn(
        "inline-block transition-all duration-500 ease-out",
        isAnimating
          ? "opacity-0 translate-y-2 blur-sm scale-95"
          : "opacity-100 translate-y-0 blur-0 scale-100",
        className,
      )}
    >
      {currentWord}
    </span>
  );
}
