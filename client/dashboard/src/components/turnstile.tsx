import { useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";

type Action = "login" | "signup";
type Widget = {
  render: (
    container: HTMLElement,
    options: {
      sitekey: string;
      action: Action;
      size: "flexible";
      theme: "dark";
      appearance: "interaction-only";
      "before-interactive-callback": () => void;
      "after-interactive-callback": () => void;
      "response-field": false;
      callback: (token: string) => void;
      "expired-callback": () => void;
      "error-callback": () => boolean;
      "timeout-callback": () => void;
    },
  ) => string;
  remove: (id: string) => void;
  reset: (id: string) => void;
};

type Props = { siteKey: string; action: Action; onChange: (proof: Proof | null) => void };
export type Proof = { token: string; action: Action; siteKey: string; reset: () => void };

function widget(): Widget | undefined {
  return (window as Window & { turnstile?: Widget }).turnstile;
}

let loading: Promise<Widget> | undefined;
function loadWidget() {
  const ready = widget();
  if (ready) return Promise.resolve(ready);
  loading ??= new Promise<Widget>((resolve, reject) => {
    const script = document.createElement("script");
    function fail() {
      window.clearTimeout(timer);
      script.remove();
      loading = undefined;
      reject(new Error("Could not load verification"));
    }
    const timer = window.setTimeout(fail, 15000);
    script.async = true;
    script.src = "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";
    script.addEventListener("error", fail, { once: true });
    script.addEventListener(
      "load",
      () => {
        window.clearTimeout(timer);
        const api = widget();
        if (api) resolve(api);
        else fail();
      },
      { once: true },
    );
    document.head.append(script);
  });
  return loading;
}

export function Turnstile({ siteKey, action, onChange }: Props) {
  const host = useRef<HTMLDivElement>(null);
  const [attempt, retry] = useState(0);
  const [interactive, setInteractive] = useState(false);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let active = true;
    let id: string | undefined;
    let api: Widget | undefined;
    function fail() {
      if (active) {
        onChange(null);
        setInteractive(false);
        setFailed(true);
      }
      return true;
    }
    function reset() {
      if (!active) return;
      onChange(null);
      if (id !== undefined) api?.reset(id);
    }
    onChange(null);
    void loadWidget()
      .then((client) => {
        if (!active || !host.current) return;
        api = client;
        id = client.render(host.current, {
          sitekey: siteKey,
          action,
          size: "flexible",
          theme: "dark",
          appearance: "interaction-only",
          "before-interactive-callback": () => {
            if (active) setInteractive(true);
          },
          "after-interactive-callback": () => {
            if (active) setInteractive(false);
          },
          "response-field": false,
          callback(token) {
            if (!active) return;
            setInteractive(false);
            setFailed(false);
            onChange({ token, action, siteKey, reset });
          },
          "error-callback": fail,
          "expired-callback": reset,
          "timeout-callback": reset,
        });
      })
      .catch(fail);
    return () => {
      active = false;
      if (id !== undefined) api?.remove(id);
    };
  }, [siteKey, action, attempt, onChange]);
  return (
    <div className={interactive || failed ? undefined : "contents"}>
      <div
        ref={host}
        className={interactive ? "rounded-xl border border-border bg-muted/40 p-2" : "contents"}
      />
      {failed ? (
        <div role="alert" className="text-sm">
          Verification failed.{" "}
          <Button
            type="button"
            variant="link"
            onClick={() => {
              setFailed(false);
              retry((n) => n + 1);
            }}
          >
            Try again
          </Button>
        </div>
      ) : null}
    </div>
  );
}
