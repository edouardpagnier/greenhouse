package desktop

import (
	"bytes"
	"image/png"
	"testing"
)

func TestTrayIconIsTemplateImage(t *testing.T) {
	for _, bud := range []bool{false, true} {
		img, err := png.Decode(bytes.NewReader(trayIconPNG(bud)))
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != trayIconSize || b.Dy() != trayIconSize {
			t.Fatalf("size = %v", b)
		}
		opaque := 0
		for y := 0; y < trayIconSize; y++ {
			for x := 0; x < trayIconSize; x++ {
				r, g, b, a := img.At(x, y).RGBA()
				if r != 0 || g != 0 || b != 0 {
					// Template images must be pure black + alpha. Premultiplied
					// black stays 0 whatever the alpha.
					t.Fatalf("non-black pixel at %d,%d", x, y)
				}
				if a > 0x8000 {
					opaque++
				}
			}
		}
		if opaque < 150 {
			t.Errorf("bud=%v: icon looks empty (%d opaque pixels)", bud, opaque)
		}
	}
	if bytes.Equal(trayIconPNG(false), trayIconPNG(true)) {
		t.Error("bud variant is identical to the plain icon")
	}
}
