package storage

import (
	"bytes"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/jpeg"
	_ "image/png"
)

// MakeThumbnail 解码常见图片（JPEG/PNG/GIF）并生成不超过 maxSide 的 JPEG 缩略图，
// 返回缩略图字节与原图宽高。
func MakeThumbnail(data []byte, maxSide int) (thumb []byte, width, height int, err error) {
	if maxSide <= 0 {
		maxSide = 256
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	width, height = w, h
	if w <= 0 || h <= 0 {
		return nil, width, height, image.ErrFormat
	}
	nw, nh := w, h
	if w > maxSide || h > maxSide {
		if w >= h {
			nw = maxSide
			nh = max(1, h*maxSide/w)
		} else {
			nh = maxSide
			nw = max(1, w*maxSide/h)
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		sy := b.Min.Y + y*h/nh
		for x := 0; x < nw; x++ {
			sx := b.Min.X + x*w/nw
			c := color.RGBAModel.Convert(img.At(sx, sy)).(color.RGBA)
			out.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 80}); err != nil {
		return nil, width, height, err
	}
	return buf.Bytes(), width, height, nil
}
