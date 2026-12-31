// Command battery-check runs the battery estimate over an instance export, offline, to
// show whether a household's own log is enough for "hours of listening left". In Settings,
// export the data sections History and Battery observations, then:
//
//	go run ./cmd/battery-check kitandbard-export.json
//
// It reads the file only; nothing is sent anywhere and nothing is written.
package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"text/tabwriter"

	"kitandbard/internal/battery"
	"kitandbard/internal/instanceexport"
)

const maxExport = 1 << 30

type exportFile struct {
	Sections struct {
		Battery *[]instanceexport.BatteryRecord `json:"players.battery"`
		History *[]instanceexport.HistoryRecord `json:"players.history"`
	} `json:"sections"`
}

type evidence struct {
	name    string
	samples []battery.BatterySample
	plays   []battery.Listening
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: battery-check <instance export .json>")
		os.Exit(2)
	}
	file, err := os.Open(os.Args[1])
	if err == nil {
		err = run(io.LimitReader(file, maxExport), os.Stdout)
		_ = file.Close()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "battery-check:", err)
		os.Exit(1)
	}
}

func run(in io.Reader, out io.Writer) error {
	var export exportFile
	if err := json.NewDecoder(in).Decode(&export); err != nil {
		return fmt.Errorf("not an instance export: %w", err)
	}
	if export.Sections.Battery == nil {
		return errors.New("the export has no Battery observations section; select it under data")
	}
	players := group(export)
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(w, "Player\tReadings\tStretches\tListening h\tIdle h\tListening pts/h\tIdle pts/h\tAsleep pts/h\tFull battery\tReady"); err != nil {
		return err
	}
	for _, p := range players {
		e := battery.EstimateDischarge(p.samples, p.plays)
		if _, err := fmt.Fprintf(w, "%s\t%d\t%d\t%.1f\t%.1f\t%s\t%s\t%s\t%s\t%s\n", p.name, e.Readings, e.Runs, e.PlayingHours, e.AwakeHours,
			rate(e.Playing), rate(e.Awake), asleep(e), fromFull(e.Playing), ready(e)); err != nil {
			return err
		}
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if err := printBacktest(out, players); err != nil {
		return err
	}
	if export.Sections.History == nil {
		_, err := fmt.Fprintln(out, "\nNo History section: every awake minute counts as idle, so there is no listening rate. Export History too.")
		return err
	}
	return nil
}

func group(export exportFile) []*evidence {
	byID := map[string]*evidence{}
	get := func(id, name string) *evidence {
		if byID[id] == nil {
			byID[id] = &evidence{name: name}
		}
		return byID[id]
	}
	for _, r := range *export.Sections.Battery {
		p := get(r.PlayerID, r.PlayerName)
		p.samples = append(p.samples, battery.BatterySample{PlayerID: r.PlayerID, SessionID: r.SessionID, At: r.At, Battery: r.Battery, Charging: r.Charging,
			Volume: r.Volume, BatteryAt: r.BatteryAt, ChargingAt: r.ChargingAt, VolumeAt: r.VolumeAt})
	}
	if export.Sections.History != nil {
		for _, r := range *export.Sections.History {
			if p := byID[r.PlayerID]; p != nil && r.EndedAt > r.StartedAt {
				p.plays = append(p.plays, battery.Listening{Start: r.StartedAt, End: r.EndedAt})
			}
		}
	}
	result := make([]*evidence, 0, len(byID))
	for _, p := range byID {
		result = append(result, p)
	}
	slices.SortFunc(result, func(a, b *evidence) int { return cmp.Compare(a.name, b.name) })
	return result
}

func rate(r *battery.Rate) string {
	if r == nil {
		return "-"
	}
	return fmt.Sprintf("%.1f (%.1f-%.1f)", r.Mid, r.Low, r.High)
}

func asleep(e battery.Estimate) string {
	if e.Asleep == nil {
		return fmt.Sprintf("- (%d spans)", e.AsleepSpans)
	}
	return fmt.Sprintf("%.2f (%d spans)", e.Asleep.Mid, e.AsleepSpans)
}

func fromFull(r *battery.Rate) string {
	if r == nil {
		return "-"
	}
	shortest, longest := battery.ListeningLeft(100, *r)
	if shortest <= 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f-%.0f h listening", shortest, longest)
}

func ready(e battery.Estimate) string {
	if e.Confident {
		return "yes"
	}
	return "not yet"
}
