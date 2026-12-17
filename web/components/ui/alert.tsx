import * as React from "react";
import { cn } from "@/lib/cn";

export function Alert({
  className,
  tone = "destructive",
  ...props
}: React.HTMLAttributes<HTMLDivElement> & { tone?: "destructive" | "warning" | "info" }) {
  const toneClass =
    tone === "destructive"
      ? "border-destructive/40 bg-destructive/10 text-destructive"
      : tone === "warning"
        ? "border-yellow-500/40 bg-yellow-500/10 text-yellow-800 dark:text-yellow-200"
        : "border-primary/30 bg-accent text-accent-foreground";
  return (
    <div
      role="alert"
      className={cn("rounded-lg border px-4 py-3 text-sm", toneClass, className)}
      {...props}
    />
  );
}
