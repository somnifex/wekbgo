package docparser

import (
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/somnifex/wekbgo/internal/types"
)

// 只拼接有主键的等宽表格。含跨度的 OTSL 按原页保留。
type mcPiece struct {
	loc   types.SourceLocator
	value string
}
type mcRow [][]mcPiece
type mcSeries struct {
	header      []string
	first, last types.SourceLocator
	rows        []mcRow
	joins       int
}

func mcStructured(s string, loc types.SourceLocator) *mcSeries {
	rows := mcDecodeTable(s)
	if len(rows) < 2 || len(rows[0]) < 2 {
		return nil
	}
	head := make([]string, len(rows[0]))
	for i, c := range rows[0] {
		head[i] = c.text
		if c.text == "" {
			return nil
		}
	}
	switch strings.ToLower(head[0]) {
	case "time", "时间", "序号", "编号", "block number", "no.", "id":
	default:
		return nil
	}
	t := &mcSeries{first: loc, last: loc, header: head}
	for r, row := range rows {
		if len(row) != len(head) {
			return nil
		}
		cells := make(mcRow, len(row))
		for j, c := range row {
			if c.h != 1 || c.w != 1 || c.row != r || c.col != j || strings.ContainsAny(c.text, "\r\n") {
				return nil
			}
			if c.text != "" {
				cells[j] = []mcPiece{{loc, c.text}}
			}
		}
		if r > 0 {
			t.rows = append(t.rows, cells)
		}
	}
	return t
}

func mcTime(v string) (time.Time, bool) {
	v = strings.NewReplacer("a.m.", "AM", "p.m.", "PM").Replace(v)
	for _, layout := range []string{"2 Jan 2006 03:04:05 PM", "2006-01-02 15:04:05", "15:04:05", "15:04", "15时04分", "2006年1月2日 15:04"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func (t *mcSeries) join(n *mcSeries) bool {
	a, b := t.last, n.first
	if len(a.BBox) != 4 || len(b.BBox) != 4 || a.Page+1 != b.Page || !slices.Equal(t.header, n.header) || a.BBox[3] < .65 || b.BBox[1] > .16 {
		return false
	}
	for _, k := range []int{0, 2} {
		if d := a.BBox[k] - b.BBox[k]; d < -.03 || d > .03 {
			return false
		}
	}
	prev := t.rows[len(t.rows)-1]
	next := n.rows[0]
	rows := n.rows
	if len(prev[0]) != 1 {
		return false
	}
	if strings.EqualFold(t.header[0], "time") || t.header[0] == "时间" {
		if len(next[0]) != 1 {
			return false
		}
		last, ok := mcTime(prev[0][0].value)
		first, valid := mcTime(next[0][0].value)
		if !ok || !valid || !first.After(last) {
			return false
		}
	} else {
		id, err := strconv.Atoi(prev[0][0].value)
		if err != nil || id < 0 {
			return false
		}
		i := 0
		if len(next[0]) == 0 {
			i = 1
		}
		if len(rows) <= i || len(rows[i][0]) != 1 {
			return false
		}
		after, err := strconv.Atoi(rows[i][0][0].value)
		if err != nil || after != id+1 {
			return false
		}
		if i == 1 {
			// 只续接描述字段，永远不覆盖数字、日期、金额等已有值。
			for col, part := range next {
				if len(part) == 0 {
					continue
				}
				switch strings.ToLower(t.header[col]) {
				case "说明", "备注", "描述", "description", "race and ethnicity", "types of structures":
				default:
					return false
				}
			}
			for col, part := range next {
				prev[col] = append(prev[col], part...)
			}
			rows = rows[1:]
			t.joins++
		}
	}
	t.rows = append(t.rows, rows...)
	t.last = n.last
	return true
}

func (t *mcSeries) render() (string, []types.SourceBlock) {
	var b strings.Builder
	pos := 0
	var sources []types.SourceBlock
	write := func(s string) { b.WriteString(s); pos += utf8.RuneCountInString(s) }
	emit := func(v string, l types.SourceLocator, row, col int) {
		start := pos
		write(strings.ReplaceAll(html.EscapeString(v), "|", "&#124;"))
		l.SourceID = fmt.Sprintf("mineru_compatible:%s:r%d-c%d", l.SourceID, row, col)
		sources = append(sources, types.SourceBlock{Start: start, End: pos, Locator: l})
	}
	write("| ")
	for i, h := range t.header {
		emit(h, t.first, 0, i+1)
		write(" | ")
	}
	write("\n|" + strings.Repeat(" --- |", len(t.header)))
	for i, row := range t.rows {
		write("\n| ")
		for k, cell := range row {
			for j, p := range cell {
				if j > 0 {
					write(" ")
				}
				emit(p.value, p.loc, i+1, k+1)
			}
			write(" | ")
		}
	}
	return b.String(), sources
}

func mcPaddedRetry(s string) bool {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) < 2 {
		return false
	}
	cols := len(strings.Fields(lines[0]))
	if cols < 2 {
		return false
	}
	for _, line := range lines[1:] {
		n := len(strings.Fields(line))
		if n < 2 || n < cols-1 || n > cols+1 {
			return false
		}
	}
	return true
}
