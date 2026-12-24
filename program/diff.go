// SPDX-License-Identifier: GPL-3.0-only
// diff.go: the before/after view: which lines were added or removed.
package main

import "strings"

// DiffLine is one line of a before/after view: "=" same, "-" only before, "+" only after.
type DiffLine struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// diffLines compares two texts line by line (Myers' method). Very different big texts give nil (too different).
func diffLines(before, after string) []DiffLine {
	a, b := splitLines(before), splitLines(after)
	// Same start and end are cut off first; most edits are small.
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	var out []DiffLine
	for _, l := range a[:pre] {
		out = append(out, DiffLine{"=", l})
	}
	mid := myers(a[pre:len(a)-suf], b[pre:len(b)-suf])
	if mid == nil && (len(a)-pre-suf > 0 || len(b)-pre-suf > 0) {
		return nil
	}
	out = append(out, mid...)
	for _, l := range a[len(a)-suf:] {
		out = append(out, DiffLine{"=", l})
	}
	return out
}

func myers(a, b []string) []DiffLine {
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return []DiffLine{}
	}
	max := n + m
	const limit = 1500 // most changed lines; keeps memory small (the steps kept grow with limit²)
	if max > 100000 {
		return nil
	}
	off := max + 1
	v := make([]int, 2*max+3)
	var trace [][]int
	for d := 0; d <= max; d++ {
		if d > limit {
			return nil
		}
		// Only the part of v this round can read is kept: k from -d to d.
		snap := make([]int, 2*d+1)
		copy(snap, v[off-d:off+d+1])
		trace = append(trace, snap)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				return backtrack(trace, a, b, d)
			}
		}
	}
	return nil
}

func backtrack(trace [][]int, a, b []string, d int) []DiffLine {
	x, y := len(a), len(b)
	var rev []DiffLine
	for ; d > 0; d-- {
		snap := trace[d]
		at := func(k int) int { return snap[k+d] }
		k := x - y
		var pk int
		if k == -d || (k != d && at(k-1) < at(k+1)) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := at(pk)
		py := px - pk
		for x > px && y > py {
			x--
			y--
			rev = append(rev, DiffLine{"=", a[x]})
		}
		if x == px {
			y--
			rev = append(rev, DiffLine{"+", b[y]})
		} else {
			x--
			rev = append(rev, DiffLine{"-", a[x]})
		}
	}
	for x > 0 && y > 0 {
		x--
		y--
		rev = append(rev, DiffLine{"=", a[x]})
	}
	out := make([]DiffLine, len(rev))
	for i := range rev {
		out[i] = rev[len(rev)-1-i]
	}
	return out
}
