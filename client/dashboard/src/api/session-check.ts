type SessionCheck = () => Promise<void>;

let check: SessionCheck | null = null;
let running: Promise<void> | null = null;

export function setSessionCheck(next: SessionCheck): () => void {
  check = next;
  return () => {
    if (check === next) check = null;
  };
}

async function run(): Promise<void> {
  try {
    await check?.();
  } finally {
    running = null;
  }
}

export function confirmSession(): Promise<void> {
  running ??= run();
  return running;
}
