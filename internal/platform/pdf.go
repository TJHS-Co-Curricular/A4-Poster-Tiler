package platform

import "errors"

// ErrNoPDFEngine：这台电脑没有可用的 PDF 引擎（网页会改用 pdf.js）。
var ErrNoPDFEngine = errors.New("这台电脑没有 Windows 的 PDF 引擎")
