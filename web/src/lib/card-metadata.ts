import type { CardDetail } from "./api/types.gen";
import { getLocale } from "./paraglide/runtime.js";
import { m } from "./paraglide/messages.js";

export function metadataRows(detail: CardDetail): { label: string; value: string }[] {
  const dates = new Intl.DateTimeFormat(getLocale(), { dateStyle: "medium", timeStyle: "short" });
  const date = (value: number | null) => (value === null ? m.card_unknown() : dates.format(value));
  const rows: { label: string; value: string }[] = [
    { label: m.card_meta_id(), value: detail.card.id },
    { label: m.library_added(), value: date(detail.card.added_at) },
    { label: m.library_changed(), value: date(detail.card.changed_at) },
    { label: m.library_played(), value: date(detail.card.played_at) },
  ];
  const labels: Record<string, () => string> = {
    author: m.card_meta_author,
    authors: m.card_meta_authors,
    narrators: m.card_meta_narrators,
    readBys: m.card_meta_read_by,
    category: m.card_meta_category,
    genres: m.card_meta_genres,
    musicTypes: m.card_meta_music,
    minAge: m.card_meta_min_age,
    maxAge: m.card_meta_max_age,
    languages: m.card_meta_languages,
    accent: m.card_meta_accent,
    accents: m.card_meta_accents,
    abridged: m.card_meta_abridged,
    seriestitle: m.card_meta_series,
    seriesorder: m.card_meta_series_order,
    publisher: m.card_meta_publisher,
    isbn: m.card_meta_isbn,
    copyright: m.card_meta_copyright,
    releaseDate: m.card_meta_release,
    fileSize: m.card_meta_size,
    duration: m.card_meta_seconds,
    format: m.card_meta_format,
    bitrate: m.card_meta_bitrate,
    hasStreams: m.card_meta_streams,
    status: m.card_meta_status,
    created: m.card_meta_created,
    source_card: m.card_meta_source,
    onlineOnly: m.card_meta_online,
    shuffle: m.card_meta_shuffle,
    shares: m.card_meta_shares,
  };
  for (const field of detail.metadata) {
    const label = labels[field.key];
    if (!label) continue;
    let value = field.value;
    if (value === "true") value = m.card_yes();
    else if (value === "false") value = m.card_no();
    else if (field.key === "created" && Number.isFinite(Date.parse(value)))
      value = dates.format(Date.parse(value));
    else if (field.key === "fileSize" && /^\d+$/.test(value))
      value = m.card_megabytes({
        amount: new Intl.NumberFormat(getLocale(), { maximumFractionDigits: 1 }).format(
          Number(value) / 1048576,
        ),
      });
    rows.push({ label: label(), value });
  }
  return rows;
}
