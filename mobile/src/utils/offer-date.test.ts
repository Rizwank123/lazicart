import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { localDateString, offerDate, offerWindow } from "./offer-date.ts";

process.env.TZ = "Asia/Kolkata";

describe("offerDate", () => {
  it("converts the start of a local calendar day to UTC", () => {
    assert.equal(offerDate("2026-02-10", false), "2026-02-09T18:30:00.000Z");
  });

  it("converts the end of a local calendar day to UTC", () => {
    assert.equal(offerDate("2026-02-10", true), "2026-02-10T18:29:59.999Z");
  });

  it("accepts a leap day", () => {
    assert.equal(offerDate("2024-02-29", false), "2024-02-28T18:30:00.000Z");
  });

  it("rejects malformed dates", () => {
    for (const value of ["", "2026-2-10", "10-02-2026", "2026/02/10", "2026-02-10T00:00:00Z"]) {
      assert.throws(() => offerDate(value, false), /Offer dates must use YYYY-MM-DD/);
    }
  });

  it("rejects impossible calendar dates", () => {
    for (const value of ["2026-02-30", "2025-02-29", "2026-13-01", "2026-00-10", "2026-01-00", "0026-01-01"]) {
      assert.throws(() => offerDate(value, false), /Offer date is not a valid calendar date/);
    }
  });
});

describe("offerWindow", () => {
  it("accepts a single local day", () => {
    const window = offerWindow("2026-02-10", "2026-02-10");
    assert.ok(new Date(window.startsAt).getTime() < new Date(window.endsAt).getTime());
  });

  it("rejects a reversed window", () => {
    assert.throws(() => offerWindow("2026-02-11", "2026-02-10"), /The offer end date must be after its start date/);
  });
});

describe("localDateString", () => {
  it("formats a local calendar day", () => {
    assert.equal(localDateString(new Date(2026, 1, 3)), "2026-02-03");
  });
});
