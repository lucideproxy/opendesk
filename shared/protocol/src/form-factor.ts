import * as v from "valibot";

export const FORM_FACTOR_HEADER = "x-opendesk-form-factor";

export const FormFactor = v.picklist(["laptop", "desktop", "all-in-one", "mini", "studio"]);
export type FormFactor = v.InferOutput<typeof FormFactor>;

export function readFormFactor(header: string | null | undefined): FormFactor | null {
  return v.is(FormFactor, header) ? header : null;
}
