// Package logcsv imports datalogs written as CSV by any logging or tuning tool
// (FR-LOG-1). It doesn't need to know the tool: it detects the delimiter,
// skips metadata lines before the header, reads units from a units row or
// from the column names, finds the time column, and drops columns that hold
// no numbers. What it guesses is reported in Frame.Warnings.
package logcsv

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
)

// ErrNoData means the file holds no numeric samples.
var ErrNoData = errors.New("logcsv: no numeric data found")

// ErrTooLarge means the file is bigger than MaxSize.
var ErrTooLarge = errors.New("logcsv: file is too large")

// MaxSize is the largest log Load and Parse accept, in bytes.
const MaxSize = 512 << 20

// Load reads a log from disk. The file is only opened for reading.
func Load(path string) (*datalog.Frame, error) {
	f, err := os.Open(path) //nolint:gosec // reading a user-chosen log is the point
	if err != nil {
		return nil, fmt.Errorf("open log: %w", err)
	}
	defer func() { _ = f.Close() }()
	fr, err := Parse(f, filepath.Base(path))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return fr, nil
}

// Parse reads a CSV log. name becomes the frame's display name.
func Parse(r io.Reader, name string) (*datalog.Frame, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxSize+1))
	if err != nil {
		return nil, fmt.Errorf("read log: %w", err)
	}
	if len(data) > MaxSize {
		return nil, ErrTooLarge
	}
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	comma := detectDelimiter(data)
	rd := csv.NewReader(bytes.NewReader(data))
	rd.Comma = comma
	rd.FieldsPerRecord = -1
	rd.LazyQuotes = true
	rd.TrimLeadingSpace = true
	all, err := rd.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse CSV: %w", err)
	}
	p := parser{decimalComma: comma != ','}
	var recs [][]string
	for _, rec := range all {
		if !blank(rec) {
			recs = append(recs, rec)
		}
	}
	return p.frame(recs, name)
}

type parser struct {
	decimalComma bool
	warnings     []string
}

func (p *parser) warn(format string, args ...any) {
	p.warnings = append(p.warnings, fmt.Sprintf(format, args...))
}

func (p *parser) frame(recs [][]string, name string) (*datalog.Frame, error) {
	start := p.dataStart(recs)
	if start < 0 {
		return nil, ErrNoData
	}
	header, units := p.headerRows(recs, start)

	var rows [][]string
	skipped := 0
	for _, rec := range recs[start:] {
		if p.numeric(rec) >= 0.5 {
			rows = append(rows, rec)
		} else {
			skipped++
		}
	}
	if skipped > 0 {
		p.warn("skipped %s that weren't numbers (for example a repeated header)", plural(skipped, "row"))
	}

	width := max(len(header), modeLen(rows))
	cols := columns(header, units, width)
	timeCol := findTime(cols)

	var tm []float64
	var keep []int // indices into rows that have a usable time
	if timeCol >= 0 {
		clock := false
		for i, row := range rows {
			t, isClock, ok := p.timeValue(field(row, timeCol))
			if ok {
				tm = append(tm, t)
				keep = append(keep, i)
				clock = clock || isClock
			}
		}
		if dropped := len(rows) - len(keep); dropped > 0 {
			p.warn("skipped %s with no time", plural(dropped, "row"))
		}
		tm = p.scaleTime(tm, cols[timeCol], clock)
	} else {
		for i := range rows {
			tm = append(tm, float64(i))
			keep = append(keep, i)
		}
	}
	if len(tm) == 0 {
		return nil, ErrNoData
	}
	p.monotonic(tm)

	f := &datalog.Frame{Name: name, Time: tm, TimeSynthetic: timeCol < 0}
	var text []string
	for c, col := range cols {
		if c == timeCol {
			continue
		}
		ch := &datalog.Channel{Name: col.name, Unit: col.unit, Values: make([]float64, len(keep))}
		has := false
		for k, ri := range keep {
			v, ok := p.number(field(rows[ri], c))
			if !ok {
				v = math.NaN()
			}
			ch.Values[k] = v
			has = has || ok
		}
		if has {
			f.Channels = append(f.Channels, ch)
		} else {
			text = append(text, col.name)
		}
	}
	if len(text) > 0 {
		p.warn("left out columns with no numbers: %s", strings.Join(text, ", "))
	}
	if timeCol < 0 {
		p.warn("no time column found, so time is the sample number")
	}
	if len(f.Channels) == 0 {
		return nil, ErrNoData
	}
	f.Warnings = p.warnings
	return f, nil
}

// dataStart is the first record that, with the one after it, is mostly numbers.
func (p *parser) dataStart(recs [][]string) int {
	for i, rec := range recs {
		if len(rec) < 2 || p.numeric(rec) < 0.5 {
			continue
		}
		if i+1 == len(recs) || p.numeric(recs[i+1]) >= 0.5 {
			return i
		}
	}
	return -1
}

// headerRows finds the column names, and a units row under them, above the data.
func (p *parser) headerRows(recs [][]string, start int) (header, units []string) {
	if start == 0 || len(recs[start-1]) < 2 || p.numeric(recs[start-1]) >= 0.5 {
		return nil, nil
	}
	h := recs[start-1]
	if start >= 2 {
		above := recs[start-2]
		if len(above) == len(h) && len(above) >= 2 && p.numeric(above) < 0.5 && looksLikeUnits(h) {
			return above, h
		}
	}
	return h, nil
}

func looksLikeUnits(rec []string) bool {
	for _, f := range rec {
		f = strings.TrimSpace(f)
		if len(f) > 10 || strings.Count(f, " ") > 1 {
			return false
		}
	}
	return true
}

// numeric is the share of non-empty fields that hold numbers or clock times.
func (p *parser) numeric(rec []string) float64 {
	n, num := 0, 0
	for _, f := range rec {
		if strings.TrimSpace(f) == "" {
			continue
		}
		n++
		if _, ok := p.number(f); ok {
			num++
		} else if _, ok := clockSeconds(f); ok {
			num++
		}
	}
	if n == 0 {
		return 0
	}
	return float64(num) / float64(n)
}

func (p *parser) number(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if p.decimalComma && strings.Count(s, ",") == 1 && !strings.Contains(s, ".") {
		s = strings.Replace(s, ",", ".", 1)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func (p *parser) timeValue(s string) (t float64, clock, ok bool) {
	if v, ok := p.number(s); ok {
		return v, false, true
	}
	if v, ok := clockSeconds(s); ok {
		return v, true, true
	}
	return 0, false, false
}

var clockRE = regexp.MustCompile(`^(?:(\d{1,2}):)?(\d{1,2}):(\d{1,2}(?:[.,]\d+)?)$`)

// clockSeconds reads hh:mm:ss(.fff) or mm:ss(.fff).
func clockSeconds(s string) (float64, bool) {
	m := clockRE.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, false
	}
	h, _ := strconv.Atoi(m[1]) // empty when there are no hours
	mi, _ := strconv.Atoi(m[2])
	sec, err := strconv.ParseFloat(strings.Replace(m[3], ",", ".", 1), 64)
	if err != nil {
		return 0, false
	}
	return float64(h*3600+mi*60) + sec, true
}

// scaleTime converts to seconds from the first sample.
func (p *parser) scaleTime(tm []float64, col column, clock bool) []float64 {
	if len(tm) == 0 {
		return tm
	}
	scale := 1.0
	unit := strings.ToLower(col.unit)
	lname := strings.ToLower(col.name)
	switch {
	case clock:
	case unit == "ms" || unit == "msec" || strings.HasSuffix(lname, "_ms") || strings.HasSuffix(lname, " ms"):
		scale = 1e-3
	case unit == "us" || unit == "µs":
		scale = 1e-6
	case unit == "" && medianStep(tm) >= 5:
		scale = 1e-3
		p.warn("%s has no unit and steps of %g, so it was read as milliseconds", col.name, medianStep(tm))
	}
	t0 := tm[0]
	for i := range tm {
		tm[i] = (tm[i] - t0) * scale
	}
	return tm
}

func medianStep(tm []float64) float64 {
	var d []float64
	for i := 1; i < len(tm); i++ {
		if s := tm[i] - tm[i-1]; s > 0 {
			d = append(d, s)
		}
	}
	if len(d) == 0 {
		return 0
	}
	sort.Float64s(d)
	return d[len(d)/2]
}

// monotonic holds time steady where it goes backwards, so the frame stays valid.
func (p *parser) monotonic(tm []float64) {
	back := 0
	for i := 1; i < len(tm); i++ {
		if tm[i] < tm[i-1] {
			tm[i] = tm[i-1]
			back++
		}
	}
	if back > 0 {
		p.warn("time went backwards at %s; those samples were given the previous time", plural(back, "point"))
	}
}

type column struct{ name, unit string }

var unitRE = regexp.MustCompile(`^(.*?)\s*[(\[]([^)\]]*)[)\]]\s*$`)

func columns(header, units []string, width int) []column {
	cols := make([]column, width)
	seen := map[string]int{}
	for i := range cols {
		name := strings.TrimSpace(field(header, i))
		unit := ""
		if m := unitRE.FindStringSubmatch(name); m != nil && m[1] != "" {
			name, unit = m[1], strings.TrimSpace(m[2])
		}
		if u := strings.TrimSpace(field(units, i)); u != "" {
			unit = u
		}
		if name == "" {
			name = fmt.Sprintf("Column %d", i+1)
		}
		key := strings.ToLower(name)
		seen[key]++
		if n := seen[key]; n > 1 {
			name = fmt.Sprintf("%s (%d)", name, n)
		}
		cols[i] = column{name, unit}
	}
	return cols
}

var timeNames = map[string]bool{
	"time": true, "timestamp": true, "time stamp": true, "zeit": true, "t": true,
	"sec": true, "secs": true, "seconds": true, "elapsed": true, "elapsed time": true, "log time": true,
}

// findTime returns the index of the time column, or -1.
func findTime(cols []column) int {
	for i, c := range cols {
		n := strings.ToLower(c.name)
		if timeNames[n] || strings.HasPrefix(n, "time_") || strings.HasPrefix(n, "time ") {
			return i
		}
	}
	return -1
}

func field(rec []string, i int) string {
	if i < len(rec) {
		return rec[i]
	}
	return ""
}

func blank(rec []string) bool {
	for _, f := range rec {
		if strings.TrimSpace(f) != "" {
			return false
		}
	}
	return true
}

// modeLen is the most common record length.
func modeLen(rows [][]string) int {
	count := map[int]int{}
	best, bestN := 0, 0
	for _, r := range rows {
		count[len(r)]++
		if c := count[len(r)]; c > bestN || (c == bestN && len(r) > best) {
			best, bestN = len(r), c
		}
	}
	return best
}

// detectDelimiter picks the separator that appears the same number of times
// on the most lines, counting only outside quotes.
func detectDelimiter(data []byte) rune {
	lines := strings.Split(string(data), "\n")
	if len(lines) > 200 {
		lines = lines[:200]
	}
	best, bestScore, bestMode := ',', -1, 0
	for _, d := range []rune{'\t', ';', '|', ','} {
		counts := map[int]int{}
		for _, l := range lines {
			if n := countOutsideQuotes(l, d); n > 0 {
				counts[n]++
			}
		}
		mode, score := 0, 0
		for n, c := range counts {
			if c > score || (c == score && n > mode) {
				mode, score = n, c
			}
		}
		if score > bestScore || (score == bestScore && mode > bestMode) {
			best, bestScore, bestMode = d, score, mode
		}
	}
	return best
}

func countOutsideQuotes(line string, d rune) int {
	n, quoted := 0, false
	for _, r := range line {
		switch {
		case r == '"':
			quoted = !quoted
		case r == d && !quoted:
			n++
		}
	}
	return n
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
