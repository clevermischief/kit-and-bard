// Why a picture the parent gave could not be used, in their language.
import { m } from "./paraglide/messages.js";

export function pictureError(code: string): string {
  switch (code) {
    case "picture_too_large":
      return m.pixel_picture_too_large();
    case "picture_not_image":
      return m.pixel_picture_not_image();
    case "picture_unavailable":
      return m.pixel_picture_unavailable();
    case "invalid_builder_request":
      return m.pixel_picture_bad_address();
    default:
      return m.pixel_picture_unreadable();
  }
}
