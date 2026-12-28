package docparser

import (
	"image"
	"image/color"
	"regexp"
	"strings"
)

var mcSpaces = regexp.MustCompile(` {2,}`)

// 有些网关丢弃 OTSL 特殊标记，并把 TSV 转成连续空格。仅在原图有完整
// 横竖线，且每行的分列数均与网格严格一致时，才按空格还原表格。
func mcGridText(s string, im image.Image) string {
	if strings.ContainsAny(s, "\t<") || !strings.Contains(s, "  ") {
		return s
	}
	rows := strings.Split(strings.TrimSpace(s), "\n")
	if len(rows) < 2 || len(rows) > 512 {
		return s
	}
	cols := 0
	for i, row := range rows {
		parts := mcSpaces.Split(strings.TrimSpace(row), -1)
		if i == 0 {
			cols = len(parts)
		}
		if cols < 2 || cols*len(rows) > 10000 || len(parts) != cols {
			return s
		}
		rows[i] = strings.Join(parts, "\t")
	}

	dark := mcDarkPixels(im)
	xs, ys := mcLines(dark, 90)
	if len(xs) != cols+1 || len(ys) != len(rows)+1 {
		return s
	}
	return strings.Join(rows, "\n")
}

func mcDarkPixels(im image.Image) *image.Gray {
	b := im.Bounds()
	gray := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			gray.Pix[y*gray.Stride+x] = color.GrayModel.Convert(im.At(b.Min.X+x, b.Min.Y+y)).(color.Gray).Y
		}
	}
	return gray
}

// 按投影找网格候选线，相邻深色像素带取中线。
func mcLines(im *image.Gray, percent int) ([]int, []int) {
	xs, ys := make([]int, im.Rect.Dx()), make([]int, im.Rect.Dy())
	for y := range ys {
		for x := range xs {
			if im.GrayAt(x, y).Y < 128 {
				xs[x]++
				ys[y]++
			}
		}
	}
	centers := func(hist []int, span int) []int {
		var lines []int
		for i := 0; i < len(hist); {
			if hist[i]*100 < span*percent {
				i++
				continue
			}
			start := i
			for i < len(hist) && hist[i]*100 >= span*percent {
				i++
			}
			lines = append(lines, (start+i-1)/2)
		}
		return lines
	}
	return centers(xs, len(ys)), centers(ys, len(xs))
}

// 网关剥离了 OTSL 标记时，有时专用识别仅保留行，文本重试仅保留单元格。
// 用实际线段决定跨度，逐行比对两次内容，最后仍由 OTSL 解码器验证矩形。
func mcRecoverGrid(raw, retry string, im image.Image) string {
	if strings.ContainsAny(raw+retry, "<\t") {
		return ""
	}
	rows := strings.Split(strings.TrimSpace(raw), "\n")
	values := strings.Split(strings.TrimSpace(retry), "\n")
	if len(rows) < 2 || len(rows) >= len(values) || len(values) > 10000 {
		return ""
	}
	gray := mcDarkPixels(im)
	xs, ys := mcLines(gray, 50)
	if len(ys) != len(rows)+1 || len(xs) < 3 || len(xs)*len(ys) > 10000 {
		return ""
	}
	// 只接受连续实线或明确缺失的线段。断线、虚线、文字干扰均交给原图复核。
	edge := func(vertical bool, fixed, start, end int) (present, valid bool) {
		if end-start < 12 {
			return false, false
		}
		n, run, longest := 0, 0, 0
		for i := start + 3; i < end-2; i++ {
			x, y := i, fixed
			if vertical {
				x, y = y, x
			}
			if gray.GrayAt(x, y).Y < 128 {
				n++
				run++
				longest = max(longest, run)
			} else {
				run = 0
			}
		}
		width := end - start - 5
		// 跨行或跨列的文字可穿过候选边界。允许零散笔画，拒绝长残线。
		present = n*10 >= width*9
		absent := n*4 <= width && longest*5 < width
		return present, present || absent
	}
	var result strings.Builder
	compact := func(s string) string { return strings.Join(strings.Fields(s), "") }
	for i, row := range rows {
		var text strings.Builder
		for j := 0; j < len(xs)-1; j++ {
			left, ok := edge(true, xs[j], ys[i], ys[i+1])
			if !ok || j == 0 && !left {
				return ""
			}
			top, ok := edge(false, ys[i], xs[j], xs[j+1])
			if !ok || i == 0 && !top {
				return ""
			}
			if j == len(xs)-2 {
				if right, _ := edge(true, xs[j+1], ys[i], ys[i+1]); !right {
					return ""
				}
			}
			if i == len(ys)-2 {
				if bottom, _ := edge(false, ys[i+1], xs[j], xs[j+1]); !bottom {
					return ""
				}
			}
			switch {
			case !left && !top:
				result.WriteString("<xcel>")
			case !left:
				result.WriteString("<lcel>")
			case !top:
				result.WriteString("<ucel>")
			default:
				if len(values) == 0 || strings.TrimSpace(values[0]) == "" {
					return ""
				}
				result.WriteString("<fcel>" + values[0])
				text.WriteString(values[0])
				values = values[1:]
			}
		}
		if compact(text.String()) != compact(row) {
			return ""
		}
		result.WriteString("<nl>")
	}
	if len(values) > 0 {
		return ""
	}
	return result.String()
}
