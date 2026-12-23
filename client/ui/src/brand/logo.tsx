import type { ComponentProps } from "react";
import { classNames } from "../lib/class-names";

export type LogoProps = Omit<ComponentProps<"svg">, "children"> & {
  size?: number | undefined;
  title?: string | undefined;
};

export const MARK_PATH =
  "M2 2h12v1h1v10h-1v1H9v-3h2v-1h-1V9H9V8H8V7H7V6H6V5H5V4H4v7h1v3H2v-1H1V3h1z";

export function Logo({ size = 32, title, className, ...rest }: LogoProps) {
  return (
    <svg
      {...rest}
      className={classNames("ui-logo", className)}
      width={size}
      height={size}
      viewBox="0 0 16 16"
      fill="currentColor"
      shapeRendering="crispEdges"
      role={title ? "img" : undefined}
      aria-label={title}
      aria-hidden={title ? undefined : true}
      focusable="false"
    >
      <path d={MARK_PATH} />
    </svg>
  );
}

export type WordmarkProps = Omit<ComponentProps<"span">, "children"> & {
  size?: "sm" | "md" | "lg" | undefined;
};

const MARK_SIZE = { sm: 16, md: 32, lg: 48 };

export function Wordmark({ size = "md", className, ...rest }: WordmarkProps) {
  return (
    <span {...rest} className={classNames("ui-wordmark", `ui-wordmark-${size}`, className)}>
      <Logo size={MARK_SIZE[size]} />
      <span>Dididesk</span>
    </span>
  );
}
