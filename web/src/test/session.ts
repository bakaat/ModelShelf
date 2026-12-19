import type { User } from "../api/types";

export const adminUser: User = {
  id: 1,
  username: "boss",
  name: "Boss",
  is_admin: true,
  is_owner: true,
};

export const standardUser: User = {
  id: 2,
  username: "bob",
  name: "Bob",
  is_admin: false,
  is_owner: false,
};

// Response for GET /api/session. Pass partial overrides, or null for logged out.
export function sessionJson(user: Partial<User> | null, allowSignup = false): Response {
  const full = user === null ? null : { ...standardUser, ...user };
  return new Response(JSON.stringify({ user: full, allow_signup: allowSignup }), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}
