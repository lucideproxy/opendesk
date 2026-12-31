import type { ComponentProps } from "react";
import { cn } from "cn";
import { Button } from "@/components/ui/button";
import { Spinner } from "@/components/ui/spinner";

type PendingButtonProps = ComponentProps<typeof Button> & { pending: boolean };

export function PendingButton({ pending, className, children, ...rest }: PendingButtonProps) {
  return (
    <Button
      {...rest}
      className={cn("data-disabled:pointer-events-none data-disabled:opacity-50", className)}
      disabled={pending || rest.disabled}
      focusableWhenDisabled
      aria-busy={pending}
    >
      {pending ? <Spinner role="presentation" aria-hidden="true" /> : null}
      {children}
    </Button>
  );
}
