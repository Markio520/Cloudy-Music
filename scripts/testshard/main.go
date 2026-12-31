// Command testshard runs the tests of internal/app, which take most of the
// suite's time one after another, in shards: one of them, as each job of the
// Test workflow does,
//
//	go run ./scripts/testshard -n 8 -i 2
//
// or all of them at once, each in a process of its own:
//
//	go run ./scripts/testshard -n 8
//
// Every test is in exactly one shard. weights.txt holds the seconds of the
// slow ones, which only balance the shards: a test missing from it, or out
// of date in it, still runs. -times says what the tests took, to update it.
package main

import (
	"bufio"
	_ "embed"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const pkg = "./internal/app"

//go:embed weights.txt
var weightsText string

func main() {
	n := flag.Int("n", 8, "how many shards")
	index := flag.Int("i", 0, "the shard to run, from 1; 0 runs them all at once")
	parallel := flag.Int("j", 0, "maximum concurrent shard processes (0 uses all shards)")
	timeout := flag.Duration("timeout", 20*time.Minute, "the time a shard may take")
	times := flag.Bool("times", false, "print the tests that took a second or more, as weights.txt holds them")
	dry := flag.Bool("list", false, "print the tests of the shards and run nothing")
	short := flag.Bool("short", false, "pass -test.short to skip slow frame-by-frame visual tests")
	flag.Parse()
	if *n < 1 || *index < 0 || *index > *n {
		fail(fmt.Errorf("no shard %d of %d", *index, *n))
	}
	if *parallel < 0 {
		fail(fmt.Errorf("invalid shard concurrency %d", *parallel))
	}
	if *parallel == 0 {
		*parallel = *n
	}
	ok, err := run(*n, *index, *parallel, *timeout, *times, *dry, *short)
	if err != nil {
		fail(err)
	}
	if !ok {
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "testshard:", err)
	os.Exit(1)
}

// run builds the tests and runs shard index of n, or all of them at 0,
// saying whether they passed.
func run(n, index, parallel int, timeout time.Duration, times, dry, short bool) (bool, error) {
	dir, err := os.MkdirTemp("", "testshard")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	binary := filepath.Join(dir, "app.test")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "test", "-c", "-o", binary, pkg)
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return false, fmt.Errorf("building the tests: %w", err)
	}
	list := exec.Command(binary, "-test.list", ".*")
	list.Dir, list.Stderr = pkg, os.Stderr
	out, err := list.Output()
	if err != nil {
		return false, fmt.Errorf("listing the tests: %w", err)
	}
	var tests []string
	for _, line := range strings.Fields(string(out)) {
		// Benchmarks don't run without -test.bench. Fuzz tests and examples
		// run as tests do.
		for _, kind := range []string{"Test", "Fuzz", "Example"} {
			if strings.HasPrefix(line, kind) {
				tests = append(tests, line)
			}
		}
	}
	if len(tests) == 0 {
		return false, fmt.Errorf("no tests in %s", pkg)
	}
	weights, err := parseWeights(weightsText)
	if err != nil {
		return false, err
	}
	shards := split(tests, weights, n)

	slots := make(chan struct{}, min(n, parallel))
	var group sync.WaitGroup
	var lock sync.Mutex // guards the output and passed
	passed := true
	for i, shard := range shards {
		if index != 0 && index != i+1 {
			continue
		}
		if dry {
			fmt.Printf("shard %d: %s\n", i+1, strings.Join(shard, " "))
			continue
		}
		if len(shard) == 0 {
			continue
		}
		group.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			start := time.Now()
			args := []string{"-test.v", "-test.timeout", timeout.String()}
			if short {
				args = append(args, "-test.short")
			}
			args = append(args, "-test.run", "^("+strings.Join(shard, "|")+")$")
			cmd := exec.Command(binary, args...)
			cmd.Dir = pkg
			out, err := cmd.CombinedOutput()
			lock.Lock()
			defer lock.Unlock()
			counts, problem := outcomes(string(out), shard)
			if problem != nil {
				fmt.Printf("shard %d: %v\n", i+1, problem)
				err = problem
			}
			fmt.Printf("results shard=%d pass=%d skip=%d fail=%d\n", i+1, counts.pass, len(counts.skipped), counts.fail)
			if len(counts.skipped) > 0 {
				fmt.Printf("skipped shard=%d %s\n", i+1, strings.Join(counts.skipped, " "))
			}
			report(string(out), err != nil, times)
			result := "ok"
			if err != nil {
				result, passed = "FAIL", false
			}
			fmt.Printf("%s\tshard %d of %d\t%d tests\t%.0fs\n", result, i+1, n, len(shard), time.Since(start).Seconds())
		})
	}
	group.Wait()
	return passed, nil
}

// split deals the tests out to n shards, the slow ones first, each to the
// shard that has the least to do. The order is only of the names and the
// weights, so that the jobs of one commit agree; within a shard the tests
// run in the package's order.
func split(tests []string, weights map[string]float64, n int) [][]string {
	const usual = 0.1
	weight := func(test string) float64 {
		if w, ok := weights[test]; ok {
			return w
		}
		return usual
	}
	order := slices.Clone(tests)
	slices.SortStableFunc(order, func(a, b string) int {
		if d := weight(b) - weight(a); d > 0 {
			return 1
		} else if d < 0 {
			return -1
		}
		return strings.Compare(a, b)
	})
	shards, loads := make([][]string, n), make([]float64, n)
	for _, test := range order {
		least := 0
		for i := range loads {
			if loads[i] < loads[least] {
				least = i
			}
		}
		shards[least] = append(shards[least], test)
		loads[least] += weight(test)
	}
	place := make(map[string]int, len(tests))
	for i, test := range tests {
		place[test] = i
	}
	for _, shard := range shards {
		slices.SortFunc(shard, func(a, b string) int { return place[a] - place[b] })
	}
	return shards
}

// parseWeights reads lines of a test's name and its seconds.
func parseWeights(text string) (map[string]float64, error) {
	weights := map[string]float64{}
	for line := range strings.Lines(text) {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(line, "#") {
			continue
		}
		if len(fields) != 2 {
			return nil, fmt.Errorf("weights.txt: %q", strings.TrimSpace(line))
		}
		seconds, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			return nil, fmt.Errorf("weights.txt: %w", err)
		}
		weights[fields[0]] = seconds
	}
	return weights, nil
}

var tookLine = regexp.MustCompile(`^--- (?:PASS|FAIL): (\S+) \(([0-9.]+)s\)`)

// report prints all a failed shard said, nothing of one that passed, and
// the slow tests of either when times.
func report(out string, failed, times bool) {
	if failed {
		fmt.Print(out)
	}
	if !times {
		return
	}
	scan := bufio.NewScanner(strings.NewReader(out))
	scan.Buffer(nil, 1<<20)
	for scan.Scan() {
		m := tookLine.FindStringSubmatch(scan.Text())
		if m == nil {
			continue
		}
		if seconds, _ := strconv.ParseFloat(m[2], 64); seconds >= 1 {
			fmt.Printf("%s %.1f\n", m[1], seconds)
		}
	}
}

type totals struct {
	pass, fail int
	skipped    []string
}

// Count top-level outcomes only. An enumerated name is not evidence of
// execution, and a subtest must not inflate the number of completed tests.
func outcomes(output string, want []string) (totals, error) {
	pending := make(map[string]bool, len(want))
	for _, name := range want {
		pending[name] = true
	}
	var counts totals
	for line := range strings.Lines(output) {
		if !strings.HasPrefix(line, "--- ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 || strings.Contains(fields[2], "/") {
			continue
		}
		name := fields[2]
		switch fields[1] {
		case "PASS:":
			counts.pass++
		case "FAIL:":
			counts.fail++
		case "SKIP:":
			counts.skipped = append(counts.skipped, name)
		default:
			continue
		}
		if !pending[name] {
			return counts, fmt.Errorf("unexpected or repeated test outcome for %s", name)
		}
		delete(pending, name)
	}
	if len(pending) > 0 {
		return counts, fmt.Errorf("missing %d top-level outcomes", len(pending))
	}
	if counts.fail > 0 {
		return counts, fmt.Errorf("%d failed tests", counts.fail)
	}
	return counts, nil
}
