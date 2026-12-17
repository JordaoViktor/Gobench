import * as React from "react";
import { cn } from "@/lib/cn";

type BadgeTone = "default" | "secondary" | "outline" | "success" | "warning" | "destructive";

const tones: Record<BadgeTone, string> = {
  default: "border-transparent bg-primary text-primary-foreground",
  secondary: "border-transparent bg-muted text-foreground",
  outline: "border-border text-foreground",
  success: "border-transparent bg-accent text-accent-foreground",
  warning: "border-transparent bg-yellow-500/15 text-yellow-700 dark:text-yellow-300",
  destructive: "border-transparent bg-destructive/15 text-destructive",
};

export function Badge({
  className,
  tone = "default",
  ...props
}: React.HTMLAttributes<HTMLSpanElement> & { tone?: BadgeTone }) {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-xs font-semibold",
        tones[tone],
        className,
      )}
      {...props}
    />
  );
}
