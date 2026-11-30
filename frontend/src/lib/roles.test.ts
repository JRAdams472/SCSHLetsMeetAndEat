import { describe, expect, it } from "vitest";
import { canAdminister, isSuperuser, roleLabel, ATTESTATION_METHODS } from "./roles";

describe("roles helpers", () => {
  it("admins and superusers can administer", () => {
    expect(canAdminister("admin")).toBe(true);
    expect(canAdminister("superuser")).toBe(true);
    expect(canAdminister("member")).toBe(false);
    expect(canAdminister("host")).toBe(false);
    expect(canAdminister("")).toBe(false);
  });

  it("only the superuser passes isSuperuser", () => {
    expect(isSuperuser("superuser")).toBe(true);
    expect(isSuperuser("admin")).toBe(false);
    expect(isSuperuser("member")).toBe(false);
  });

  it("labels privileged roles only", () => {
    expect(roleLabel("superuser")).toBe("Superuser");
    expect(roleLabel("admin")).toBe("Administrator");
    expect(roleLabel("member")).toBeNull();
  });

  it("attestation methods match the backend allow-list", () => {
    expect(ATTESTATION_METHODS.map((m) => m.value)).toEqual(["in-person", "phone", "video"]);
  });
});
