import type { NoticeCode, OpenDeskError } from "@opendesk/react";
import { TriangleAlert, X } from "lucide-react";
import { Alert, AlertAction, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";

type BannerProps = {
  machineName: string;
  notice: NoticeCode | null;
  problem: OpenDeskError | null;
  onDismiss: () => void;
};

function bannerText({ machineName, notice, problem }: Omit<BannerProps, "onDismiss">) {
  if (problem?.code === "playback-blocked") {
    return "The browser held the video back. Click the screen to start it.";
  }
  if (problem?.code === "sound-blocked") {
    return "The browser held the sound back. Turn Sound on again to hear it.";
  }
  if (problem?.code === "keyboard-lock-failed") {
    return "System shortcuts stay with this computer while you're in full screen.";
  }
  if (notice === "screen-permission-missing") {
    return `${machineName} hasn't allowed screen recording, so there may be no picture. Allow it there.`;
  }
  if (notice === "input-permission-missing") {
    return `${machineName} hasn't allowed control, so clicks and keys do nothing. Allow it there.`;
  }
  return null;
}

export function SessionBanners({ onDismiss, ...rest }: BannerProps) {
  const text = bannerText(rest);
  if (!text) return null;
  return (
    <Alert className="absolute bottom-3 left-3 z-20 pointer-coarse:bottom-18 w-[min(26rem,calc(100%-1.5rem))] pr-11">
      <TriangleAlert aria-hidden="true" className="text-warning" />
      <AlertTitle className="font-normal">{text}</AlertTitle>
      <AlertAction className="top-1 right-1">
        <Button variant="ghost" size="icon-sm" aria-label="Dismiss" onClick={onDismiss}>
          <X aria-hidden="true" />
        </Button>
      </AlertAction>
    </Alert>
  );
}
