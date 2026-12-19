package main

import (
	"slices"
	"testing"
)

// Every test is in one shard and only one, in the package's order, whatever
// the weights say of tests that are gone or new.
func TestSplitKeepsEveryTest(t *testing.T) {
	tests := []string{"TestD", "TestA", "TestC", "TestB", "TestE"}
	weights := map[string]float64{"TestC": 40, "TestGone": 90, "TestB": 10}
	for n := 1; n <= 7; n++ {
		var all []string
		for _, shard := range split(tests, weights, n) {
			at := -1
			for _, test := range shard {
				next := slices.Index(tests, test)
				if next <= at {
					t.Errorf("%d shards: %v is out of order", n, shard)
				}
				at = next
			}
			all = append(all, shard...)
		}
		slices.Sort(all)
		if want := []string{"TestA", "TestB", "TestC", "TestD", "TestE"}; !slices.Equal(all, want) {
			t.Errorf("%d shards hold %v", n, all)
		}
	}
}

func TestOutcomes(t *testing.T) {
	want := []string{"TestOne", "TestTwo"}
	output := "=== RUN   TestOne\n    --- PASS: TestOne/child (0.00s)\n--- PASS: TestOne (0.01s)\r\n--- SKIP: TestTwo (0.00s)\n"
	got, err := outcomes(output, want)
	if err != nil || got.pass != 1 || got.fail != 0 || !slices.Equal(got.skipped, []string{"TestTwo"}) {
		t.Fatal(got, err)
	}
	for _, bad := range []string{"", output + output, "--- PASS: Unknown (0s)", "--- FAIL: TestOne (1s)\n--- SKIP: TestTwo (0s)"} {
		if _, err := outcomes(bad, want); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}
