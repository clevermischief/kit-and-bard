import { expect, it } from "vitest";
import cases from "../../../internal/yoto/testdata/provider-card-ids.json";
import { inspectableCard, providerCardID, savedCardRef, validCardID } from "./card-id";

it("agrees with provider acceptance and can read older local references", () => {
  for (const id of cases.valid) expect(providerCardID(id)).toBe(id);
  for (const id of cases.invalid) expect(validCardID(id)).toBe(false);
  expect(inspectableCard("A-B", true)).toBe(false);
  expect(inspectableCard("B1", true)).toBe(true);
  expect(savedCardRef("A-B")).toBe("A-B");
  expect(() => providerCardID("A-B")).toThrow();
});
