import { cn } from "cn";
import type { LucideIcon } from "lucide-react";
import type { ComponentProps } from "react";
import { Button } from "@/components/ui/button";

type ToolProps = Omit<ComponentProps<typeof Button>, "className"> & {
  icon: LucideIcon;
  className?: string;
  children: string;
};

export function Tool({ icon: Icon, className, children, ...rest }: ToolProps) {
  return (
    <Button
      variant="ghost"
      size="sm"
      className={cn("aria-pressed:bg-muted", className)}
      title={children}
      {...rest}
    >
      <Icon aria-hidden="true" />
      <span className="max-md:sr-only">{children}</span>
    </Button>
  );
}
