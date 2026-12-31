// The Settings backup download: a plain ZIP or a password-encrypted 7z, built on the
// server, hashed, and fetched once.
import { record } from "./api";
import type { Offer, Ready, Spec } from "./api/types.gen";

export const BACKUP_ERRORS = [
  "password_too_short",
  "password_too_long",
  "password_characters",
  "password_common",
  "password_repetitive",
  "password_sequential",
  "password_context",
  "invalid_file_name",
  "backup_encryption_unavailable",
  "backup_media_unavailable",
] as const;

export class BackupError extends Error {
  constructor(readonly code: string) {
    super(code);
  }
}

function integer(value: unknown, min: number, max: number): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < min || value > max)
    throw new Error("invalid_response");
  return value;
}

function text(value: unknown, max: number, pattern?: RegExp): string {
  if (typeof value !== "string" || value.length > max || (pattern && !pattern.test(value)))
    throw new Error("invalid_response");
  return value;
}

export function decodeOffer(value: unknown): Offer {
  const row = record(value);
  if (typeof row["encryption"] !== "boolean" || typeof row["studio_media"] !== "boolean")
    throw new Error("invalid_response");
  return {
    encryption: row["encryption"],
    studio_media: row["studio_media"],
    default_name: text(row["default_name"], 200),
    min_password: integer(row["min_password"], 1, 1000),
    max_password: integer(row["max_password"], 1, 1000),
  };
}

export function decodeReady(value: unknown): Ready {
  const row = record(value);
  if (typeof row["encrypted"] !== "boolean") throw new Error("invalid_response");
  return {
    token: text(row["token"], 64, /^[a-f0-9]{64}$/),
    file_name: text(row["file_name"], 200, /\.(zip|7z)$/),
    size: integer(row["size"], 1, Number.MAX_SAFE_INTEGER),
    sha256: text(row["sha256"], 64, /^[a-f0-9]{64}$/),
    encrypted: row["encrypted"],
    expires_at: integer(row["expires_at"], 0, Number.MAX_SAFE_INTEGER),
  };
}

export async function getBackupOffer(): Promise<Offer> {
  const response = await fetch("/api/v1/backup", { credentials: "same-origin", cache: "no-store" });
  if (!response.ok) throw new BackupError("backup_unavailable");
  return decodeOffer(await response.json());
}

export async function buildBackup(spec: Spec): Promise<Ready> {
  const response = await fetch("/api/v1/backup", {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(spec),
  });
  const value: unknown = await response.json().catch(() => ({}));
  if (!response.ok) {
    const code = record(value)["error"];
    throw new BackupError(
      typeof code === "string" && (BACKUP_ERRORS as readonly string[]).includes(code)
        ? code
        : "backup_unavailable",
    );
  }
  return decodeReady(value);
}

export function backupURL(ready: Ready): string {
  return `/api/v1/backup/${ready.token}`;
}

/** Characters as NIST counts them: one per code point. */
export function passwordLength(password: string): number {
  return [...password].length;
}

export type FieldMark = "" | "short" | "wrong" | "good";

// passwordMark colours the password: short until it reaches the minimum, then good.
export function passwordMark(password: string, min: number, max: number): FieldMark {
  const length = passwordLength(password);
  if (length === 0) return "";
  if (length < min) return "short";
  return length > max ? "wrong" : "good";
}

// confirmMark colours the confirmation as it is typed: wrong as soon as it stops matching the
// same part of the password, good when the whole of it matches.
export function confirmMark(password: string, confirm: string): FieldMark {
  if (confirm === "") return "";
  if (!password.startsWith(confirm)) return "wrong";
  return confirm === password ? "good" : "";
}

export function formatSize(bytes: number): string {
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
