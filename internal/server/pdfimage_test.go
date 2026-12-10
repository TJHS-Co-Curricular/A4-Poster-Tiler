package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// PDF 转图片：成功时回传 PNG 和页面大小，暂存的 PDF / PNG 马上删掉
func TestPDFImage(t *testing.T) {
	s, dir := newServer(t)
	s.CacheDir = filepath.Join(dir, "cache")
	var gotW, gotH int
	s.RenderPDF = func(ctx context.Context, in, out string, w, h int) (int, float64, float64, error) {
		if b, _ := os.ReadFile(in); string(b) != fakePDF {
			t.Errorf("暂存的 PDF 内容不对")
		}
		gotW, gotH = w, h
		return 3, 6781.89, 3507.02, os.WriteFile(out, []byte("\x89PNG 测试"), 0o644)
	}
	for i := 0; i < 2; i++ { // 重送一次结果一样
		w := do(s, "POST", "/api/pdf-image?w=1600&h=0", fakePDF, xapp, "127.0.0.1:5555")
		if w.Code != 200 || w.Body.String() != "\x89PNG 测试" {
			t.Fatalf("第 %d 次：%d %s", i+1, w.Code, w.Body)
		}
		if w.Header().Get("Content-Type") != "image/png" || w.Header().Get("X-Pdf-Pages") != "3" ||
			w.Header().Get("X-Pdf-Width") != "6781.890" || w.Header().Get("X-Pdf-Height") != "3507.020" {
			t.Fatalf("标头不对：%v", w.Header())
		}
	}
	if gotW != 1600 || gotH != 0 {
		t.Errorf("大小传错：%d × %d", gotW, gotH)
	}
	left, _ := os.ReadDir(s.CacheDir)
	if len(left) != 0 {
		t.Errorf("cache 里还留着 %d 个暂存", len(left))
	}
}

func TestPDFImageRejects(t *testing.T) {
	s, dir := newServer(t)
	s.CacheDir = filepath.Join(dir, "cache")
	s.RenderPDF = func(ctx context.Context, in, out string, w, h int) (int, float64, float64, error) {
		return 0, 0, 0, errors.New("测试用的失败")
	}
	cases := []struct {
		target, body string
		hdr          map[string]string
		code         int
	}{
		{"/api/pdf-image?w=1600&h=0", fakePDF, nil, 403},       // 没有 X-App
		{"/api/pdf-image?w=0&h=0", fakePDF, xapp, 400},         // 宽度不对
		{"/api/pdf-image?w=16000&h=16000", fakePDF, xapp, 400}, // 太大
		{"/api/pdf-image?w=1600&h=0", "不是 PDF", xapp, 400},     // 不是 PDF
		{"/api/pdf-image?w=1600&h=0", fakePDF, xapp, 500},      // 引擎失败 → 网页改用 pdf.js
	}
	for _, c := range cases {
		if w := do(s, "POST", c.target, c.body, c.hdr, "127.0.0.1:5555"); w.Code != c.code {
			t.Errorf("%s %q：要 %d，得到 %d %s", c.target, c.body, c.code, w.Code, w.Body)
		}
	}
	if left, _ := os.ReadDir(s.CacheDir); len(left) != 0 {
		t.Errorf("失败后 cache 里还留着 %d 个暂存", len(left))
	}
	s.RenderPDF = nil
	if w := do(s, "POST", "/api/pdf-image?w=1600&h=0", fakePDF, xapp, "127.0.0.1:5555"); w.Code != 501 {
		t.Errorf("没有引擎时要 501，得到 %d", w.Code)
	}
}
