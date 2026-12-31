import { GAMEPAD_BUTTONS, GAMEPAD_STICK_RANGE, type GamepadState } from "@opendesk/protocol";

const LEFT_TRIGGER = 6;
const RIGHT_TRIGGER = 7;
const TRIGGER_RANGE = 255;

export const NEUTRAL: Readonly<GamepadState> = {
  buttons: 0,
  leftTrigger: 0,
  rightTrigger: 0,
  leftX: 0,
  leftY: 0,
  rightX: 0,
  rightY: 0,
};

const FIELDS = Object.keys(NEUTRAL) as (keyof GamepadState)[];

function scale(value: number | undefined, lowest: number, range: number): number {
  if (value === undefined || Number.isNaN(value)) return 0;
  return Math.round(Math.min(1, Math.max(lowest, value)) * range) + 0;
}

export function readState({ buttons, axes }: Pick<Gamepad, "buttons" | "axes">): GamepadState {
  const pressed = buttons.reduce((mask, { pressed: isDown }, index) => {
    return isDown && index < 32 ? mask | (1 << index) : mask;
  }, 0);
  const trigger = (index: number) => scale(buttons[index]?.value, 0, TRIGGER_RANGE);
  const stick = (index: number) => scale(axes[index], -1, GAMEPAD_STICK_RANGE);
  return {
    buttons: pressed & GAMEPAD_BUTTONS,
    leftTrigger: trigger(LEFT_TRIGGER),
    rightTrigger: trigger(RIGHT_TRIGGER),
    leftX: stick(0),
    leftY: stick(1),
    rightX: stick(2),
    rightY: stick(3),
  };
}

export function isSameState(one: GamepadState, other: GamepadState): boolean {
  return FIELDS.every((field) => one[field] === other[field]);
}
