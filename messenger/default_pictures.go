package messenger

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"sync"

	"leafen.org/leafen/internal/servedfiles"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The pictures of those without one of their own, at addresses like any
// photo's (servePhoto), for programs that are given an address whether or not
// someone put a picture up. The screens draw a name's first letter instead.
const (
	// appPicture is the photo of an app without a picture of its own.
	appPicture = "app"
	// personPicture is a person's.
	personPicture = "person"
	// teamPicture is a workspace's.
	teamPicture = "workspace"
)

// drawnPerson is the default picture of a person: a head and shoulders.
var drawnPerson = sync.OnceValue(func() []byte {
	back, front := color.RGBA{R: 0xDA, G: 0xDC, B: 0xDF, A: 0xFF}, color.RGBA{R: 0xFA, G: 0xFA, B: 0xFB, A: 0xFF}
	within := func(x, y, centerX, centerY, wide, high float64) bool {
		x, y = (x-centerX)/wide, (y-centerY)/high
		return x*x+y*y <= 1
	}
	// Each pixel is looked at in some places, so the edges are smooth.
	const looks = 3
	out := image.NewRGBA(image.Rect(0, 0, photoSide, photoSide))
	for y := range photoSide {
		for x := range photoSide {
			inside := 0
			for at := range looks * looks {
				atX := (float64(x) + (float64(at%looks)+0.5)/looks) / photoSide
				atY := (float64(y) + (float64(at/looks)+0.5)/looks) / photoSide
				if within(atX, atY, 0.5, 0.39, 0.17, 0.17) || within(atX, atY, 0.5, 0.96, 0.33, 0.33) {
					inside++
				}
			}
			mix := func(from, to uint8) uint8 {
				return uint8((int(from)*(looks*looks-inside) + int(to)*inside) / (looks * looks))
			}
			out.SetRGBA(x, y, color.RGBA{R: mix(back.R, front.R), G: mix(back.G, front.G), B: mix(back.B, front.B), A: 0xFF})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, out); err != nil {
		return nil
	}
	return encoded.Bytes()
})

// serveDefaultPicture answers a default picture at its name; whether name is
// one's.
func serveDefaultPicture(response http.ResponseWriter, request *http.Request, name string) bool {
	switch name {
	case appPicture:
		http.Redirect(response, request, "/icon-96.png", http.StatusFound)
	case teamPicture:
		http.Redirect(response, request, "/service-icons/messenger-256.png", http.StatusFound)
	case personPicture:
		response.Header().Set("Cache-Control", "public, max-age=86400")
		if err := servedfiles.ServeByAddress(response, request, servedfiles.File{Name: "photo.png", Type: "image/png"}, false, bytes.NewReader(drawnPerson())); err != nil {
			guard.Failed("file answered", err)
			http.Error(response, "file_unreadable", http.StatusInternalServerError)
		}
	default:
		return false
	}
	return true
}

// wholePhotoURL is where any program, not only this server's own pages, loads
// a photo from, the default one for whom has none.
func (w *web) wholePhotoURL(profile store.Profile, otherwise string) string {
	address := photoURL(profile)
	if address == "" {
		address = Prefix + "photos/" + otherwise
	}
	return w.origin() + address
}
