import { DidideskError } from "../errors.ts";
import { isInFullscreen } from "../tree-scope.ts";

type LockableKeyboard = { lock: () => Promise<void>; unlock: () => void };

function lockableKeyboard(): LockableKeyboard | null {
  const { keyboard } = navigator as Navigator & { keyboard?: Partial<LockableKeyboard> };
  return keyboard?.lock && keyboard.unlock ? (keyboard as LockableKeyboard) : null;
}

export class KeyboardLock {
  private isLocked = false;

  constructor(
    private readonly surface: HTMLElement,
    private readonly report: (error: DidideskError) => void,
  ) {}

  sync(): void {
    const isFullscreen = this.isFullscreen();
    if (isFullscreen === this.isLocked) return;
    if (isFullscreen) this.lock();
    else this.unlock();
  }

  unlock(): void {
    if (!this.isLocked) return;
    this.isLocked = false;
    lockableKeyboard()?.unlock();
  }

  private lock(): void {
    const keyboard = lockableKeyboard();
    if (!keyboard) return;
    this.isLocked = true;
    keyboard.lock().catch((cause: unknown) => {
      if (!this.isLocked) return;
      this.isLocked = false;
      this.report(
        new DidideskError("keyboard-lock-failed", "System shortcuts stay with this computer", {
          cause,
        }),
      );
    });
  }

  private isFullscreen(): boolean {
    return isInFullscreen(this.surface);
  }
}
