import { ArrowUpRight, Gamepad2 } from "lucide-react";
import { useEffect, useState } from "react";
import { Button, buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Link } from "../components/link.tsx";
import { ErrorNotice, Loading } from "../components/notice.tsx";
import { Page } from "../components/page.tsx";
import { useMachines } from "../lib/machines.tsx";
import { ConnectAction } from "./machines/connect-action.tsx";

const BUTTONS = [
  "A / ×",
  "B / ○",
  "X / □",
  "Y / △",
  "LB / L1",
  "RB / R1",
  "LT / L2",
  "RT / R2",
  "View / Share",
  "Menu / Options",
  "L3",
  "R3",
  "Up",
  "Down",
  "Left",
  "Right",
  "Home",
];

type Controller = Pick<Gamepad, "connected" | "mapping" | "axes"> & {
  buttons: readonly Pick<GamepadButton, "pressed">[];
};

export function readController(pads: readonly (Controller | null)[]): string {
  const controllers = pads.filter((pad) => pad?.connected);
  const pad = controllers.find((item) => item?.mapping === "standard");
  if (!pad)
    return controllers.length
      ? "This controller has a nonstandard layout."
      : "Press a button on your controller.";
  const pressed = pad.buttons.flatMap((button, i) =>
    button.pressed ? [BUTTONS[i] ?? `Button ${i + 1}`] : [],
  );
  const [leftX = 0, leftY = 0, rightX = 0, rightY = 0] = pad.axes
    .slice(0, 4)
    .map((axis) => (Math.abs(axis) < 0.08 ? 0 : Math.round(axis * 100)));
  if (!pressed.length && !leftX && !leftY && !rightX && !rightY)
    return "Controller ready. Move a stick or press a button.";
  if (leftX || leftY) pressed.push(`Left stick (${leftX}, ${leftY})`);
  if (rightX || rightY) pressed.push(`Right stick (${rightX}, ${rightY})`);
  return pressed.join(" · ");
}

function ControllerCheck() {
  const [checking, setChecking] = useState(false);
  const [message, setMessage] = useState("");
  useEffect(() => {
    if (!checking) return;
    function sample() {
      try {
        setMessage(readController(navigator.getGamepads()));
      } catch {
        setMessage(
          "The browser blocked controller access. Try opening this page directly over HTTPS.",
        );
        setChecking(false);
      }
    }
    function stop() {
      setMessage("");
      setChecking(false);
    }
    sample();
    const timer = window.setInterval(sample, 80);
    window.addEventListener("blur", stop);
    document.addEventListener("visibilitychange", stop);
    return () => {
      window.clearInterval(timer);
      window.removeEventListener("blur", stop);
      document.removeEventListener("visibilitychange", stop);
    };
  }, [checking]);
  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>Controller check</h2>
        </CardTitle>
        <CardDescription>
          Test buttons and sticks in this browser. Input stays on this device.
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-wrap items-center gap-3">
        <Button
          variant="outline"
          onClick={() => {
            setMessage("");
            setChecking(!checking);
          }}
        >
          <Gamepad2 aria-hidden="true" />
          {checking ? "Stop test" : "Test controller"}
        </Button>
        {message ? <span className="text-sm tabular-nums">{message}</span> : null}
      </CardContent>
    </Card>
  );
}

function CompanionMachines() {
  const { data, error, reload } = useMachines();
  const computers = data?.filter(({ platform }) => platform === "windows" || platform === "macos");
  if (error)
    return (
      <ErrorNotice
        message={error}
        action={
          <Button variant="outline" onClick={() => void reload()}>
            Try again
          </Button>
        }
      />
    );
  if (!computers) return <Loading label="Loading your machines" />;
  if (!computers.length)
    return (
      <Link href="/add" className={buttonVariants({ variant: "outline" })}>
        Add a computer
      </Link>
    );
  return (
    <ul className="divide-y">
      {computers.map((machine) => (
        <li key={machine.id} className="flex items-center justify-between gap-3 py-2">
          <div className="min-w-0">
            <p className="truncate font-medium">{machine.name}</p>
            <p className="text-xs text-muted-foreground">
              {machine.platform === "windows" ? "Windows" : "Mac"} ·{" "}
              {machine.online ? "Online" : "Offline"}
            </p>
          </div>
          <ConnectAction machine={machine} />
        </li>
      ))}
    </ul>
  );
}

export function Consoles() {
  return (
    <Page title="Consoles">
      <div className="grid gap-4 sm:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>
              <h2>Xbox</h2>
            </CardTitle>
            <CardDescription>
              Play from your Xbox in this browser. Enable remote features on your console, then sign
              in with Microsoft.
            </CardDescription>
          </CardHeader>
          <CardContent className="mt-auto">
            <a
              className={buttonVariants()}
              href="https://www.xbox.com/remoteplay"
              target="_blank"
              rel="noopener noreferrer"
            >
              Open Xbox Remote Play
              <ArrowUpRight aria-hidden="true" />
            </a>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>
              <h2>PlayStation</h2>
            </CardTitle>
            <CardDescription>
              Enable Remote Play on your PS4 or PS5. Set up Sony’s app on a Mac or Windows PC with a
              supported controller.
            </CardDescription>
          </CardHeader>
          <CardContent className="mt-auto">
            <a
              className={buttonVariants({ variant: "outline" })}
              href="https://www.playstation.com/en-us/support/games/playstation-remote-play-on-pc-and-mac/"
              target="_blank"
              rel="noopener noreferrer"
            >
              Set up PS Remote Play
              <ArrowUpRight aria-hidden="true" />
            </a>
          </CardContent>
        </Card>
      </div>
      <ControllerCheck />
      <Card>
        <CardHeader>
          <CardTitle>
            <h2>Use a connected computer</h2>
          </CardTitle>
          <CardDescription>
            OpenDesk connects to the computer running Remote Play. The extra video stream adds
            latency. The console stays linked to its official app.
          </CardDescription>
        </CardHeader>
        <CardContent className="grid gap-3">
          <CompanionMachines />
          <p className="text-xs text-muted-foreground">
            On Windows, choose Controller in the viewer before launching the app. Virtual
            controllers require an existing ViGEmBus installation and some apps may reject them.
            Macs support keyboard and mouse mapping only.
          </p>
        </CardContent>
      </Card>
    </Page>
  );
}
