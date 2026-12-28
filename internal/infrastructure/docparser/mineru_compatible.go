package docparser

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"image"
	"image/png"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/somnifex/wekbgo/internal/types"
)

var externalFormula = regexp.MustCompile(`(?i)\\(?:input|include|includegraphics|openout|read|write|usepackage|href|url|require|htmlClass|htmlStyle|def|newcommand|catcode|special)\b`)

func mcFormula(v string) string {
	v = strings.TrimSpace(v)
	for range 4 {
		before := v
		for _, p := range [][2]string{{`\[`, `\]`}, {`\(`, `\)`}, {"$$", "$$"}, {"$", "$"}} {
			if strings.HasPrefix(v, p[0]) && strings.HasSuffix(v, p[1]) && len(v) >= len(p[0])+len(p[1]) {
				v = strings.TrimSpace(v[len(p[0]) : len(v)-len(p[1])])
				break
			}
		}
		if before == v {
			break
		}
	}
	if v == "" || strings.Contains(v, "$") || strings.Contains(v, `\[`) || strings.Contains(v, `\]`) || externalFormula.MatchString(v) {
		return ""
	}
	return "$$\n" + v + "\n$$"
}

func mcWhite(im image.Image) bool {
	r := im.Bounds()
	for j := r.Min.Y; j < r.Max.Y; j++ {
		for i := r.Min.X; i < r.Max.X; i++ {
			red, g, b, _ := im.At(i, j).RGBA()
			if red != 65535 || g != 65535 || b != 65535 {
				return false
			}
		}
	}
	return true
}

func (c *mcReader) Read(ctx context.Context, req *types.ReadRequest) (*types.ReadResult, error) {
	if req == nil || len(req.FileContent) == 0 {
		return &types.ReadResult{Error: "缺少文件内容"}, nil
	}
	result := &types.ReadResult{Metadata: map[string]string{"engine": MinerUCompatibleEngineName}}
	var md strings.Builder
	pos := 0
	var total, bodyBytes int64
	var units []mcUnit
	retries := mcRecovery{pages: map[int]bool{}}
	err := mcPages(ctx, req, func(page int, im image.Image) error {
		result.Metadata["pages"] = fmt.Sprint(page)
		result.Metadata["page_count"] = fmt.Sprint(page)
		if mcWhite(im) {
			result.Metadata[fmt.Sprintf("p%d", page)] = "blank"
			return nil
		}
		layoutImage := mcResize(im, 1036, 1036)
		var blocks []mcBlock
		e := retries.run(ctx, page, func(budget int) error {
			raw, err := c.predictBudget(ctx, layoutImage, mcDetect, budget)
			if err != nil {
				return err
			}
			blocks, err = mcLayout(raw)
			return err
		})
		if e != nil {
			return fmt.Errorf("第 %d 页: %w", page, e)
		}
		var pageUnits []mcUnit
		for i, b := range mcGroups(blocks) {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			prompt := mcText
			visual := false
			switch b.kind {
			case "table":
				if enabled(c.config.EnableTable) {
					prompt = "\nTable Recognition:"
				} else {
					b.kind = "text"
				}
			case "equation":
				if enabled(c.config.EnableFormula) {
					prompt = "\nFormula Recognition:"
				} else {
					visual = true
				}
			case "chart", "image":
				visual = true
			}
			crop := mcCrop(im, b)
			if crop == nil {
				return errInvalidMinerULayout
			}
			id := fmt.Sprintf("p%d-b%d", page, i+1)
			loc := types.SourceLocator{Page: page}
			if req.FileType == "pdf" {
				bbox, _ := minerUBBox([]float64{float64(b.box.Min.X), float64(b.box.Min.Y), float64(b.box.Max.X), float64(b.box.Max.Y)})
				loc = types.SourceLocator{Type: types.SourceLocatorPDF, Page: page, SourceID: id, BBox: bbox}
			}
			var value string
			if !visual {
				if b.kind == "table" || b.kind == "equation" {
					value, e = c.predict(ctx, crop, prompt)
				} else {
					e = retries.run(ctx, page, func(budget int) error {
						var err error
						value, err = c.predictBudget(ctx, crop, prompt, budget)
						return err
					})
				}
				// 空白或截断的结构化输出不可直接入库。表格走局部文本重试，公式保留原图。
				if e != nil && !(errors.Is(e, errMCIncomplete) && (b.kind == "equation" || b.kind == "table")) {
					return fmt.Errorf("%s: %w", id, e)
				}
			}
			var series *mcSeries
			rendered := html.EscapeString(strings.TrimSpace(value))
			switch b.kind {
			case "title", "doc_title":
				rendered = "# " + rendered
			case "paragraph_title":
				rendered = "## " + rendered
			case "list_item":
				rendered = "- " + rendered
			case "code", "algorithm":
				rendered = "    " + strings.ReplaceAll(strings.Trim(value, "\r\n"), "\n", "\n    ")
			case "equation":
				if !visual {
					rendered = mcFormula(value)
					if rendered == "" {
						result.Metadata[id] = "formula_review"
					}
				}
			case "table":
				value, rendered, e = c.recognizeTable(ctx, im, b, crop, value, result.Metadata, id)
				if e != nil {
					return fmt.Errorf("%s: %w", id, e)
				}
				if rendered != "" && req.FileType == "pdf" && enabled(c.config.MergeTables) {
					series = mcStructured(value, loc)
				}
			}
			if visual || rendered == "" {
				var data bytes.Buffer
				if err := png.Encode(&data, crop); err != nil {
					return err
				}
				total += int64(data.Len())
				if total > minerUMaxImageBytes() {
					return errors.New("插图超限")
				}
				name := id + ".png"
				ref := types.ImageRef{Filename: name, MimeType: "image/png", OriginalRef: "images/" + name, ImageData: data.Bytes()}
				if req.FileType == "pdf" {
					ref.SourceLocators = types.SourceLocators{loc}
				}
				result.ImageRefs = append(result.ImageRefs, ref)
				rendered = "![](" + ref.OriginalRef + ")"
				if b.kind == "table" {
					rendered = "**表格待复核**\n\n" + rendered
				} else if b.kind == "equation" && enabled(c.config.EnableFormula) {
					rendered = "**公式待复核**\n\n" + rendered
				}
			}
			bodyBytes += int64(len(rendered))
			if bodyBytes > 16<<20 {
				return errors.New("解析内容超限")
			}
			pageUnits = append(pageUnits, mcUnit{b, loc, rendered, series})
		}
		if len(pageUnits) == 0 {
			return errInvalidMinerULayout
		}
		mcOrder(pageUnits)
		for _, u := range pageUnits {
			n := len(units)
			if req.FileType == "pdf" && n > 0 && units[n-1].series != nil && u.series != nil && units[n-1].series.join(u.series) {
				continue
			}
			units = append(units, u)
		}
		return nil
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, errMCTransient) {
			return nil, err
		}
		return &types.ReadResult{Error: err.Error()}, nil
	}
	if retries.count > 0 {
		result.Metadata["retry_count"] = fmt.Sprint(retries.count)
		result.Metadata["recovered_pages"] = fmt.Sprint(retries.recovered)
	}
	prev := ""
	lastPage := 0
	for _, u := range units {
		b, loc, rendered := u.b, u.loc, u.rendered
		if lastPage != loc.Page {
			prev = ""
		}
		lastPage = loc.Page
		var spans []types.SourceBlock
		if u.series != nil && u.series.first.Page != u.series.last.Page {
			rendered, spans = u.series.render()
			result.Metadata[loc.SourceID] = fmt.Sprintf("continued_table rows=%d joins=%d", len(u.series.rows), u.series.joins)
		}
		if b.continued && prev == "text" {
			last, _ := utf8.DecodeLastRuneInString(md.String())
			first, _ := utf8.DecodeRuneInString(rendered)
			if last < 128 && first < 128 {
				md.WriteByte(' ')
				pos++
			}
		} else if md.Len() > 0 {
			md.WriteString("\n\n")
			pos += 2
		}
		from := pos
		md.WriteString(rendered)
		pos += utf8.RuneCountInString(rendered)
		if md.Len() > 16<<20 {
			return &types.ReadResult{Error: "解析内容超限"}, nil
		}
		prev = b.kind
		if req.FileType != "pdf" {
			continue
		}
		if len(spans) == 0 {
			result.SourceBlocks = append(result.SourceBlocks, types.SourceBlock{Start: from, End: pos, Locator: loc})
		} else {
			for _, span := range spans {
				span.Start += from
				span.End += from
				result.SourceBlocks = append(result.SourceBlocks, span)
			}
		}
	}
	if md.Len() == 0 {
		return &types.ReadResult{Error: "文档仅含空白页"}, nil
	}
	result.MarkdownContent, result.ImageRefs = ensureOriginalImageRef(req, md.String(), result.ImageRefs)
	return result, nil
}
