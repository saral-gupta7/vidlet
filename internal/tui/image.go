package tui

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // thumbnail decoding
	_ "image/png"
	"os"
	"strings"

	"github.com/charmbracelet/x/ansi/kitty"
	"golang.org/x/image/draw"
)

// ImageMode selects how images are drawn in the terminal.
type ImageMode string

const (
	ImagesAuto   ImageMode = "auto"
	ImagesKitty  ImageMode = "kitty"  // kitty graphics protocol, full resolution
	ImagesBlocks ImageMode = "blocks" // unicode half blocks, works everywhere
)

// ResolveImageMode turns "auto" into a concrete mode for this terminal.
//
// Full-resolution images use the kitty graphics protocol with Unicode
// placeholders: the picture is uploaded once, then "drawn" by ordinary text
// cells. That plays nicely with Bubble Tea's cell renderer (no stray pixels
// when the screen changes). Supported by kitty and Ghostty; tmux can't pass
// it through reliably, so it falls back to blocks there.
func ResolveImageMode(m string) ImageMode {
	switch ImageMode(strings.ToLower(m)) {
	case ImagesKitty:
		return ImagesKitty
	case ImagesBlocks:
		return ImagesBlocks
	}
	if os.Getenv("TMUX") != "" || strings.HasPrefix(os.Getenv("TERM"), "screen") {
		return ImagesBlocks
	}
	term, prog := os.Getenv("TERM"), strings.ToLower(os.Getenv("TERM_PROGRAM"))
	switch {
	case term == "xterm-kitty", os.Getenv("KITTY_WINDOW_ID") != "":
		return ImagesKitty
	case term == "xterm-ghostty", prog == "ghostty", os.Getenv("GHOSTTY_RESOURCES_DIR") != "":
		return ImagesKitty
	}
	return ImagesBlocks
}

// decodeImage decodes JPEG/PNG bytes.
func decodeImage(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

// cellAspect is the assumed height/width ratio of a terminal cell.
const cellAspect = 2.1

// fitCells returns the cell box (cols×rows) that fits img inside maxCols×maxRows
// while preserving its aspect ratio.
func fitCells(img image.Image, maxCols, maxRows int) (cols, rows int) {
	b := img.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 || maxCols < 1 || maxRows < 1 {
		return 0, 0
	}
	ratio := float64(b.Dy()) / float64(b.Dx()) // h/w in pixels
	cols = maxCols
	rows = int(float64(cols)*ratio/cellAspect + 0.5)
	if rows > maxRows {
		rows = maxRows
		cols = int(float64(rows)*cellAspect/ratio + 0.5)
	}
	return max(1, min(cols, maxCols)), max(1, rows)
}

// ---- half blocks ---------------------------------------------------------------

// renderBlocks draws img with upper-half blocks: each cell shows two vertically
// stacked pixels (fg = top, bg = bottom). The image is resampled with
// Catmull-Rom first, which keeps edges and text far crisper than naive sampling.
func renderBlocks(img image.Image, maxCols, maxRows int) string {
	if img == nil {
		return ""
	}
	b := img.Bounds()
	// Half blocks give square-ish pixels, so fit in pixel space: cols × rows*2.
	cols := maxCols
	px := cols * b.Dy() / max(1, b.Dx())
	if px > maxRows*2 {
		px = maxRows * 2
		cols = px * b.Dx() / max(1, b.Dy())
	}
	px -= px % 2
	if cols < 1 || px < 2 {
		return ""
	}
	dst := image.NewRGBA(image.Rect(0, 0, cols, px))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)

	var sb strings.Builder
	sb.Grow(cols * px * 20)
	for y := 0; y < px; y += 2 {
		var lastTop, lastBot [3]uint8
		first := true
		for x := 0; x < cols; x++ {
			i := dst.PixOffset(x, y)
			j := dst.PixOffset(x, y+1)
			top := [3]uint8{dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2]}
			bot := [3]uint8{dst.Pix[j], dst.Pix[j+1], dst.Pix[j+2]}
			if first || top != lastTop {
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm", top[0], top[1], top[2])
			}
			if first || bot != lastBot {
				fmt.Fprintf(&sb, "\x1b[48;2;%d;%d;%dm", bot[0], bot[1], bot[2])
			}
			sb.WriteString("▀")
			lastTop, lastBot, first = top, bot, false
		}
		sb.WriteString("\x1b[0m")
		if y+2 < px {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

// ---- kitty graphics --------------------------------------------------------------

// kittyUpload returns the escape sequence that transmits img as image id and
// creates a virtual placement of cols×rows cells for Unicode placeholders.
// The image is pre-scaled so we never ship more pixels than the box can show.
func kittyUpload(id int, img image.Image, cols, rows int) (string, error) {
	// ~12×26 px per cell is plenty for retina terminals; cap the upload size.
	maxW, maxH := cols*14, rows*30
	b := img.Bounds()
	if b.Dx() > maxW || b.Dy() > maxH {
		scale := min(float64(maxW)/float64(b.Dx()), float64(maxH)/float64(b.Dy()))
		w, h := max(1, int(float64(b.Dx())*scale)), max(1, int(float64(b.Dy())*scale))
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
		img = dst
	}
	var buf bytes.Buffer
	err := kitty.EncodeGraphics(&buf, img, &kitty.Options{
		Action:           kitty.TransmitAndPut,
		ID:               id,
		Format:           kitty.PNG,
		Transmission:     kitty.Direct,
		Chunk:            true,
		VirtualPlacement: true,
		Columns:          cols,
		Rows:             rows,
		Quiet:            2,
	})
	return buf.String(), err
}

// kittyDelete frees an uploaded image in the terminal.
func kittyDelete(id int) string {
	return fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", id)
}

// kittyPlaceholders renders the cols×rows grid of placeholder cells that the
// terminal replaces with the image. The image id travels in the foreground
// color (256-color form, so ids must be 1..255); every cell carries explicit
// row and column diacritics.
func kittyPlaceholders(id, cols, rows int) string {
	var sb strings.Builder
	for r := 0; r < rows; r++ {
		fmt.Fprintf(&sb, "\x1b[38;5;%dm", id)
		for c := 0; c < cols; c++ {
			sb.WriteRune(kitty.Placeholder)
			sb.WriteRune(kitty.Diacritic(r))
			sb.WriteRune(kitty.Diacritic(c))
		}
		sb.WriteString("\x1b[39m")
		if r < rows-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

// ---- upload bookkeeping ------------------------------------------------------------

// imageCache tracks which images have been uploaded to the terminal (and at
// what size) so each is sent once, and freed on exit.
type imageCache struct {
	uploaded map[int][2]int // id → cols, rows
}

// ensure returns the escape sequence needed to make image id available at
// cols×rows, or "" when it's already there.
func (c *imageCache) ensure(id int, img image.Image, cols, rows int) string {
	if c.uploaded == nil {
		c.uploaded = map[int][2]int{}
	}
	if c.uploaded[id] == [2]int{cols, rows} {
		return ""
	}
	seq, err := kittyUpload(id, img, cols, rows)
	if err != nil {
		return ""
	}
	c.uploaded[id] = [2]int{cols, rows}
	return seq
}

func (c *imageCache) cleanup() string {
	var sb strings.Builder
	for id := range c.uploaded {
		sb.WriteString(kittyDelete(id))
	}
	c.uploaded = nil
	return sb.String()
}
