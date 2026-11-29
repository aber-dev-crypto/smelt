package analyzer

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

// FormatJSON serializes the Report as indented JSON.
func FormatJSON(w io.Writer, rep *Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}

// FormatText prints a clear, actionable migration report for the terminal.
func FormatText(w io.Writer, rep *Report) {
	fmt.Fprintf(w, "smelt analyze — Solidity -> Gno Migration Report\n")
	fmt.Fprintf(w, "Compiler: %s | Files: %d | Contracts: %d\n\n",
		rep.Compiler, len(rep.Files), len(rep.Contracts))

	if len(rep.Contracts) > 0 {
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "CONTRACT\tKIND\tFUNCS (OK/TOTAL)\tWARNS\tHOLES\tDETERMINISTIC\tRECOMMENDED MODE")
		fmt.Fprintln(tw, "--------\t----\t----------------\t-----\t-----\t-------------\t----------------")
		for _, c := range rep.Contracts {
			fmt.Fprintf(tw, "%s\t%s\t%d/%d\t%d\t%d\t%.1f%%\t%s\n",
				c.Name, c.Kind, c.CleanFunctions, c.TotalFunctions,
				c.WarnCount, c.HoleCount, c.DeterministicPct, c.RecommendedMode)
		}
		_ = tw.Flush()
		fmt.Fprintln(w)
	}

	fmt.Fprintf(w, "Summary: %.1f%% deterministic (%d/%d clean functions, %d warns, %d holes)\n",
		rep.DeterministicPct, rep.CleanFunctions, rep.TotalFunctions, rep.WarnCount, rep.HoleCount)

	if len(rep.DetectedStandards) > 0 {
		fmt.Fprintf(w, "Detected standards / libraries: %s\n", strings.Join(rep.DetectedStandards, ", "))
	}

	if len(rep.Findings) == 0 {
		fmt.Fprintln(w, "\nNo warnings or holes. Ready for deterministic transpilation.")
		return
	}

	holes := filterFindings(rep.Findings, LevelHole)
	warns := filterFindings(rep.Findings, LevelWarn)

	if len(holes) > 0 {
		fmt.Fprintf(w, "\n[HOLES — %d] Constructs without 1:1 deterministic translation:\n", len(holes))
		for _, f := range holes {
			fmt.Fprintf(w, "  - %-26s %s\n    %s\n", f.Code, f.Location, f.Message)
			if f.Suggestion != "" {
				fmt.Fprintf(w, "    -> %s\n", f.Suggestion)
			}
		}
	}

	if len(warns) > 0 {
		fmt.Fprintf(w, "\n[WARNS — %d] Semantic nuances to review:\n", len(warns))
		for _, f := range warns {
			fmt.Fprintf(w, "  - %-26s %s\n    %s\n", f.Code, f.Location, f.Message)
			if f.Suggestion != "" {
				fmt.Fprintf(w, "    -> %s\n", f.Suggestion)
			}
		}
	}
}

func filterFindings(all []Finding, level Level) []Finding {
	var out []Finding
	for _, f := range all {
		if f.Level == level {
			out = append(out, f)
		}
	}
	return out
}
