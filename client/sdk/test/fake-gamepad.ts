export type Controls = { down?: number[]; triggers?: [number, number]; axes?: number[] };

export function fakeGamepad(controls: Controls = {}, details: Partial<Gamepad> = {}): Gamepad {
  const { down = [], triggers = [0, 0], axes = [0, 0, 0, 0] } = controls;
  const buttons = Array.from({ length: 18 }, (_, index) => {
    const value =
      index === 6 || index === 7 ? (triggers[index - 6] ?? 0) : Number(down.includes(index));
    return { pressed: value > 0, touched: value > 0, value };
  });
  return {
    index: 0,
    id: "Test controller",
    connected: true,
    mapping: "standard",
    timestamp: 0,
    axes,
    buttons,
    ...details,
  } as unknown as Gamepad;
}
