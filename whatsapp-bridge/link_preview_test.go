package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 800, 800))
	for x := 0; x < 800; x++ {
		for y := 0; y < 800; y++ {
			img.Set(x, y, color.RGBA{200, 150, 0, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestBuildLinkPreview(t *testing.T) {
	pngData := testPNG(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/casos/1", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><head><title>x</title>
<meta property="og:title" content="#1 · Tour &amp; Guimarães">
<meta property="og:description" content="Tipo: Tour · 10 pax">
<meta property="og:image" content="/icon.png"></head></html>`))
	})
	mux.HandleFunc("/icon.png", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(pngData) })
	mux.HandleFunc("/gone", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	msg, large := buildLinkPreview("Ver caso: " + srv.URL + "/casos/1.")
	if msg == nil {
		t.Fatal("expected a preview")
	}
	if got := msg.GetTitle(); got != "#1 · Tour & Guimarães" {
		t.Errorf("title = %q", got)
	}
	if got := msg.GetDescription(); got != "Tipo: Tour · 10 pax" {
		t.Errorf("description = %q", got)
	}
	if got := msg.GetMatchedText(); got != srv.URL+"/casos/1" {
		t.Errorf("matched text = %q", got)
	}
	thumb, _, err := image.Decode(bytes.NewReader(msg.GetJPEGThumbnail()))
	if err != nil {
		t.Fatalf("thumbnail not decodable: %v", err)
	}
	if thumb.Bounds().Dx() != 300 || thumb.Bounds().Dy() != 300 {
		t.Errorf("thumbnail size = %v", thumb.Bounds())
	}
	full, _, err := image.Decode(bytes.NewReader(large))
	if err != nil {
		t.Fatalf("large image not decodable: %v", err)
	}
	if full.Bounds().Dx() != 800 || full.Bounds().Dy() != 800 {
		t.Errorf("large image size = %v (800px source should not be scaled)", full.Bounds())
	}
}

func TestBuildLinkPreviewNothingToShow(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()

	if m, _ := buildLinkPreview("sem ligação"); m != nil {
		t.Error("no URL should give nil")
	}
	if m, _ := buildLinkPreview(srv.URL + "/gone"); m != nil {
		t.Error("404 should give nil")
	}
	if m, _ := buildLinkPreview("http://127.0.0.1:1/x"); m != nil {
		t.Error("unreachable should give nil")
	}
}

func TestLinkPreviewIfOff(t *testing.T) {
	if got := linkPreviewIf(nil, "https://example.invalid/x", false); got != nil {
		t.Fatalf("preview built although the sender turned it off: %v", got)
	}
}

func TestSendRequestLinkPreviewDefault(t *testing.T) {
	var on, off SendMessageRequest
	if err := json.Unmarshal([]byte(`{"recipient":"a","message":"b"}`), &on); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"recipient":"a","message":"b","link_preview":false}`), &off); err != nil {
		t.Fatal(err)
	}
	if !(on.LinkPreview == nil || *on.LinkPreview) || off.LinkPreview == nil || *off.LinkPreview {
		t.Fatalf("default must keep the card, false must drop it: %v %v", on.LinkPreview, off.LinkPreview)
	}
}
