import { it, expect } from "vitest";
import { expiryRFC3339 } from "./key-form";
const now = Date.parse("2026-01-01T00:00:00Z");
it("converts the chosen wall clock to UTC across date boundaries", () => {
  expect(expiryRFC3339("2030-01-02", "03:30", "420", now)).toBe(
    "2030-01-01T20:30:00.000Z",
  );
  expect(expiryRFC3339("2030-01-02", "23:30", "-210", now)).toBe(
    "2030-01-03T03:00:00.000Z",
  );
  expect(expiryRFC3339("2030-01-02", "03:30", "345", now)).toBe(
    "2030-01-01T21:45:00.000Z",
  );
});
it("omits optional expiry and rejects incomplete, invalid or past dates", () => {
  expect(expiryRFC3339("", "", "420", now)).toBeUndefined();
  for (const [date, time, offset] of [
    ["2030-01-02", "", "420"],
    ["", "03:30", "420"],
    ["2030-02-30", "03:30", "420"],
    ["2030-01-01", "24:00", "420"],
    ["2030-01-01", "03:30", "999"],
    ["2030-01-01", "03:30", ""],
    ["2025-01-01", "03:30", "420"],
  ])
    expect(() => expiryRFC3339(date, time, offset, now)).toThrow();
});
