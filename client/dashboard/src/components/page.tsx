import { DitherCanvas, type DitherScene } from "@opendesk/ui";
import { type ReactNode, type Ref, useEffect, useRef } from "react";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

type PageProps = {
  title: string;
  headingRef?: Ref<HTMLHeadingElement>;
  action?: ReactNode;
  children: ReactNode;
};

export function Page({ title, headingRef, action, children }: PageProps) {
  return (
    <main className="mx-auto flex w-full max-w-3xl flex-col gap-5 px-4 py-8">
      <header className="flex min-h-8 items-center justify-between gap-4">
        <h1
          ref={headingRef}
          tabIndex={-1}
          className="text-xl font-semibold tracking-tight outline-none"
        >
          {title}
        </h1>
        {action}
      </header>
      {children}
    </main>
  );
}

export function CenteredPage({ children }: { children: ReactNode }) {
  return (
    <main className="flex flex-1 flex-col items-center justify-center gap-5 px-4 pt-8 pb-24">
      {children}
    </main>
  );
}

export function Standalone({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-dvh flex-col">
      <CenteredPage>{children}</CenteredPage>
    </div>
  );
}

type CenteredCardProps = {
  scene: DitherScene;
  seed?: string;
  title: string;
  description?: string;
  focusTitle?: boolean;
  children: ReactNode;
};

export function CenteredCard({
  scene,
  seed,
  title,
  description,
  focusTitle,
  children,
}: CenteredCardProps) {
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    if (focusTitle) heading.current?.focus();
  }, [focusTitle, title]);

  return (
    <Card className="w-full max-w-sm pt-0 [--card-spacing:--spacing(6)]">
      <DitherCanvas scene={scene} seed={seed} className="h-32 border-b" />
      <CardHeader>
        <CardTitle className="text-lg wrap-anywhere">
          <h1 ref={heading} tabIndex={-1} className="outline-none">
            {title}
          </h1>
        </CardTitle>
        {description ? <CardDescription>{description}</CardDescription> : null}
      </CardHeader>
      <CardContent className="flex flex-col gap-4">{children}</CardContent>
    </Card>
  );
}
