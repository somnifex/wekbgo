package searchutil

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnrichIdenticalMarkdownImagesAtOriginalOffsets(t *testing.T) {
	const image = "![示例](https://example.test/a.png)"
	const info = `[{"url":"https://example.test/a.png","caption":"图注"}]`
	const block = "<image url=\"https://example.test/a.png\">\n<image_original>" + image + "</image_original>\n<image_caption>图注</image_caption>\n</image>"
	got := EnrichContentWithImageInfo("首段"+image+"中间文字"+image+"结尾", info)
	require.Equal(t, "首段"+block+"中间文字"+block+"结尾", got)
}
