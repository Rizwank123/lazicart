const OFFER_DATE_PATTERN = /^(\d{4})-(\d{2})-(\d{2})$/;

/** Format a date as the local YYYY-MM-DD calendar day. */
export function localDateString(date: Date): string {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

/**
 * Convert a local YYYY-MM-DD calendar day into a UTC timestamp.
 *
 * Start dates use local midnight and end dates use the last local
 * millisecond of the day, so an offer covers the whole selected local day.
 * Impossible calendar dates are rejected instead of being normalized.
 */
export function offerDate(value: string, endOfDay: boolean): string {
  const normalized = value.trim();
  const match = OFFER_DATE_PATTERN.exec(normalized);
  if (!match) {
    throw new Error("Offer dates must use YYYY-MM-DD");
  }

  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  const date = new Date(year, month - 1, day, endOfDay ? 23 : 0, endOfDay ? 59 : 0, endOfDay ? 59 : 0, endOfDay ? 999 : 0);
  if (
    Number.isNaN(date.getTime()) ||
    date.getFullYear() !== year ||
    date.getMonth() !== month - 1 ||
    date.getDate() !== day
  ) {
    throw new Error("Offer date is not a valid calendar date");
  }

  return date.toISOString();
}

/** Build an offer window and reject reversed or empty windows. */
export function offerWindow(startsOn: string, endsOn: string) {
  const startsAt = offerDate(startsOn, false);
  const endsAt = offerDate(endsOn, true);
  if (new Date(endsAt).getTime() <= new Date(startsAt).getTime()) {
    throw new Error("The offer end date must be after its start date");
  }

  return { startsAt, endsAt };
}
