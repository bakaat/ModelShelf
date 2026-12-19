// Field rules shared by the account form and the setup Owner step (spec §5.2).
export const USERNAME_ERROR = "Username must be 1–32 letters or digits";
export const NAME_ERROR = "Name must be at most 64 characters";
export const PIN_ERROR = "PIN must be exactly 4 digits";
export const PIN_MISMATCH = "PINs do not match";

export const validUsername = (v: string) => /^[A-Za-z0-9]{1,32}$/.test(v);
export const validName = (v: string) => [...v.trim()].length <= 64;
export const validPin = (v: string) => /^[0-9]{4}$/.test(v);
