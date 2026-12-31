import { describe, expect, it } from "vitest";
import { chapterLabels, labelChanges, numberFrom, numeralFor, placeOnCard } from "./chapter-labels";

// The answers here were written out by hand from the titles, as a reader would number them.
describe("chapterLabels", () => {
  it("numbers the story and gives letters to what is around it", () => {
    expect(
      chapterLabels([
        "Opening Credits",
        "Prologue",
        "Chapter 1",
        "Chapter 2",
        "Epilogue",
        "End Credits",
      ]),
    ).toEqual(["C", "P", "1", "2", "E", "C"]);
    expect(chapterLabels(["Introduction", "The Departure", "A Long Road", "Home Again"])).toEqual([
      "I",
      "1",
      "2",
      "3",
    ]);
    expect(chapterLabels(["Foreword", "Chapter 1", "Afterword", "Author's Note"])).toEqual([
      "I",
      "1",
      "A",
      "A",
    ]);
  });

  it("starts again at each book of several", () => {
    expect(
      chapterLabels([
        "Book 1 - Chapter 1",
        "Book 1 - Chapter 2",
        "Book 2 - Chapter 1",
        "Book 2 - Chapter 2",
      ]),
    ).toEqual(["1", "2", "1", "2"]);
  });

  it("reads numbers written as words and as Roman numerals", () => {
    expect(
      chapterLabels([
        "Chapter One",
        "Chapter Two",
        "Chapter Twenty-One",
        "Chapter IV",
        "Part Three",
      ]),
    ).toEqual(["1", "2", "21", "4", "3"]);
    expect(chapterLabels(["Chapter01", "Ch. 2", "Chapter Three The Wood"])).toEqual([
      "1",
      "2",
      "3",
    ]);
    expect(numberFrom("ninety nine")).toBe(99);
    expect(numberFrom("XIV")).toBe(14);
    expect(numberFrom("of the")).toBeNull();
  });

  it("counts on from the chapter before when a title names no number", () => {
    expect(chapterLabels(["Chapter 7", "Interlude", "Chapter 9"])).toEqual(["7", "8", "9"]);
    expect(chapterLabels(["Chapter 3: An Introduction to Flying", "Epilogue Part 2"])).toEqual([
      "3",
      "E",
    ]);
  });

  it("takes a number at the start only when every chapter has one", () => {
    expect(chapterLabels(["05 The Storm", "06 The Calm", "07 Home"])).toEqual(["5", "6", "7"]);
    expect(chapterLabels(["01 Prologue", "02 Chapter 1", "03 Chapter 2"])).toEqual(["P", "1", "2"]);
    // File names that carry the book's name too, before they are tidied.
    expect(
      chapterLabels([
        "01 - The Wood - Opening Credits",
        "02 - The Wood - Prologue",
        "03 - The Wood - Chapter 01",
        "04 - The Wood - Chapter 02",
        "05 - The Wood - Epilogue",
      ]),
    ).toEqual(["C", "P", "1", "2", "E"]);
    // A chapter that only mentions an epilogue is a chapter.
    expect(chapterLabels(["Chapter 3: Epilogue of a Dream", "The Wood - Epilogue Again"])).toEqual([
      "3",
      "4",
    ]);
    // Separate stories: "3 Little Pigs" is a name.
    expect(chapterLabels(["Goldilocks", "3 Little Pigs", "Cinderella"])).toEqual(["1", "2", "3"]);
    // A name inside a longer word is not a name.
    expect(chapterLabels(["Partly Cloudy", "Booking 9", "Chase 4"])).toEqual(["1", "2", "3"]);
    // "Chi" is not "Ch. I", and "Chix" is not chapter nine.
    expect(chapterLabels(["Morning", "Tai Chi", "Chix and Ducks", "Evening"])).toEqual([
      "1",
      "2",
      "3",
      "4",
    ]);
  });
});

describe("labelChanges", () => {
  const unlabelled = (titles: string[]) =>
    titles.map((title, i) => ({ title, label: "", place: i + 1 }));

  it("lists the chapters whose number is not their place", () => {
    expect(
      labelChanges(
        unlabelled([
          "Opening Credits",
          "Prologue",
          "Chapter 1",
          "Chapter 2",
          "Epilogue",
          "End Credits",
        ]),
      ),
    ).toEqual([
      { index: 0, now: "1", next: "C" },
      { index: 1, now: "2", next: "P" },
      { index: 2, now: "3", next: "1" },
      { index: 3, now: "4", next: "2" },
      { index: 4, now: "5", next: "E" },
      { index: 5, now: "6", next: "C" },
    ]);
    expect(labelChanges(unlabelled(["Chapter 1", "Chapter 2"]))).toEqual([]);
    expect(labelChanges(unlabelled(["Goldilocks", "Cinderella"]))).toEqual([]);
  });

  it("leaves a label the parent typed that is not a number", () => {
    expect(
      labelChanges([
        { title: "Prologue", label: "★", place: 1 },
        { title: "Chapter 1", label: "", place: 2 },
        { title: "Chapter 2", label: "9", place: 3 },
      ]),
    ).toEqual([
      { index: 1, now: "2", next: "1" },
      { index: 2, now: "9", next: "2" },
    ]);
  });

  it("goes by the place on the chapter's own card", () => {
    // A long book over two cards of two chapters: the second card would start at 1 again.
    const titles = ["Chapter 1", "Chapter 2", "Chapter 3", "Chapter 4"],
      plan = [{ items: 2 }, { items: 2 }];
    expect(
      labelChanges(titles.map((title, i) => ({ title, label: "", place: placeOnCard(i, plan) }))),
    ).toEqual([
      { index: 2, now: "1", next: "3" },
      { index: 3, now: "2", next: "4" },
    ]);
  });
});

describe("placeOnCard", () => {
  it("counts from the start of the chapter's card", () => {
    expect(placeOnCard(0, [])).toBe(1);
    expect(placeOnCard(4, [])).toBe(5);
    const plan = [{ items: 3 }, { items: 2 }];
    expect([0, 2, 3, 4, 5].map((i) => placeOnCard(i, plan))).toEqual([1, 3, 1, 2, 3]);
    expect(placeOnCard(5, [{ items: 5 }])).toBe(6);
  });
});

// The same table as the server's (internal/studio/numerals_test.go): both must agree.
describe("numeralFor", () => {
  it("shows the label's number, the place for no label, and nothing for other labels", () => {
    expect(numeralFor("", 4)).toBe(4);
    expect(numeralFor("  ", 9)).toBe(9);
    expect(numeralFor("7", 1)).toBe(7);
    expect(numeralFor(" 12 ", 1)).toBe(12);
    expect(numeralFor("07", 1)).toBe(7);
    for (const label of ["0", "00", "P", "1a", "123", "-1", "+1", "１", "1 2"])
      expect(numeralFor(label, 1), label).toBeNull();
  });
});
