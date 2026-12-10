//go:build !windows

package platform

import "context"

// RenderPDF 只有 Windows 有（用 Windows 自带的 PDF 引擎）；其它系统由网页用 pdf.js 转。
func RenderPDF(ctx context.Context, pdfPath, outPath string, w, h int) (pages int, wPt, hPt float64, err error) {
	return 0, 0, 0, ErrNoPDFEngine
}
