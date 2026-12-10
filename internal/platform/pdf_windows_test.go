package platform

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 合成的 2 页 PDF：第 1 页 600 × 300 pt，左半红、右半蓝
func makeTestPDF() []byte {
	var b strings.Builder
	off := []int{}
	b.WriteString("%PDF-1.4\n")
	obj := func(s string) { off = append(off, b.Len()); fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(off), s) }
	content := "1 0 0 rg 0 0 300 300 re f 0 0 1 rg 300 0 300 300 re f"
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj("<< /Type /Pages /Kids [3 0 R 5 0 R] /Count 2 >>")
	obj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 300] /Contents 4 0 R >>")
	obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	obj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] >>")
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(off)+1)
	for _, o := range off {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(off)+1, x)
	return []byte(b.String())
}

func TestRenderPDFWindows(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "测试甲.pdf"), filepath.Join(dir, "out.png")
	os.WriteFile(in, makeTestPDF(), 0o644)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pages, wPt, hPt, err := RenderPDF(ctx, in, out, 400, 0)
	if err != nil {
		t.Fatal(err)
	}
	if pages != 2 || wPt < 599 || wPt > 601 || hPt < 299 || hPt > 301 {
		t.Fatalf("页数 / 大小不对：%d 页，%.1f × %.1f pt", pages, wPt, hPt)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 400 || b.Dy() != 200 {
		t.Fatalf("图片大小 %v，要 400 × 200", b)
	}
	r, _, bl, _ := img.At(100, 100).RGBA()
	r2, _, bl2, _ := img.At(300, 100).RGBA()
	if r>>8 < 200 || bl>>8 > 50 || r2>>8 > 50 || bl2>>8 < 200 {
		t.Fatalf("颜色不对：左 %d,%d 右 %d,%d", r>>8, bl>>8, r2>>8, bl2>>8)
	}
	// 坏掉的 PDF：回传错误，不会卡住
	os.WriteFile(in, []byte("%PDF-1.4\n坏掉的\n"), 0o644)
	if _, _, _, err := RenderPDF(ctx, in, out, 400, 0); err == nil {
		t.Fatal("坏掉的 PDF 应该回传错误")
	}
}
