import { useEffect, useRef } from "react";

export function useHighRefresh(active: boolean) {
  const fast = useRef(false);
  useEffect(() => {
    if (!active) return;
    let handle = 0;
    let first = 0;
    let frames = 0;

    function measure(now: number) {
      if (frames === 0) first = now;
      if (frames === 24) {
        fast.current = now - first <= 250;
        return;
      }
      frames++;
      handle = requestAnimationFrame(measure);
    }

    function start() {
      cancelAnimationFrame(handle);
      frames = 0;
      fast.current = false;
      if (!document.hidden) handle = requestAnimationFrame(measure);
    }

    start();
    window.addEventListener("resize", start);
    document.addEventListener("visibilitychange", start);
    return () => {
      cancelAnimationFrame(handle);
      window.removeEventListener("resize", start);
      document.removeEventListener("visibilitychange", start);
    };
  }, [active]);
  return fast;
}
