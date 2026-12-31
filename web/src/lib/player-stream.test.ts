import { describe, expect, it, vi } from "vitest";
import { watchPlayers } from "./player-stream";

class FakeStream extends EventTarget {
  close = vi.fn();
}

describe("player stream", () => {
  it("decodes replacement snapshots, detects interruption and cleans up", () => {
    const stream = new FakeStream();
    const received = vi.fn();
    const disconnected = vi.fn();
    const close = watchPlayers(received, disconnected, () => stream);
    stream.dispatchEvent(new MessageEvent("snapshot", { data: '{"status":"ready","players":[]}' }));
    expect(received).toHaveBeenCalledWith({ status: "ready", players: [] });
    stream.dispatchEvent(
      new MessageEvent("snapshot", { data: '{"status":"ready","players":[{"id":"bad"}]}' }),
    );
    stream.dispatchEvent(new Event("error"));
    stream.dispatchEvent(new Event("server-restarting"));
    expect(disconnected).toHaveBeenCalledTimes(3);
    close();
    expect(stream.close).toHaveBeenCalledOnce();
    stream.dispatchEvent(new MessageEvent("snapshot", { data: '{"status":"ready","players":[]}' }));
    stream.dispatchEvent(new Event("error"));
    expect(received).toHaveBeenCalledOnce();
    expect(disconnected).toHaveBeenCalledTimes(3);
  });

  it("rejects oversized and malformed events", () => {
    const stream = new FakeStream();
    const received = vi.fn();
    const disconnected = vi.fn();
    const close = watchPlayers(received, disconnected, () => stream);
    for (const data of ["not json", "x".repeat(512 * 1024 + 1), "null", 42]) {
      stream.dispatchEvent(new MessageEvent("snapshot", { data }));
    }
    expect(received).not.toHaveBeenCalled();
    expect(disconnected).toHaveBeenCalledTimes(4);
    close();
  });
});
