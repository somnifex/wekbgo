package docparser

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"time"

	"github.com/somnifex/wekbgo/internal/types"
)

var mcImageTypes = []string{"png", "jpg", "jpeg", "bmp", "tiff", "gif", "webp"}

func mcConvert() string {
	if p, e := exec.LookPath("magick"); e == nil {
		return p
	}
	if runtime.GOOS != "windows" {
		p, _ := exec.LookPath("convert")
		return p
	}
	return ""
}

func (mcEngine) FileTypes(_ bool) []string {
	files := []string{}
	if mcPreflight("pdf", false) == nil {
		files = append(files, "pdf")
	}
	if mcConvert() != "" {
		files = append(files, mcImageTypes...)
	}
	return files
}

func (mcEngine) Preflight(ft string, isURL bool) error { return mcPreflight(ft, isURL) }
func mcPreflight(ft string, isURL bool) error {
	if isURL {
		return errors.New("MinerU Compatible 仅接受上传文件")
	}
	if ft == "pdf" {
		for _, exe := range []string{"pdfinfo", "pdftoppm"} {
			if _, e := exec.LookPath(exe); e != nil {
				return errors.New("缺少 poppler-utils")
			}
		}
		return nil
	}
	if !slices.Contains(mcImageTypes, ft) {
		return errors.New("MinerU Compatible 不支持此文件格式")
	}
	if mcConvert() == "" {
		return errors.New("缺少 ImageMagick")
	}
	return nil
}

var mcPageCount = regexp.MustCompile(`(?m)^Pages:[ \t]+([0-9]+)\s*$`)

func mcPages(ctx context.Context, req *types.ReadRequest, visit func(int, image.Image) error) error {
	if e := mcPreflight(req.FileType, req.URL != ""); e != nil {
		return e
	}
	dir, err := os.MkdirTemp("", "mc-render-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	input := filepath.Join(dir, "input."+req.FileType)
	if err = os.WriteFile(input, req.FileContent, 0600); err != nil {
		return err
	}
	run := func(maxBytes int64, tool string, args ...string) ([]byte, error) {
		child, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		cmd := exec.CommandContext(child, tool, args...)
		stdout, e := cmd.StdoutPipe()
		if e != nil {
			return nil, e
		}
		if e = cmd.Start(); e != nil {
			return nil, e
		}
		data, e := readCapped(stdout, maxBytes)
		if e != nil {
			cancel()
		}
		err := cmd.Wait()
		if e != nil || err != nil {
			return nil, errors.New("文件检查或渲染失败、超时或超限")
		}
		return data, nil
	}
	// 固定解码格式与文件名，按帧输出并限制解码资源。
	if req.FileType != "pdf" {
		format := req.FileType
		if format == "jpg" {
			format = "jpeg"
		}
		args := []string{
			"-limit", "thread", "2", "-limit", "memory", "128MiB", "-limit", "map", "256MiB",
			"-limit", "disk", "256MiB", "-limit", "width", "8192", "-limit", "height", "8192",
			"-limit", "list-length", "32", format + ":" + input, "-coalesce", "-auto-orient",
			"-background", "white", "-alpha", "remove", "-resize", "2000x2000>", "-depth", "8", "png:-",
		}
		data, e := run(64<<20, mcConvert(), args...)
		if e != nil || len(data) == 0 {
			return errors.New("图片格式、帧数或尺寸无效")
		}
		buf := bytes.NewReader(data)
		for i := 1; buf.Len() > 0; i++ {
			if i > 32 {
				return errors.New("图片超过 32 帧")
			}
			im, e := png.Decode(buf)
			if e != nil {
				return errors.New("图片解码失败")
			}
			if e = visit(i, im); e != nil {
				return e
			}
		}
		return nil
	}
	info, e := run(1<<20, "pdfinfo", input)
	if e != nil {
		return e
	}
	matches := mcPageCount.FindAllSubmatch(info, 2)
	if len(matches) != 1 {
		return errors.New("无法读取 PDF 页数")
	}
	n, e := strconv.Atoi(string(matches[0][1]))
	if e != nil || n < 1 || n > 200 {
		return errors.New("单次 MinerU 解析支持 1 至 200 页 PDF")
	}
	for i := 1; i <= n; i++ {
		p := strconv.Itoa(i)
		data, e := run(20<<20, "pdftoppm", "-f", p, "-l", p, "-singlefile", "-cropbox", "-scale-to", "2000", "-png", input)
		if e != nil {
			return e
		}
		im, e := png.Decode(bytes.NewReader(data))
		if e != nil {
			return e
		}
		if e = visit(i, im); e != nil {
			return e
		}
	}
	return nil
}
