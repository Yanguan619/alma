package app

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The board's columns are read under one version (tbMarksChanged), and every
// place that writes one of the marks they are read from bumps it. This is the
// guard on that: a new writer that forgets the bump fails here, rather than
// leaving a card in a column that stopped being true.
//
// The scan reads this package's own sources. A write counts when the mark is
// assigned, deleted or replaced; the bump has to be in the same function and
// within a few lines of it (a write and its bump are written together, and a
// bump in some other branch of the same function would not be one).
var tbMarksWrites = []string{
	`a\.unread\s*\[[^\]]*\]\s*=`, `delete\(a\.unread,`, `a\.unread\s*=\s*map\[`,
	`a\.generating\s*\[[^\]]*\]\s*=`, `delete\(a\.generating,`, `a\.generating\s*=\s*map\[`,
	`a\.w8\(\)\.failed\s*\[[^\]]*\]\s*=`, `delete\(a\.w8\(\)\.failed,`,
	`s\.approvals\s*=`, `s\.questions\s*=`, `s\.approvals,\s*s\.questions\s*=`,
	`a\.cv\.compactingIDs\s*\[[^\]]*\]\s*=`, `delete\(a\.cv\.compactingIDs,`,
	`a\.cmp\.compacting\s*\[[^\]]*\]\s*=`, `delete\(a\.cmp\.compacting,`,
	`s\.subSnap\s*=`, `delete\(s\.subSnap,`,
}

// tbMarksBumpWindow is how far from the write its bump is looked for.
const tbMarksBumpWindow = 8

func TestTbMarksBumpAtEveryWrite(t *testing.T) {
	pats := make([]*regexp.Regexp, len(tbMarksWrites))
	for i, p := range tbMarksWrites {
		pats[i] = regexp.MustCompile(p)
	}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read the package: %v", err)
	}
	scanned, writes := 0, 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		lines := strings.Split(string(src), "\n")
		// The function each line belongs to: its first and last line.
		lo, hi := make([]int, len(lines)), make([]int, len(lines))
		start := 0
		for i, ln := range lines {
			if strings.HasPrefix(ln, "func ") {
				start = i
			}
			lo[i] = start
		}
		end := len(lines) - 1
		for i := len(lines) - 1; i >= 0; i-- {
			hi[i] = end
			if strings.HasPrefix(lines[i], "func ") {
				end = i - 1
			}
		}
		scanned++
		for i, ln := range lines {
			hit := ""
			for _, p := range pats {
				if p.MatchString(ln) {
					hit = p.String()
					break
				}
			}
			if hit == "" {
				continue
			}
			writes++
			from, to := max(lo[i], i-tbMarksBumpWindow), min(hi[i], i+tbMarksBumpWindow)
			bumped := false
			for j := from; j <= to; j++ {
				if strings.Contains(lines[j], "tbMarksChanged()") {
					bumped = true
					break
				}
			}
			if !bumped {
				t.Errorf("%s:%d writes a mark the board reads from (%s) without bumping it:\n\t%s",
					name, i+1, hit, strings.TrimSpace(ln))
			}
		}
	}
	if scanned < 10 || writes < len(tbMarksWrites) {
		t.Fatalf("scanned %d files and %d writes: the scan is not reading the package", scanned, writes)
	}
}

// The version the columns are read under is one integer: reading the key
// walks no chat. Every field of it is a counter, a pointer or a short string
// — this is what keeps a settled frame free of the per-chat work the cache
// exists to avoid.
func TestTbColsKeyIsO1(t *testing.T) {
	a, _ := tbApp(t, 2000)
	rows := a.sbVisible()
	// A thousand frames' worth of keys, measured against nothing but the
	// clock: if the key walked the chats this would take 2000 times longer.
	k := a.tbColsKeyNow(rows)
	if k.n != len(rows) {
		t.Fatalf("the key counts %d rows, want %d", k.n, len(rows))
	}
	if k.marks != a.tb.marksVer {
		t.Fatalf("the key reads marks %d, want the version %d", k.marks, a.tb.marksVer)
	}
	// The same board read twice with nothing changed is the same key, and
	// the columns are not read again.
	a.tb.cols.valid = false
	a.tb.cols.rebuilds = 0
	now := time.Now()
	a.tbColumns(rows, now)
	for i := 0; i < 50; i++ {
		a.tbColumns(rows, now)
	}
	if a.tb.cols.rebuilds != 1 {
		t.Fatalf("fifty settled reads read the columns %d times, want 1", a.tb.cols.rebuilds)
	}
}
