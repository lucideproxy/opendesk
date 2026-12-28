import { afterEach, beforeEach, expect, jest, test } from "bun:test";
import type { ControlFromViewer } from "@opendesk/protocol";
import { ViewportReporter } from "../../src/session/viewport-reporter.ts";
import { openPage, type Page, reportResize, sizeVideo } from "./support/page.ts";
import { until } from "./support/until.ts";

const PICTURE = { width: 1920, height: 1080 };
const size = (width: number, height: number) => ({ type: "viewport", width, height }) as const;

let page: Page;
let sent: ControlFromViewer[];
let isPaused: boolean;
let reporter: ViewportReporter;
beforeEach(() => {
  jest.useFakeTimers();
  page = openPage();
  sent = [];
  isPaused = false;
  reporter = new ViewportReporter({
    video: page.video,
    input: page.surface,
    isPaused: () => isPaused,
    send: (message) => sent.push(message),
  });
});
afterEach(() => {
  reporter.dispose();
  page.restore();
  jest.useRealTimers();
});

function resize(width: number, height: number): void {
  sizeVideo(page.video, { width, height }, PICTURE);
  reportResize();
}

test("reports the size at once, and again on a new connection", () => {
  reporter.startOver();
  reporter.startOver();
  expect(sent).toEqual([size(800, 600), size(800, 600)]);
});

test("waits until the size settles and skips what did not change", () => {
  reporter.startOver();
  resize(820, 600);
  jest.advanceTimersByTime(400);
  resize(390, 760);
  jest.advanceTimersByTime(499);
  expect(sent).toHaveLength(1);
  jest.advanceTimersByTime(1);
  resize(400, 760);
  resize(390, 760);
  jest.advanceTimersByTime(500);
  expect(sent).toEqual([size(800, 600), size(390, 760)]);
});

test("ignores the room a phone keyboard takes", () => {
  resize(390, 760);
  reporter.startOver();
  isPaused = true;
  resize(390, 420);
  jest.advanceTimersByTime(500);
  isPaused = false;
  resize(390, 760);
  jest.advanceTimersByTime(500);
  expect(sent).toEqual([size(390, 760)]);
});

test("reports the size it ended up with once the input element is no longer inert", async () => {
  reporter.startOver();
  page.surface.setAttribute("inert", "");
  resize(390, 760);
  jest.advanceTimersByTime(500);
  expect(sent).toEqual([size(800, 600)]);
  page.surface.removeAttribute("inert");
  jest.useRealTimers();
  await until(() => sent.length > 1, "a report after inert was removed");
  expect(sent).toEqual([size(800, 600), size(390, 760)]);
});

test("reports nothing while the picture is hidden, or after it is disposed", () => {
  resize(0, 0);
  reporter.startOver();
  resize(640, 480);
  reporter.dispose();
  jest.advanceTimersByTime(500);
  expect(sent).toEqual([]);
});
