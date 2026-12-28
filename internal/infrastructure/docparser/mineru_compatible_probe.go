package docparser

import (
	"context"
	"errors"
	"image"
	"image/draw"
	"strings"
	"time"

	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

func (c *mcReader) feature(ctx context.Context, feature string) (bool, error) {
	// 使用矢量字形绘制样张，避免放大低分辨率点阵字引入识别歧义。
	const scale = 4
	faceFont, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return false, err
	}
	face, err := opentype.NewFace(faceFont, &opentype.FaceOptions{Size: 12 * scale, DPI: 72})
	if err != nil {
		return false, err
	}
	defer face.Close()
	im := image.NewRGBA(image.Rect(0, 0, 210*scale, 210*scale))
	draw.Draw(im, im.Bounds(), image.White, image.Point{}, draw.Src)
	label := func(x, y int, s string) {
		d := font.Drawer{Dst: im, Src: image.Black, Face: face, Dot: fixed.P(x*scale, y*scale)}
		d.DrawString(s)
	}
	line := func(x, y, w, h int) {
		draw.Draw(im, image.Rect(x*scale, y*scale, (x+w)*scale, (y+h)*scale), image.Black, image.Point{}, draw.Src)
	}
	prompt := mcText
	switch feature {
	case "layout", "text":
		label(16, 64, "Document 6729")
		if feature == "layout" {
			prompt = mcDetect
		}
	case "table":
		prompt = "\nTable Recognition:"
		for i := 0; i < 4; i++ {
			line(15+60*i, 60, 1, 81)
		}
		for i := 0; i < 3; i++ {
			line(15, 60+40*i, 181, 1)
		}
		label(30, 85, "A")
		label(90, 85, "B")
		label(150, 85, "C")
		label(30, 125, "17")
		label(150, 125, "89")
	case "formula":
		prompt = "\nFormula Recognition:"
		label(46, 105, "x + 23 = 49")
	case "image":
		prompt = "\nImage Analysis:"
		label(42, 25, "FIG 8723")
		line(42, 105, 36, 60)
		line(120, 55, 36, 110)
		line(22, 165, 155, 2)
	default:
		return false, errors.New("未知检测项目")
	}
	// 模型会将 1036×1036 输入视作版面任务。区域识别使用与生产流程相同的紧裁剪。
	region := func(x, y, w, h int) image.Image { return im.SubImage(image.Rect(x*scale, y*scale, w*scale, h*scale)) }
	var sample image.Image
	switch feature {
	case "text":
		sample = region(12, 50, 110, 70)
	case "formula":
		sample = region(42, 92, 115, 111)
	case "table":
		sample = mcResize(region(12, 57, 199, 144), 1036, 482)
	default:
		sample = mcResize(im, 1036, 1036)
	}
	value, err := c.predict(ctx, sample, prompt)
	if err != nil {
		return false, err
	}
	clean := strings.Join(strings.Fields(value), "")
	switch feature {
	case "layout":
		blocks, err := mcLayout(value)
		if err != nil {
			return false, nil
		}
		for _, b := range blocks {
			switch b.kind {
			case "text", "title", "doc_title", "paragraph_title":
				return true, nil
			}
		}
		return false, nil
	case "table":
		want := mcTable("<fcel>A<fcel>B<fcel>C<nl><fcel>17<ecel><fcel>89<nl>")
		return want != "" && mcTable(value) == want, nil
	case "formula":
		return strings.Contains(clean, "x+23=49"), nil
	case "image":
		return strings.Contains(clean, "8723"), nil
	default:
		return strings.Contains(clean, "6729"), nil
	}
}

// 仅显式检查时用合成样张发起推理。单项识别不匹配不代表模型连接不可用。
type MinerUProbe struct {
	Capabilities map[string]string `json:"capabilities"`
	Calls        int               `json:"calls"`
}

func ProbeMinerUCompatible(ctx context.Context, models interfaces.ModelService, meter api.Meter, cfg *types.MinerUCompatibleConfig, mode string) (*MinerUProbe, error) {
	features := []string{"layout", "text"}
	switch mode {
	case "basic", "":
	case "full":
		features = append(features, "table", "formula", "image")
	case "layout", "text", "table", "formula", "image":
		features = []string{mode}
	default:
		return nil, errors.New("未知检测项目")
	}
	reader, err := (mcEngine{models: models, meter: meter}).reader(ctx, cfg)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	result := &MinerUProbe{Capabilities: map[string]string{}}
	for _, f := range features {
		result.Capabilities[f] = "unknown"
		if ctx.Err() != nil {
			continue
		}
		result.Calls++
		ok, err := reader.feature(ctx, f)
		if err != nil {
			continue
		}
		if ok {
			result.Capabilities[f] = "passed"
		} else {
			result.Capabilities[f] = "mismatch"
		}
	}
	return result, nil
}
