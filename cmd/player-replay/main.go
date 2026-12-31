// Command player-replay evaluates local pseudonymous MQTT captures offline.
// It never reads .env, tokens or account settings, and never opens a socket.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"kitandbard/internal/actor"
	"kitandbard/internal/server"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], os.Stdout)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "player-replay:", err)
		os.Exit(1)
	}
}

type frameJSON struct {
	At    int64             `json:"at"`
	Fleet server.PlayerList `json:"fleet"`
}

type summaryJSON struct {
	Frames  int64 `json:"frames"`
	Players int64 `json:"players"`
}

func run(ctx context.Context, args []string, output io.Writer) error {
	flags := flag.NewFlagSet("player-replay", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	summary := flags.Bool("summary", false, "print counts only, without titles or player data")
	if flags.Parse(args) != nil || flags.NArg() != 1 {
		return errors.New("usage: player-replay [-summary] <captures.jsonl>")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	file, err := openInput(ctx, flags.Arg(0))
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	encoder := json.NewEncoder(output)
	var counts summaryJSON
	err = actor.Replay(ctx, file, func(ctx context.Context, frame actor.Frame) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		counts.Frames++
		counts.Players = int64(len(frame.Players))
		if *summary {
			return nil
		}
		return writeFrame(ctx, encoder, frame)
	})
	if err != nil {
		return err
	}
	if *summary && encoder.Encode(counts) != nil {
		return errors.New("cannot write replay summary")
	}
	return nil
}

func openInput(ctx context.Context, path string) (*os.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("replay input must be a readable regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open replay input")
	}
	return file, nil
}

func writeFrame(ctx context.Context, encoder *json.Encoder, frame actor.Frame) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	players := make([]server.PlayerView, 0, len(frame.Players))
	for _, p := range frame.Players {
		players = append(players, server.ProjectPlayer(p, nil))
	}
	if encoder.Encode(frameJSON{At: frame.At.UnixMilli(), Fleet: server.PlayerList{Status: "ready", Players: players}}) != nil {
		return errors.New("cannot write replay output")
	}
	return nil
}
