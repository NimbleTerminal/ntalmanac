// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"sync"

	"github.com/NimbleMarkets/ntcharts3d"
)

// earthStyle is what the globe's surface shows.
type earthStyle int

const (
	earthPhoto earthStyle = iota // NASA's Blue Marble
	earthToon                    // a flat-colored drawing, in daylight where the Sun is up
	earthPlain                   // one color, the grid alone
	numEarthStyles
)

var earthNames = [numEarthStyles]string{"photo", "toon", "plain"}

// The world images, each with longitude across (180° W at the left) and latitude down (90° N at
// the top): the photograph is 2048 by 1024 pixels and the drawings 1024 by 512.
// earth/SOURCE.md says where they came from.
var (
	//go:embed earth/bluemarble.jpg
	bluemarbleJPG []byte
	//go:embed earth/toon-day.png
	toonDayPNG []byte
	//go:embed earth/toon-dusk.png
	toonDuskPNG []byte
	//go:embed earth/toon-lights.png
	toonLightsPNG []byte
)

// decodeEarth reads one of the pictures into plain red, green, blue and alpha bytes.
func decodeEarth(name string, data []byte) (*image.NRGBA, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("earth %s image: %w", name, err)
	}
	out := image.NewNRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Src)
	return out, nil
}

var photo struct {
	once    sync.Once
	texture *ntcharts3d.Texture
	err     error
}

// toonEarth is the drawn Earth: its surface in a day and a dusk palette, and the city lights,
// which are transparent wherever there is no city.
type toonEarth struct {
	day, dusk, lights *image.NRGBA
}

var toon struct {
	once sync.Once
	toonEarth
	err error

	// The last picture composed, which stands until the Sun has moved.
	mu      sync.Mutex
	sun     [3]float64
	texture *ntcharts3d.Texture
}

func loadToon() (*toonEarth, error) {
	toon.once.Do(func() {
		for _, p := range []struct {
			name string
			data []byte
			into **image.NRGBA
		}{{"toon day", toonDayPNG, &toon.day}, {"toon dusk", toonDuskPNG, &toon.dusk}, {"toon lights", toonLightsPNG, &toon.lights}} {
			if *p.into, toon.err = decodeEarth(p.name, p.data); toon.err != nil {
				return
			}
			if (*p.into).Bounds() != toon.day.Bounds() {
				toon.err = fmt.Errorf("earth %s image is %v and the day image %v: they must line up", p.name, (*p.into).Bounds(), toon.day.Bounds())
				return
			}
		}
	})
	return &toon.toonEarth, toon.err
}

const (
	// nightShade is how bright the dusk palette stays where the Sun is down.
	nightShade = 0.55
	// twilight is half the width of the band between day and night, as the sine of the Sun's
	// height: about seven degrees either side of the horizon.
	twilight = 0.12
)

// daylight is how much of full day a place has, 0 to 1, from the sine of the Sun's height above
// its horizon.
func daylight(sinHeight float64) float64 {
	d := max(0, min(1, (sinHeight+twilight)/(2*twilight)))
	return d * d * (3 - 2*d)
}

// compose is the drawn Earth with the Sun overhead at sun, a unit vector as onSphere gives: the
// day palette where the Sun is up, the dusk palette, darkened, where it is down, and the city
// lights where it is night and only there. Nothing else lights the globe in this style, so the
// picture is the whole look.
func (e *toonEarth) compose(sun [3]float64) *image.RGBA {
	b := e.day.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewRGBA(b)
	// The part of each column's dot product with the Sun that its longitude gives.
	across := make([]float64, w)
	for x := range across {
		lon := rad((float64(x)+0.5)/float64(w)*360 - 180)
		across[x] = math.Cos(lon)*sun[0] + math.Sin(lon)*sun[1]
	}
	for y := range h {
		lat := rad(90 - (float64(y)+0.5)/float64(h)*180)
		sinLat, cosLat := math.Sin(lat), math.Cos(lat)
		day, dusk, lit := e.day.Pix[y*e.day.Stride:], e.dusk.Pix[y*e.dusk.Stride:], e.lights.Pix[y*e.lights.Stride:]
		dst := out.Pix[y*out.Stride:]
		for x := range w {
			d := daylight(cosLat*across[x] + sinLat*sun[2])
			for c := range 3 {
				night := float64(dusk[4*x+c]) * nightShade
				v := night + (float64(day[4*x+c])-night)*d
				if a := float64(lit[4*x+3]) / 255 * (1 - d); a > 0 {
					v += (float64(lit[4*x+c]) - v) * a
				}
				dst[4*x+c] = uint8(v + 0.5)
			}
			dst[4*x+3] = 255
		}
	}
	return out
}

// earthTexture returns the picture a style wraps around the globe, or nil for the plain style.
// sun is the unit vector of the place the Sun is overhead, which the toon style is lit from.
func earthTexture(style earthStyle, sun [3]float64) (*ntcharts3d.Texture, error) {
	switch style {
	case earthPhoto:
		photo.once.Do(func() {
			var img *image.NRGBA
			if img, photo.err = decodeEarth("photo", bluemarbleJPG); photo.err != nil {
				return
			}
			// Opaque, so its bytes are an RGBA picture's, which the chart takes without looking
			// at every pixel again.
			photo.texture, photo.err = ntcharts3d.NewTexture(&image.RGBA{Pix: img.Pix, Stride: img.Stride, Rect: img.Rect})
		})
		return photo.texture, photo.err
	case earthToon:
		e, err := loadToon()
		if err != nil {
			return nil, err
		}
		toon.mu.Lock()
		defer toon.mu.Unlock()
		if toon.texture != nil && toon.sun == sun {
			return toon.texture, nil
		}
		texture, err := ntcharts3d.NewTexture(e.compose(sun))
		if err != nil {
			return nil, err
		}
		toon.sun, toon.texture = sun, texture
		return texture, nil
	}
	return nil, nil
}
