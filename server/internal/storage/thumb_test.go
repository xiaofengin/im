package storage

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestMakeThumbnail(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 800, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 800; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x % 255), G: 100, B: 50, A: 255})
		}
	}
	var raw bytes.Buffer
	if err := png.Encode(&raw, img); err != nil {
		t.Fatal(err)
	}
	thumb, w, h, err := MakeThumbnail(raw.Bytes(), 200)
	if err != nil || w != 800 || h != 400 {
		t.Fatalf("MakeThumbnail = %d x %d, err=%v", w, h, err)
	}
	out, _, err := image.Decode(bytes.NewReader(thumb))
	if err != nil {
		t.Fatal(err)
	}
	if out.Bounds().Dx() != 200 || out.Bounds().Dy() != 100 {
		t.Fatalf("缩略图尺寸 = %dx%d, want 200x100", out.Bounds().Dx(), out.Bounds().Dy())
	}
	if _, _, _, err := MakeThumbnail([]byte("not an image"), 100); err == nil {
		t.Fatal("非图片数据应解码失败")
	}
}
