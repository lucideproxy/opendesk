import * as v from "valibot";

export const MaxWidth = v.pipe(v.number(), v.integer(), v.minValue(320), v.maxValue(7680));
export const MaxHeight = v.pipe(v.number(), v.integer(), v.minValue(240), v.maxValue(4320));
