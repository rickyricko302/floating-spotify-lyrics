package lyrics

import (
	"bufio"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Line struct {
	At   float64
	Text string
}

var (
	timestampRE = regexp.MustCompile(`\[(\d{1,2}):(\d{2})(?:\.(\d{1,3}))?\]`)
	offsetRE    = regexp.MustCompile(`(?i)\[offset:\s*([+-]?\d+)\s*\]`)
)

// ParseLRCFile reads and parses an LRC file from disk.
func ParseLRCFile(path string) ([]Line, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseLRC(f)
}

// ParseLRCString parses LRC content from a string.
func ParseLRCString(content string) ([]Line, error) {
	return ParseLRC(strings.NewReader(content))
}

// ParseLRC parses LRC content from an io.Reader, supporting [offset:±ms] tags.
func ParseLRC(r io.Reader) ([]Line, error) {
	var lines []Line
	var offsetMs int64

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		raw := scanner.Text()
		for _, m := range offsetRE.FindAllStringSubmatch(raw, -1) {
			if parsed, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				offsetMs = parsed
			}
		}

		matches := timestampRE.FindAllStringSubmatchIndex(raw, -1)
		if len(matches) == 0 {
			continue
		}
		text := strings.TrimSpace(timestampRE.ReplaceAllString(raw, ""))
		for _, m := range matches {
			minutes, _ := strconv.Atoi(raw[m[2]:m[3]])
			seconds, _ := strconv.Atoi(raw[m[4]:m[5]])
			fraction := 0.0
			if m[6] >= 0 {
				fraction, _ = strconv.ParseFloat("0."+raw[m[6]:m[7]], 64)
			}
			lines = append(lines, Line{
				At:   float64(minutes*60+seconds) + fraction,
				Text: text,
			})
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	if offsetMs != 0 {
		// LRC convention: positive offset shifts lyrics earlier (subtracts from timestamps).
		shift := float64(offsetMs) / 1000.0
		for i := range lines {
			lines[i].At -= shift
			if lines[i].At < 0 {
				lines[i].At = 0
			}
		}
	}

	sort.SliceStable(lines, func(i, j int) bool { return lines[i].At < lines[j].At })
	return lines, nil
}
