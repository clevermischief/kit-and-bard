package main

import (
	"fmt"
	"io"
	"math"
	"slices"
	"text/tabwriter"

	"kitandbard/internal/battery"
)

// The forecast backtest: the same replay the app uses for the track record, over the
// whole export. For each past charge, at 10 and 30 minutes in, the full time from only what
// was known then; for each listen, the level 45 minutes later.

type result []battery.ForecastCheck

func (r result) String() string {
	if len(r) == 0 {
		return "-\t-\t-\t-"
	}
	var errs, priors []float64
	inside := 0
	for _, c := range r {
		errs, priors = append(errs, math.Abs(c.Off)), append(priors, math.Abs(c.Prior))
		if c.Inside {
			inside++
		}
	}
	return fmt.Sprintf("%d\t%.0f\t%.0f\t%d%%", len(r), median(errs), median(priors), inside*100/len(r))
}

func median(v []float64) float64 {
	s := slices.Sorted(slices.Values(v))
	return s[len(s)/2]
}

func printBacktest(out io.Writer, players []*evidence) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(w, "\nForecast backtest (replayed as if live)\nPlayer\tCharge checks\tFull time off by (min)\tAssumed rates only (min)\tInside range\tListen checks\tLevel off by (pts)\tAssumed rates only (pts)\tInside range\tValidated (charge, listen)"); err != nil {
		return err
	}
	for _, p := range players {
		charge, listen := battery.ChargeChecks(p.samples, p.plays), battery.ListenChecks(p.samples, p.plays)
		validated := yes(battery.Track(charge, battery.ChargeTolerance).Validated) + ", " + yes(battery.Track(listen, battery.LevelTolerance).Validated)
		if _, err := fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", p.name, result(charge), result(listen), validated); err != nil {
			return err
		}
	}
	return w.Flush()
}

func yes(ok bool) string {
	if ok {
		return "yes"
	}
	return "no"
}
