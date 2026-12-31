import { describe, expect, it, vi } from "vitest";
import { BuilderError } from "./builder";
import { decodeCopyJob, whenPrepared } from "./copies";

const preparing = () => Promise.reject(new BuilderError("service_files_preparing"));

describe("waiting for a service to get a title's files", () => {
  it("asks again until the files are there", async () => {
    const ask = vi.fn<() => Promise<string>>().mockResolvedValue("plan");
    ask.mockImplementationOnce(preparing).mockImplementationOnce(preparing);
    const waiting = vi.fn();
    expect(await whenPrepared(ask, () => true, waiting, 0)).toBe("plan");
    expect(ask).toHaveBeenCalledTimes(3);
    expect(waiting).toHaveBeenCalledTimes(2);
  });

  it("says how far the service is, and waits on when it cannot be read", async () => {
    const downloading = { state: "downloading", ahead: 0, received: 5, total: 9 };
    const answers = [downloading, null, undefined, { ...downloading, state: "odd" }, { ahead: 1 }];
    const ask = vi.fn<() => Promise<string>>().mockResolvedValue("plan");
    for (const progress of answers)
      ask.mockRejectedValueOnce(new BuilderError("service_files_preparing", [], progress));
    const seen: unknown[] = [];
    expect(
      await whenPrepared(
        ask,
        () => true,
        (progress) => seen.push(progress),
        0,
      ),
    ).toBe("plan");
    expect(seen).toEqual([downloading, null, null, null, null]);
  });

  it("stops asking once the parent goes back or chooses again", async () => {
    let wanted = true;
    const ask = vi.fn<() => Promise<string>>().mockImplementation(preparing);
    const stop = () => (wanted = false);
    expect(await whenPrepared(ask, () => wanted, stop, 0)).toBeNull();
    expect(ask).toHaveBeenCalledTimes(1);
  });

  it("does not wait for a title that cannot be copied", async () => {
    const refused = new BuilderError("service_files_unavailable");
    const ask = vi.fn<() => Promise<string>>().mockRejectedValue(refused);
    await expect(
      whenPrepared(
        ask,
        () => true,
        () => {},
        0,
      ),
    ).rejects.toBe(refused);
    expect(ask).toHaveBeenCalledTimes(1);
  });

  it("reads a piece that waits for the service", () => {
    const piece = { id: "p1", number: 1, title: "", state: "preparing", audio: null, error: "" };
    const job = { id: "j1", service: 1, item: "book", pieces: [piece] };
    expect(decodeCopyJob(job).pieces[0]?.state).toBe("preparing");
  });
});
