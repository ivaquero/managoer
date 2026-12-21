package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// maxUploadBytes 是客户端压缩目标：压缩到 500KB 以内再上传（设计约束 300–500KB）。
const maxUploadBytes = 500 << 10

var imageExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true}

func isImagePath(p string) bool {
	return imageExts[strings.ToLower(filepath.Ext(strings.TrimSpace(p)))]
}

// filterImagePaths 过滤出支持的图片扩展名文件（去重、保持顺序）。
func filterImagePaths(paths []string) []string {
	out := make([]string, 0, len(paths))
	seen := map[string]bool{}
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] || !isImagePath(p) {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// prepareImageForUpload 读取本地图片：不超过 500KB 时原样上传；否则解码后等比缩小（长边 ≤1600）
// 并以递减 JPEG 质量重编码，直到不超过 500KB。返回上传文件名与字节。
func prepareImageForUpload(path string) (string, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", nil, fmt.Errorf("读取图片失败：%w", err)
	}
	name := filepath.Base(path)
	if len(raw) <= maxUploadBytes {
		return name, raw, nil
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".webp" || ext == ".gif" {
		return "", nil, fmt.Errorf("WebP/GIF 图片超过 500KB，请先转换为 JPG 或 PNG")
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", nil, fmt.Errorf("图片无法解码，请使用 JPG 或 PNG：%w", err)
	}
	sides := []int{1600, 1200, 900, 640}
	qualities := []int{82, 72, 62, 50, 40}
	var smallest []byte
	for _, side := range sides {
		img := resizeDown(src, side)
		for _, q := range qualities {
			var buf bytes.Buffer
			if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q}); err != nil {
				return "", nil, fmt.Errorf("压缩图片失败：%w", err)
			}
			if smallest == nil || buf.Len() < len(smallest) {
				smallest = append([]byte(nil), buf.Bytes()...)
			}
			if buf.Len() <= maxUploadBytes {
				return outNameJPG(name), buf.Bytes(), nil
			}
			if q <= 50 {
				break
			}
		}
	}
	if smallest != nil && len(smallest) <= maxUploadBytes {
		return outNameJPG(name), smallest, nil
	}
	return "", nil, fmt.Errorf("图片压缩后仍超过 500KB，请更换更小的图片")
}

func outNameJPG(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	return base + ".jpg"
}

// resizeDown 将图片等比缩小到长边不超过 maxSide（区域平均下采样）；已足够小则返回原图。
func resizeDown(src image.Image, maxSide int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxSide && h <= maxSide {
		return src
	}
	long := w
	if h > long {
		long = h
	}
	scale := float64(maxSide) / float64(long)
	nw := int(math.Round(float64(w) * scale))
	nh := int(math.Round(float64(h) * scale))
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		sy0 := b.Min.Y + y*h/nh
		sy1 := b.Min.Y + (y+1)*h/nh
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		if sy1 > b.Max.Y {
			sy1 = b.Max.Y
		}
		for x := 0; x < nw; x++ {
			sx0 := b.Min.X + x*w/nw
			sx1 := b.Min.X + (x+1)*w/nw
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			if sx1 > b.Max.X {
				sx1 = b.Max.X
			}
			var r, g, bl, al, n uint32
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					cr, cg, cb, ca := src.At(sx, sy).RGBA()
					r += cr >> 8
					g += cg >> 8
					bl += cb >> 8
					al += ca >> 8
					n++
				}
			}
			if n > 0 {
				dst.SetRGBA(x, y, color.RGBA{uint8(r / n), uint8(g / n), uint8(bl / n), uint8(al / n)})
			}
		}
	}
	return dst
}
