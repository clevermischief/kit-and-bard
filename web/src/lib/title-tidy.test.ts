import { describe, expect, it } from "vitest";
import { tidyTitles, unscramble } from "./title-tidy";

// The answers here were written out by hand from what a parent would want each title to be.
describe("tidyTitles", () => {
  it("takes the track numbers and the book's name off ripped file names", () => {
    expect(
      tidyTitles([
        "01 - The Hobbit - An Unexpected Party",
        "02 - The Hobbit - Roast Mutton",
        "03 - The Hobbit - A Short Rest",
      ]),
    ).toEqual(["An Unexpected Party", "Roast Mutton", "A Short Rest"]);
    expect(tidyTitles(["01 Intro", "02 The Wood", "03 Home"])).toEqual([
      "Intro",
      "The Wood",
      "Home",
    ]);
    expect(tidyTitles(["(01) Intro", "[02] The Wood", "03. Home", "04_The_End"])).toEqual([
      "Intro",
      "The Wood",
      "Home",
      "The End",
    ]);
  });

  it("reads a disc and track number as one", () => {
    expect(tidyTitles(["1-01 Intro", "1-02 The Road", "2-01 The River"])).toEqual([
      "Intro",
      "The Road",
      "The River",
    ]);
  });

  it("writes Chapter 01 as Chapter 1 and file-name marks as spaces", () => {
    expect(tidyTitles(["Chapter_01", "Chapter_02", "Chapter_10"])).toEqual([
      "Chapter 1",
      "Chapter 2",
      "Chapter 10",
    ]);
    expect(tidyTitles(["The.Gruffalo.Part.01"])).toEqual(["The Gruffalo Part 1"]);
    expect(tidyTitles(["Track 007", "CD1", "Part02 The Return", "Chapter 10", "Book 0"])).toEqual([
      "Track 7",
      "CD 1",
      "Part 2 The Return",
      "Chapter 10",
      "Book 0",
    ]);
    expect(tidyTitles(["My%20Story"])).toEqual(["My Story"]);
  });

  it("puts scrambled letters right and leaves real ones alone", () => {
    expect(tidyTitles(["CafÃ© del Mar", "El NiÃ±o", "Itâ€™s Time"])).toEqual([
      "Café del Mar",
      "El Niño",
      "It’s Time",
    ]);
    expect(tidyTitles(["Café", "NÃO", "Señor Ñandú", "日本語"])).toEqual([
      "Café",
      "NÃO",
      "Señor Ñandú",
      "日本語",
    ]);
    // "à" is the bytes 0xC3 0xA0, and 0xA0 read as Windows-1252 is a no-break space.
    expect(unscramble("FranÃ§ois â€“ DÃ©jÃ\u00a0 vu")).toBe("François – Déjà vu");
    // With that space lost the bytes are no longer valid, so the title is left as it is.
    expect(unscramble("DÃ©jÃ  vu")).toBe("DÃ©jÃ  vu");
    expect(unscramble("Plain title")).toBe("Plain title");
  });

  it("keeps a number that is part of a name", () => {
    const stories = ["101 Dalmatians", "Peter Pan", "Bambi"];
    expect(tidyTitles(stories)).toEqual(stories);
    // The number is all that tells these apart.
    expect(tidyTitles(["1 Fish", "2 Fish"])).toEqual(["1 Fish", "2 Fish"]);
    // A year is not a track number, and neither is a number that runs into a word.
    expect(tidyTitles(["2001 A Space Odyssey", "2010 Odyssey Two"])).toEqual([
      "2001 A Space Odyssey",
      "2010 Odyssey Two",
    ]);
    expect(tidyTitles(["1st Day", "2nd Day"])).toEqual(["1st Day", "2nd Day"]);
    // Track numbers rise down the list; these do not.
    expect(tidyTitles(["3 Little Pigs", "1 Big Wolf"])).toEqual(["3 Little Pigs", "1 Big Wolf"]);
  });

  it("takes a shared ending off, and a shared name only from three titles on", () => {
    expect(
      tidyTitles(["Chapter 1 (Unabridged)", "Chapter 2 (Unabridged)", "Chapter 3 (Unabridged)"]),
    ).toEqual(["Chapter 1", "Chapter 2", "Chapter 3"]);
    expect(
      tidyTitles([
        "Winnie-the-Pooh: In Which We Are Introduced",
        "Winnie-the-Pooh: In Which Pooh Goes Visiting",
        "Winnie-the-Pooh: In Which Pooh and Piglet Go Hunting",
      ]),
    ).toEqual([
      "In Which We Are Introduced",
      "In Which Pooh Goes Visiting",
      "In Which Pooh and Piglet Go Hunting",
    ]);
    const two = ["Frog and Toad - Spring", "Frog and Toad - The Story"];
    expect(tidyTitles(two)).toEqual(two);
    // What titles share must end at a join: "Chapter " is not a book's name.
    const chapters = ["Chapter 1", "Chapter 2", "Chapter 3"];
    expect(tidyTitles(chapters)).toEqual(chapters);
    // A title that is all of the shared name would be left empty, so nothing is taken.
    const whole = ["The Hobbit - ", "The Hobbit - Two", "The Hobbit - Three"];
    expect(tidyTitles(whole)).toEqual(["The Hobbit", "The Hobbit - Two", "The Hobbit - Three"]);
  });

  it("never empties a title, and changes nothing the second time", () => {
    expect(tidyTitles(["---"])).toEqual(["---"]);
    expect(tidyTitles([""])).toEqual([""]);
    expect(tidyTitles([])).toEqual([]);
    const once = tidyTitles([
      "01 - The Hobbit - An Unexpected Party",
      "02 - The Hobbit - Roast Mutton",
      "03 - The Hobbit - A Short Rest",
    ]);
    expect(tidyTitles(once)).toEqual(once);
  });
});
