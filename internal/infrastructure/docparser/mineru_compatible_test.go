package docparser

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/utils"
)

func TestCompatibleLayouts(t *testing.T) {
	tag := "<|box_start|>0 0 400 200<|box_end|><|ref_start|>text<|ref_end|><|rotate_right|>"
	a, e := mcLayout(tag + tag)
	if e != nil || len(a) != 1 {
		t.Fatal(e)
	}
	im := image.NewRGBA(image.Rect(0, 0, 200, 200))
	im.Set(79, 0, color.White)
	rot := mcCrop(im, a[0])
	if rot.Bounds().Dx() != 40 || rot.Bounds().Dy() != 80 || color.GrayModel.Convert(rot.At(0, 0)).(color.Gray).Y != 255 {
		t.Fatal("rotation")
	}
	for _, x := range []string{"", tag + "<|box_start|>", "1 2 3 1001text", "1 1 1 1text", "1 2 3 4text\n正文"} {
		if _, err := mcLayout(x); err == nil {
			t.Fatal("bad layout accepted")
		}
	}
	b, e := mcLayout("100 100 200 200text\n0 0 300 300table")
	if e != nil || len(b) != 1 || b[0].kind != "table" {
		t.Fatal("overlap")
	}
}

func TestCompatibleTable(t *testing.T) {
	s := mcTable("<fcel>A&B<lcel><nl><ucel><xcel><nl>")
	if !strings.Contains(s, `rowspan="2" colspan="2">A&amp;B`) || mcTable("<fcel>A<lcel><nl><ucel><ecel><nl>") != "" || mcTable("1\t2\n3") != "" || strings.Count(mcTable("\tB\t\n\tC\t"), "<td>") != 6 {
		t.Fatal(s)
	}
}

func TestCompatibleContinuation(t *testing.T) {
	loc := func(n int) types.SourceLocator {
		return types.SourceLocator{Page: n, BBox: []float64{.1, .08, .9, .92}}
	}
	for _, q := range []struct {
		a, b string
		want bool
	}{{"时间\t动作\n12:00\t启用", "时间\t动作\n09:00\t停机", false}, {"时间\t动作\n12:00\t启用", "时间\t动作\n13:00\t停机", true}, {"编号\t金额\n1\t4", "编号\t金额\n\t200\n2\t300", false}, {"编号\t说明\n1\t初步", "编号\t说明\n\t核验\n2\t复查", true}} {
		a, b := mcStructured(q.a, loc(1)), mcStructured(q.b, loc(2))
		if a.join(b) != q.want {
			t.Fatal(q)
		}
	}
	if _, e := mcLayout("200 100 100 300text"); e == nil {
		t.Fatal("反向框")
	}
}

func TestMinerUCompatibleGroups(t *testing.T) {
	for _, tc := range []struct{ parent, standalone, child string }{
		{"list", "text", "list_item"}, {"image_block", "image", "chart"}, {"equation_block", "equation", "equation"},
	} {
		parent := mcBlock{kind: tc.parent, box: image.Rect(10, 20, 900, 300)}
		child := mcBlock{kind: tc.child, box: parent.box.Inset(20)}
		if got := mcGroups([]mcBlock{parent}); len(got) != 1 || got[0].kind != tc.standalone || got[0].box != parent.box {
			t.Fatalf("%s 单独出现时丢失区域: %+v", tc.parent, got)
		}
		if got := mcGroups([]mcBlock{parent, child}); len(got) != 1 || got[0].kind != tc.child || got[0].box != child.box {
			t.Fatalf("%s 应只处理子区域: %+v", tc.parent, got)
		}
	}
}

func TestMinerUCompatibleOrder(t *testing.T) {
	b, err := mcLayout("50 40 900 70title\n60 100 380 200text\n550 100 910 200text\n60 250 380 400text\n550 250 910 400text\n60 500 920 700table")
	if err != nil {
		t.Fatal(err)
	}
	var u []mcUnit
	for i, block := range b {
		u = append(u, mcUnit{b: block, rendered: fmt.Sprint(i)})
	}
	mcOrder(u)
	var got string
	for _, v := range u {
		got += v.rendered
	}
	if got != "013245" {
		t.Fatal(got)
	}
}

func TestMinerUCompatibleSeries(t *testing.T) {
	first := types.SourceLocator{Page: 1, SourceID: "p1", BBox: []float64{.1, .4, .9, .9}}
	next := types.SourceLocator{Page: 2, SourceID: "p2", BBox: []float64{.1, .1, .9, .5}}
	a := mcStructured("<fcel>序号<fcel>描述<nl><fcel>1<fcel>化工<nl>", first)
	b := mcStructured("<fcel>序号<fcel>描述<nl><ecel><fcel>报告<nl><fcel>2<fcel>复查<nl>", next)
	if a == nil || b == nil || !a.join(b) {
		t.Fatal("未合并续表")
	}
	body, blocks := a.render()
	if strings.Count(body, "序号") != 1 || len(blocks) != 7 {
		t.Fatal(body)
	}
	ids := map[string]bool{}
	for _, span := range blocks {
		id := span.Locator.SourceID
		if ids[id] {
			t.Fatal(id)
		}
		ids[id] = true
		text := string([]rune(body)[span.Start:span.End])
		if text == "报告" && span.Locator.Page != 2 {
			t.Fatal(span)
		}
	}
	if mcStructured("<fcel>序号<lcel><nl><fcel>1<fcel>化工<nl>", first) != nil {
		t.Fatal("跨列表头不应被扁平化")
	}
}

func TestMinerUCompatibleProtocol(t *testing.T) {
	t.Setenv("SSRF_WHITELIST", "127.0.0.1")
	utils.ResetSSRFWhitelistForTest()
	t.Cleanup(utils.ResetSSRFWhitelistForTest)
	for _, path := range []string{"", "/v1/", "/v1/chat/completions"} {
		target, err := MinerUCompatibleEndpoint("https://example.invalid" + path)
		if err != nil || target != "https://example.invalid/v1/chat/completions" {
			t.Fatal(target, err)
		}
	}
	for _, path := range []string{"/gateway", "/gateway/", "/gateway/chat/completions"} {
		target, err := MinerUCompatibleEndpoint("https://example.invalid" + path)
		if err != nil || target != "https://example.invalid/gateway/chat/completions" {
			t.Fatal(target, err)
		}
	}
	for _, path := range []string{"", "file:///tmp/test", "https://example.invalid?token=value"} {
		if _, err := MinerUCompatibleEndpoint(path); err == nil {
			t.Fatal(path)
		}
	}
	if mcPreflight("pdf", true) == nil || mcPreflight("docx", false) == nil {
		t.Fatal("不应接受 URL 和 Office")
	}
	if mcFormula(`\input{sample}`) != "" || mcFormula(`\[x+1\]`) != "$$\nx+1\n$$" {
		t.Fatal("公式格式错误")
	}
	for _, tt := range []struct {
		status  int
		content string
		want    error
	}{
		{401, "private-error", nil}, {429, "private-error", errMCTransient}, {503, "private-error", errMCTransient},
		{200, `{"choices":[{"finish_reason":"length","message":{"content":"private-error"}}]}`, errMCIncomplete},
		{200, `{"choices":[{"finish_reason":"stop","message":{"content":"   "}}]}`, errMCIncomplete},
		{200, `{"choices":[{"finish_reason":"stop","message":{"content":"","refusal":"no"}}]}`, nil},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tt.status); fmt.Fprint(w, tt.content) }))
		reader := mcReader{endpoint: api.Endpoint{Client: server.Client(), Model: "MinerU-4.0"}, url: server.URL}
		im := image.NewRGBA(image.Rect(0, 0, 32, 32))
		_, err := reader.predict(context.Background(), im, mcText)
		server.Close()
		if err == nil || strings.Contains(err.Error(), "private-error") || errors.Is(err, errMCTransient) != (tt.want == errMCTransient) || errors.Is(err, errMCIncomplete) != (tt.want == errMCIncomplete) {
			t.Fatal(tt.status, err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err = reader.predict(ctx, im, mcText); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}

func TestMinerUCompatibleSettings(t *testing.T) {
	off := false
	cfg := &types.ParserEngineConfig{MinerUCompatible: &types.MinerUCompatibleConfig{ModelID: "model-ref", EnableTable: &off}}
	if strings.Contains(fmt.Sprint(cfg.ToOverridesMap()), "model-ref") {
		t.Fatal("模型引用不应进入远程解析配置")
	}
	kept := types.MergeParserEngineConfigForUpdate(&types.ParserEngineConfig{}, cfg)
	if kept.MinerUCompatible.ModelID != "model-ref" || enabled(kept.MinerUCompatible.EnableTable) || !enabled(kept.MinerUCompatible.EnableFormula) {
		t.Fatal("配置丢失")
	}
	cleared := types.MergeParserEngineConfigForUpdate(&types.ParserEngineConfig{MinerUCompatible: &types.MinerUCompatibleConfig{}}, cfg)
	if cleared.MinerUCompatible.ModelID != "" {
		t.Fatal("无法解除绑定")
	}
}

func TestMinerUCompatibleGridText(t *testing.T) {
	im := image.NewGray(image.Rect(0, 0, 121, 81))
	for i := range im.Pix {
		im.Pix[i] = 255
	}
	const input = "ID   Site   Score\n1   North   17"
	if mcGridText(input, im) != input {
		t.Fatal("无网格不能猜测列数")
	}
	for x := 0; x < 121; x++ {
		for y := 0; y < 81; y++ {
			if x%40 == 0 || y%40 == 0 {
				im.SetGray(x, y, color.Gray{})
			}
		}
	}
	if got := mcGridText(input, im); got != "ID\tSite\tScore\n1\tNorth\t17" {
		t.Fatal(got)
	}
	const gap = "ID   Site   Score\n1       17"
	if mcGridText(gap, im) != gap {
		t.Fatal("缺失单元格不可错位")
	}
}

func TestMinerUCompatibleMergedGrid(t *testing.T) {
	im := image.NewGray(image.Rect(0, 0, 121, 161))
	for y := 0; y <= 160; y++ {
		for x := 0; x <= 120; x++ {
			if x%40 == 0 && (x != 80 || y >= 40) || y%40 == 0 && (y != 40 || x >= 40) {
				continue
			}
			im.SetGray(x, y, color.Gray{Y: 255})
		}
	}
	// 合并单元格内的字形横跨假想边界。
	for _, x := range []int{6, 7, 14, 15, 22, 23} {
		im.SetGray(x, 40, color.Gray{})
	}
	const raw = "区域温度\n最低最高\n北1022\n南1237"
	const retry = "区域\n温度\n最低\n最高\n北\n10\n22\n南\n12\n37"
	got := mcTable(mcRecoverGrid(raw, retry, im))
	if !strings.Contains(got, `rowspan="2">区域`) || !strings.Contains(got, `colspan="2">温度`) {
		t.Fatal(got)
	}
	if mcRecoverGrid(raw, retry+"0", im) != "" {
		t.Fatal("两次识别不一致")
	}
}
