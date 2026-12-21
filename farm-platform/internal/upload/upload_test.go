package upload

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"farm-platform/pkg/errs"
)

func TestSaveRejectsInvalidInput(t *testing.T) {
	svc := New(nil, t.TempDir())
	if _, err := svc.Save("a.jpg", nil, 1); err == nil {
		t.Fatal("空图片应被拒绝")
	}
	if _, err := svc.Save("a.txt", []byte("hello world"), 1); err == nil {
		t.Fatal("非图片内容应被拒绝")
	}
	oversize := make([]byte, MaxImageBytes+1)
	_, err := svc.Save("big.jpg", oversize, 1)
	var appErr *errs.Error
	if !errors.As(err, &appErr) || appErr.HTTPStatus != http.StatusRequestEntityTooLarge {
		t.Fatalf("超限图片应返回 413：%v", err)
	}
}

func TestDetectSupportedImageMime(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if mime := http.DetectContentType(buf.Bytes()); mime != "image/png" {
		t.Fatalf("PNG 识别失败：%q", mime)
	}
	if _, ok := extByMime[http.DetectContentType(buf.Bytes())]; !ok {
		t.Fatal("PNG 应在允许的图片类型中")
	}
	if _, ok := extByMime[http.DetectContentType([]byte("plain text"))]; ok {
		t.Fatal("文本不应被识别为允许的图片类型")
	}
}

func TestSafeNameAndPath(t *testing.T) {
	if got := safeName("", ".jpg"); got != "photo.jpg" {
		t.Fatalf("空文件名兜底失败：%q", got)
	}
	if got := safeName(`C:\field\现场照片.JPG`, ".jpg"); got != "现场照片.JPG" {
		t.Fatalf("文件名应只保留基础名：%q", got)
	}
	long := strings.Repeat("图", 100) + ".jpg"
	if got := safeName(long, ".jpg"); len([]rune(got)) > 80 {
		t.Fatalf("文件名应截断到 80 字以内，实际 %d", len([]rune(got)))
	}
	svc := New(nil, "uploads")
	if got := svc.filePath("/uploads/2026/12/abc.jpg"); !strings.HasSuffix(got, "uploads/2026/12/abc.jpg") && !strings.HasSuffix(got, `uploads\2026\12\abc.jpg`) {
		t.Fatalf("文件路径拼接异常：%q", got)
	}
}
