import type { Size } from "./content-box.ts";
import type { InputSink } from "./sink.ts";
import { USER_SELECT } from "./surface-claim.ts";
import { compareText, keyFor, textMessages } from "./typed-text.ts";

const PADDING = " ".repeat(32);
const LONGEST_DRAFT = 400;
const KEYBOARD_HEIGHT_PX = 120;
const NAMED_KEY =
  /^(Enter|Tab|Escape|Delete|Home|End|PageUp|PageDown|Arrow(Up|Down|Left|Right)|F\d{1,2})$/;

export type ModifierKey = "ShiftLeft" | "ControlLeft" | "AltLeft" | "MetaLeft";
export type KeyboardState = { open: boolean; modifiers: readonly ModifierKey[] };

export type ScreenKeyboardOptions = {
  surface: HTMLElement;
  sink: InputSink;
  changed: (state: KeyboardState) => void;
};

export class ScreenKeyboard {
  private field: HTMLTextAreaElement | null = null;
  private draft = PADDING;
  private isFocused = false;
  private shortestView: Size | null = null;
  private readonly modifiers = new Set<ModifierKey>();
  private readonly lifetime = new AbortController();

  constructor(private readonly options: ScreenKeyboardOptions) {}

  get isOpen(): boolean {
    return this.isFocused;
  }

  open(): void {
    if (this.lifetime.signal.aborted) return;
    this.field ??= this.createField();
    this.startOver();
    this.field.focus({ preventScroll: true });
  }

  close(): void {
    this.field?.blur();
  }

  press(code: string): void {
    this.stroke(code, false);
    this.startOver();
  }

  toggleModifier(modifier: ModifierKey): void {
    if (!this.modifiers.delete(modifier)) this.modifiers.add(modifier);
    this.announce();
  }

  startOver(): void {
    this.draft = PADDING;
    if (!this.field) return;
    this.field.value = PADDING;
    this.field.setSelectionRange(PADDING.length, PADDING.length);
  }

  dispose(): void {
    this.close();
    this.letGoOfModifiers();
    this.lifetime.abort();
    this.field?.remove();
    this.field = null;
  }

  private createField(): HTMLTextAreaElement {
    const { surface } = this.options;
    const { signal } = this.lifetime;
    const field = surface.ownerDocument.createElement("textarea");
    const attributes = {
      "aria-label": "Type on the remote computer",
      autocapitalize: "none",
      autocomplete: "off",
      autocorrect: "off",
      spellcheck: "false",
      tabindex: "-1",
    };
    for (const [name, value] of Object.entries(attributes)) field.setAttribute(name, value);
    Object.assign(field.style, {
      position: "fixed",
      inset: "0 auto auto 0",
      width: "1px",
      height: "1px",
      padding: "0",
      border: "0",
      opacity: "0",
      resize: "none",
      fontSize: "16px",
      pointerEvents: "none",
    });
    field.style.setProperty(USER_SELECT, "text");
    field.addEventListener("focus", () => this.follow(true), { signal });
    field.addEventListener("blur", () => this.follow(false), { signal });
    field.addEventListener("keydown", (event) => this.receiveKey(event), { signal });
    field.addEventListener("keyup", (event) => event.stopPropagation(), { signal });
    field.addEventListener("input", (event) => this.receiveInput(event), { signal });
    surface.ownerDocument.defaultView?.visualViewport?.addEventListener(
      "resize",
      () => this.closeWhenHidden(),
      { signal },
    );
    surface.append(field);
    return field;
  }

  private follow(isFocused: boolean): void {
    this.isFocused = isFocused;
    this.shortestView = null;
    if (!isFocused) this.modifiers.clear();
    this.announce();
  }

  private closeWhenHidden(): void {
    const viewport = this.field?.ownerDocument.defaultView?.visualViewport;
    if (!this.isFocused || !viewport) return;
    const { width, height } = viewport;
    const shortest = this.shortestView;
    if (shortest?.width !== width || height < shortest.height)
      this.shortestView = { width, height };
    else if (height > shortest.height + KEYBOARD_HEIGHT_PX) this.close();
  }

  private announce(): void {
    this.options.changed({ open: this.isFocused, modifiers: [...this.modifiers] });
  }

  private receiveKey(event: KeyboardEvent): void {
    event.stopPropagation();
    if (event.isComposing) return;
    const { key } = event;
    const isChord = this.modifiers.size > 0 || event.ctrlKey || event.metaKey;
    const isNamed = NAMED_KEY.test(key) || ((isChord || event.altKey) && key === "Backspace");
    const stroke = isNamed ? { code: key, isShifted: event.shiftKey } : isChord && keyFor(key);
    if (!stroke) return;
    event.preventDefault();
    if (event.ctrlKey) this.modifiers.add("ControlLeft");
    if (event.metaKey) this.modifiers.add("MetaLeft");
    if (event.altKey && isNamed) this.modifiers.add("AltLeft");
    this.stroke(stroke.code, stroke.isShifted);
    this.startOver();
  }

  private receiveInput(event: InputEvent): void {
    const value = this.field?.value ?? "";
    const { kept, removed, added } = compareText(this.draft, value);
    this.draft = value;
    const paddingLost = Math.min(Math.max(PADDING.length - kept, 0), removed);
    const deletions = paddingLost > 0 ? removed - paddingLost + 1 : removed;
    for (let count = 0; count < deletions; count += 1) this.stroke("Backspace", false);
    this.type(added);
    const isWornOut = kept < PADDING.length / 2 || value.length > LONGEST_DRAFT;
    if (!event.isComposing && (isWornOut || added.includes("\n"))) this.startOver();
  }

  private type(text: string): void {
    const chord = this.modifiers.size > 0 ? keyFor(text) : null;
    if (chord) {
      this.stroke(chord.code, chord.isShifted);
      this.startOver();
      return;
    }
    for (const [index, line] of text.split("\n").entries()) {
      if (index > 0) this.stroke("Enter", false);
      if (line === " ") {
        this.stroke("Space", false);
        continue;
      }
      for (const part of textMessages(line)) {
        this.options.sink.sendControl({ type: "text", text: part });
        this.letGoOfModifiers();
      }
    }
  }

  private stroke(code: string, isShifted: boolean): void {
    const held = new Set<string>(this.modifiers);
    if (isShifted) held.add("ShiftLeft");
    const send = (key: string, down: boolean) =>
      this.options.sink.sendControl({ type: "key", code: key, down });
    for (const modifier of held) send(modifier, true);
    send(code, true);
    send(code, false);
    for (const modifier of [...held].toReversed()) send(modifier, false);
    this.letGoOfModifiers();
  }

  private letGoOfModifiers(): void {
    if (this.modifiers.size === 0) return;
    this.modifiers.clear();
    this.announce();
  }
}
