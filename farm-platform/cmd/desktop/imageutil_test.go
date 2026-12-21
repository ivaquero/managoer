package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestFilterImagePaths(t *testing.T) {
	got := filterImagePaths([]string{"C:/a/x.JPG", "C:/a/y.txt", "C:/a/x.JPG", " C:/a/z.png ", ""})
	if len(got) != 2 || got[0] != "C:/a/x.JPG" || got[1] != "C:/a/z.png" {
		t.Fatalf("图片过滤异常：%v", got)
	}
}

func TestPrepareImageForUploadPassthroughSmall(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 6, 6))
	img.SetRGBA(0, 0, color.RGBA{G: 200, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "small.png")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	name, data, err := prepareImageForUpload(p)
	if err != nil || name != "small.png" || !bytes.Equal(data, buf.Bytes()) {
		t.Fatalf("小图应原样上传：name=%q len=%d err=%v", name, len(data), err)
	}
}

func TestPrepareImageForUploadCompressesLarge(t *testing.T) {
	dir := t.TempDir()
	// 随机噪声大图，PNG 体积明显超过 500KB
	img := image.NewRGBA(image.Rect(0, 0, 900, 900))
	rng := rand.New(rand.NewSource(42))
	for y := 0; y < 900; y++ {
		for x := 0; x < 900; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(rng.Intn(256)), G: uint8(rng.Intn(256)), B: uint8(rng.Intn(256)), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if buf.Len() <= maxUploadBytes {
		t.Fatalf("测试图片应大于 500KB，实际 %d", buf.Len())
	}
	p := filepath.Join(dir, "big.png")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	name, data, err := prepareImageForUpload(p)
	if err != nil {
		t.Fatalf("压缩失败：%v", err)
	}
	if name != "big.jpg" {
		t.Fatalf("压缩后应转为 jpg 文件名，实际 %q", name)
	}
	if len(data) > maxUploadBytes {
		t.Fatalf("压缩后仍超过 500KB：%d", len(data))
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "jpeg" {
		t.Fatalf("压缩结果应为可解码 JPEG：format=%q err=%v", format, err)
	}
	if cfg.Width > 1600 || cfg.Height > 1600 || cfg.Width < 1 {
		t.Fatalf("压缩尺寸异常：%dx%d", cfg.Width, cfg.Height)
	}
}

func TestPrepareImageForUploadRejectsUnsupportedOversize(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "big.webp")
	if err := os.WriteFile(p, make([]byte, maxUploadBytes+10), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := prepareImageForUpload(p); err == nil {
		t.Fatal("超大 WebP 应提示先转换格式")
	}
}
