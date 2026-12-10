package platform

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

// pdfScript 用 Windows 自带的 PDF 引擎（Windows.Data.Pdf，Windows 10 / 11 都有）把第 1 页转成 PNG。
// 透明图层很多的 PDF（例如 Canva、Illustrator 做的海报），pdf.js 要转好几分钟，这个只要十几秒。
// 只能写 ASCII：Windows PowerShell 5.1 读没有 BOM 的脚本时用系统代码页。
// 第一行输出 pages=页数 w=宽 h=高（第 1 页大小，单位 DIP = 1/96 英寸）；出错写到 stderr，exit 1。
const pdfScript = `param([string]$Pdf, [string]$Out, [int]$Width, [int]$Height)
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
try {
  Add-Type -AssemblyName System.Runtime.WindowsRuntime
  $null = [Windows.Storage.StorageFile, Windows.Storage, ContentType = WindowsRuntime]
  $null = [Windows.Data.Pdf.PdfDocument, Windows.Data.Pdf, ContentType = WindowsRuntime]
  $null = [Windows.Graphics.Imaging.BitmapEncoder, Windows.Graphics, ContentType = WindowsRuntime]
  $m = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 }
  $asOp = ($m | Where-Object { $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1' })[0]
  $asAct = ($m | Where-Object { $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncAction' })[0]
  function Wait-Op($op, [Type]$t) { $k = $asOp.MakeGenericMethod($t).Invoke($null, @($op)); $k.Wait(-1) | Out-Null; $k.Result }
  function Wait-Act($op) { $k = $asAct.Invoke($null, @($op)); $k.Wait(-1) | Out-Null }
  $file = Wait-Op ([Windows.Storage.StorageFile]::GetFileFromPathAsync($Pdf)) ([Windows.Storage.StorageFile])
  $doc = Wait-Op ([Windows.Data.Pdf.PdfDocument]::LoadFromFileAsync($file)) ([Windows.Data.Pdf.PdfDocument])
  $page = $doc.GetPage(0)
  $inv = [Globalization.CultureInfo]::InvariantCulture
  [Console]::Out.WriteLine('pages=' + $doc.PageCount + ' w=' + $page.Size.Width.ToString($inv) + ' h=' + $page.Size.Height.ToString($inv))
  if ($Height -le 0) { $Height = [int][Math]::Round($Width * $page.Size.Height / $page.Size.Width) }
  $opt = New-Object Windows.Data.Pdf.PdfPageRenderOptions
  $opt.DestinationWidth = [uint32]$Width
  $opt.DestinationHeight = [uint32]$Height
  $opt.BitmapEncoderId = [Windows.Graphics.Imaging.BitmapEncoder]::PngEncoderId
  $dir = Wait-Op ([Windows.Storage.StorageFolder]::GetFolderFromPathAsync((Split-Path $Out))) ([Windows.Storage.StorageFolder])
  $outFile = Wait-Op ($dir.CreateFileAsync((Split-Path $Out -Leaf), [Windows.Storage.CreationCollisionOption]::ReplaceExisting)) ([Windows.Storage.StorageFile])
  $stream = Wait-Op ($outFile.OpenAsync([Windows.Storage.FileAccessMode]::ReadWrite)) ([Windows.Storage.Streams.IRandomAccessStream])
  try { Wait-Act ($page.RenderToStreamAsync($stream, $opt)) } finally { $stream.Dispose() }
  exit 0
} catch {
  [Console]::Error.WriteLine($_.Exception.GetBaseException().Message)
  exit 1
}
`

var pdfInfoRe = regexp.MustCompile(`pages=(\d+) w=([\d.]+) h=([\d.]+)`)

// RenderPDF 把 pdfPath 第 1 页照 w × h 像素转成 PNG 存到 outPath（h = 0 照比例算）。
// 回传页数和第 1 页大小（pt）。用 powershell.exe 叫 Windows 的 PDF 引擎，不开窗口。
func RenderPDF(ctx context.Context, pdfPath, outPath string, w, h int) (pages int, wPt, hPt float64, err error) {
	script := filepath.Join(filepath.Dir(outPath), "render.ps1")
	if err := os.WriteFile(script, []byte(pdfScript), 0o644); err != nil {
		return 0, 0, 0, err
	}
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if _, err := os.Stat(ps); err != nil {
		ps = "powershell.exe"
	}
	cmd := exec.CommandContext(ctx, ps, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-File", script, "-Pdf", pdfPath, "-Out", outPath, "-Width", strconv.Itoa(w), "-Height", strconv.Itoa(h))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	m := pdfInfoRe.FindStringSubmatch(stdout.String())
	if runErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if ctx.Err() != nil {
			msg = "等太久，已经停止"
		} else if msg == "" {
			msg = runErr.Error()
		}
		return 0, 0, 0, fmt.Errorf("Windows PDF 引擎：%s", msg)
	}
	if m == nil {
		return 0, 0, 0, fmt.Errorf("Windows PDF 引擎没有回传页面大小")
	}
	pages, _ = strconv.Atoi(m[1])
	dw, _ := strconv.ParseFloat(m[2], 64)
	dh, _ := strconv.ParseFloat(m[3], 64)
	return pages, dw * 0.75, dh * 0.75, nil // DIP（1/96 英寸）→ pt（1/72 英寸）
}
