package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
)

// botlab compare compares two eval runs deal by deal.
//
// Both runs must have used the same seeds: their deals come from the same seeds, so the
// difference of one run's per-deal advantage and the other's is paired, and the spread of
// the deals themselves cancels. A run that predates deals.jsonl cannot be compared this way
// and is reported as such.
//
// The interesting number is the mean paired difference with its standard error: it says
// whether X in one run beat X in the other by more than noise, on exactly the same deals.

type dealDiff struct {
	Seed int64   `json:"seed"`
	Kind string  `json:"kind"`
	Diff float64 `json:"diff"`
}

func readDealDiffs(path string) (map[int64]float64, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	bySeed := map[int64]float64{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1<<20)
	for scanner.Scan() {
		var row dealDiff
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			return nil, err
		}
		if row.Kind != "all" {
			continue
		}
		bySeed[row.Seed] = row.Diff
	}
	return bySeed, scanner.Err()
}

func resolveRun(dir, name string) (string, error) {
	for _, path := range []string{name, filepath.Join(dir, "runs", name)} {
		if info, err := os.Stat(filepath.Join(path, "params.json")); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", fmt.Errorf("no run %q in %s or %s", name, dir, filepath.Join(dir, "runs"))
}

func runCompare(args []string) error {
	fs := flag.NewFlagSet("compare", flag.ExitOnError)
	dir := fs.String("dir", ".lab", "lab directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return fmt.Errorf("compare needs two run names")
	}
	var paths [2]string
	for i := 0; i < 2; i++ {
		path, err := resolveRun(*dir, fs.Arg(i))
		if err != nil {
			return err
		}
		paths[i] = path
	}
	diffs := make([]map[int64]float64, 2)
	for i, path := range paths {
		values, err := readDealDiffs(filepath.Join(path, "deals.jsonl"))
		if err != nil {
			return fmt.Errorf("%s has no per-deal results (%v); only runs made after the per-deal file was added can be compared", path, err)
		}
		diffs[i] = values
	}
	var seeds []int64
	for seed := range diffs[0] {
		if _, ok := diffs[1][seed]; ok {
			seeds = append(seeds, seed)
		}
	}
	sort.Slice(seeds, func(i, j int) bool { return seeds[i] < seeds[j] })
	if len(seeds) < 2 {
		return fmt.Errorf("runs share %d deals, need at least 2", len(seeds))
	}
	deltas := make([]float64, len(seeds))
	var meanA, meanB float64
	for i, seed := range seeds {
		a, b := diffs[0][seed], diffs[1][seed]
		meanA += a
		meanB += b
		deltas[i] = a - b
	}
	n := float64(len(seeds))
	meanA, meanB = meanA/n, meanB/n
	var mean float64
	for _, d := range deltas {
		mean += d
	}
	mean /= n
	var variance float64
	for _, d := range deltas {
		variance += (d - mean) * (d - mean)
	}
	se := math.Sqrt(variance / (n - 1) / n)
	fmt.Printf("%s vs %s: %d common deals\n", paths[0], paths[1], len(seeds))
	fmt.Printf("  first  mean(X-Y)=%+.3f\n", meanA)
	fmt.Printf("  second mean(X-Y)=%+.3f\n", meanB)
	fmt.Printf("  paired difference %+.3f  se=%.3f  (%.1f sigma)\n", mean, se, math.Abs(mean)/max(se, 1e-12))
	for _, sigma := range []float64{1.64, 1.96} {
		fmt.Printf("  %.0f%% interval: %+.3f .. %+.3f\n", 100*(1-2*(1-cdf(sigma))), mean-sigma*se, mean+sigma*se)
	}
	return nil
}

// cdf is the standard normal distribution function, enough for reporting intervals.
func cdf(x float64) float64 { return 0.5 * (1 + math.Erf(x/math.Sqrt2)) }