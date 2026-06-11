package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
)

type ruleStat struct {
	Rule     string `json:"rule"`
	Total    int    `json:"total"`
	High     int    `json:"high"`
	Low      int    `json:"low"`
	Packages int    `json:"packages"`
}

type pkgStat struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	IsDependency bool   `json:"isDependency"`
	Findings     int    `json:"findings"`
	High         int    `json:"high"`
	Low          int    `json:"low"`
}

type report struct {
	PackagesScanned      int        `json:"packagesScanned"`
	PackagesWithFindings int        `json:"packagesWithFindings"`
	PackagesWithHigh     int        `json:"packagesWithHighConfidence"`
	FilesScanned         int        `json:"filesScanned"`
	TotalFindings        int        `json:"totalFindings"`
	HighConfidence       int        `json:"highConfidence"`
	LowConfidence        int        `json:"lowConfidence"`
	Errors               int        `json:"errors"`
	ByRule               []ruleStat `json:"byRule"`
	TopPackages          []pkgStat  `json:"topPackages"`
}

func buildReport(results []*pkgResult) report {
	var rep report
	rulePkgs := map[string]map[string]bool{}
	ruleAgg := map[string]*ruleStat{}
	var pkgStats []pkgStat

	for _, r := range results {
		if r == nil {
			continue
		}
		rep.PackagesScanned++
		rep.FilesScanned += r.Files
		if r.Error != "" {
			rep.Errors++
		}
		var ph, pl int
		for _, f := range r.Findings {
			rep.TotalFindings++
			rs := ruleAgg[f.Rule]
			if rs == nil {
				rs = &ruleStat{Rule: f.Rule}
				ruleAgg[f.Rule] = rs
				rulePkgs[f.Rule] = map[string]bool{}
			}
			rs.Total++
			rulePkgs[f.Rule][r.Name] = true
			if f.Confidence == "high" {
				rs.High++
				rep.HighConfidence++
				ph++
			} else {
				rs.Low++
				rep.LowConfidence++
				pl++
			}
		}
		if len(r.Findings) > 0 {
			rep.PackagesWithFindings++
			if ph > 0 {
				rep.PackagesWithHigh++
			}
			pkgStats = append(pkgStats, pkgStat{
				Name: r.Name, Version: r.Version, IsDependency: r.IsDependency,
				Findings: len(r.Findings), High: ph, Low: pl,
			})
		}
	}

	for rule, rs := range ruleAgg {
		rs.Packages = len(rulePkgs[rule])
		rep.ByRule = append(rep.ByRule, *rs)
	}
	sort.Slice(rep.ByRule, func(i, j int) bool {
		if rep.ByRule[i].High != rep.ByRule[j].High {
			return rep.ByRule[i].High > rep.ByRule[j].High
		}
		return rep.ByRule[i].Total > rep.ByRule[j].Total
	})

	sort.Slice(pkgStats, func(i, j int) bool {
		if pkgStats[i].High != pkgStats[j].High {
			return pkgStats[i].High > pkgStats[j].High
		}
		return pkgStats[i].Findings > pkgStats[j].Findings
	})
	if len(pkgStats) > 40 {
		pkgStats = pkgStats[:40]
	}
	rep.TopPackages = pkgStats
	return rep
}

func writeReport(path string, rep report, results []*pkgResult) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"summary":  rep,
		"packages": results,
	})
}

func printSummary(w io.Writer, rep report) {
	fmt.Fprintln(w, "\n=========== safety-web npm scan summary ===========")
	fmt.Fprintf(w, "packages scanned:        %d (%d errored)\n", rep.PackagesScanned, rep.Errors)
	fmt.Fprintf(w, "source files scanned:    %d\n", rep.FilesScanned)
	fmt.Fprintf(w, "packages with findings:  %d (%d with >=1 high-confidence)\n", rep.PackagesWithFindings, rep.PackagesWithHigh)
	fmt.Fprintf(w, "total findings:          %d  (high: %d, low: %d)\n", rep.TotalFindings, rep.HighConfidence, rep.LowConfidence)
	fmt.Fprintln(w, "\nfindings by rule (sorted by high-confidence count):")
	fmt.Fprintf(w, "  %-40s %6s %6s %6s %6s\n", "rule", "high", "low", "total", "pkgs")
	for _, rs := range rep.ByRule {
		fmt.Fprintf(w, "  %-40s %6d %6d %6d %6d\n", rs.Rule, rs.High, rs.Low, rs.Total, rs.Packages)
	}
	fmt.Fprintln(w, "\ntop packages by high-confidence findings:")
	for i, p := range rep.TopPackages {
		if i >= 15 {
			break
		}
		dep := ""
		if p.IsDependency {
			dep = " (dep)"
		}
		fmt.Fprintf(w, "  %-32s high:%-4d low:%-4d%s\n", p.Name+"@"+p.Version, p.High, p.Low, dep)
	}
}
