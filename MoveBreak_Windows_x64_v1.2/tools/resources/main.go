// Command resources produces the Windows icon group, version data and manifest.
// Regenerate in the root of the app with: go run ./tools/resources
// The COFF object is picked up automatically by the Windows AMD64 Go linker.
// Only the Go standard library is needed.
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"unicode/utf16"
)

type data []byte

func (d *data) u16(vals ...int) {
	for _, v := range vals {
		*d = binary.LittleEndian.AppendUint16(*d, uint16(v))
	}
}
func (d *data) u32(vals ...int) {
	for _, v := range vals {
		*d = binary.LittleEndian.AppendUint32(*d, uint32(v))
	}
}
func (d *data) write(s []byte)   { *d = append(*d, s...) }
func (d *data) patch(pos, n int) { binary.LittleEndian.PutUint32((*d)[pos:], uint32(n)) }
func (d *data) align() {
	for len(*d)%4 != 0 {
		*d = append(*d, 0)
	}
}
func wide(s string) data {
	var d data
	for _, v := range utf16.Encode([]rune(s + "\x00")) {
		d.u16(int(v))
	}
	return d
}

// The walker is drawn as rounded strokes in a 64-unit coordinate system.
var strokes = [][5]float64{
	{17, 33, 21, 25.5, 2.5}, {21, 25.5, 32, 22.5, 2.5},
	{32, 22.5, 40, 31, 2.5}, {40, 31, 48, 31, 2.5},
	{32, 23, 28, 35, 3.55},
	{28, 35, 24, 45, 3}, {24, 45, 14.5, 51, 3},
	{28, 35, 39, 40.5, 3}, {39, 40.5, 42.5, 53, 3},
}

func person(x, y, extra float64) bool {
	if (x-36)*(x-36)+(y-12)*(y-12) <= 5.25*5.25 {
		return true
	}
	for _, p := range strokes {
		px, py := x-p[0], y-p[1]
		dx, dy := p[2]-p[0], p[3]-p[1]
		t := math.Max(0, math.Min(1, (px*dx+py*dy)/(dx*dx+dy*dy)))
		ex, ey := px-t*dx, py-t*dy
		if ex*ex+ey*ey <= (p[4]+extra)*(p[4]+extra) {
			return true
		}
	}
	return false
}
func walker(n int) *image.NRGBA {
	im := image.NewNRGBA(image.Rect(0, 0, n, n))
	const samples = 8
	extra := math.Max(0, 1.6-float64(n)/18)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			inside, white := 0, 0
			for v := 0; v < samples; v++ {
				for u := 0; u < samples; u++ {
					px := (float64(x) + (float64(u)+0.5)/samples) * 64 / float64(n)
					py := (float64(y) + (float64(v)+0.5)/samples) * 64 / float64(n)
					dx := math.Max(0, math.Abs(px-32)-17)
					dy := math.Max(0, math.Abs(py-32)-17)
					if dx*dx+dy*dy > 15*15 {
						continue
					}
					inside++
					if person(px, py, extra) {
						white++
					}
				}
			}
			if inside != 0 {
				tint := func(c int) uint8 { return uint8(c + ((255-c)*white+inside/2)/inside) }
				alpha := uint8((255*inside + samples*samples/2) / (samples * samples))
				im.SetNRGBA(x, y, color.NRGBA{R: tint(0x10), G: tint(0x76), B: tint(0x62), A: alpha})
			}
		}
	}
	return im
}

// Windows icon payload: a bottom-up BGRA bitmap and a 1-bit AND mask.
// The high-resolution image is stored as PNG, as supported since Vista.
func icon(n int) data {
	im := walker(n)
	if n == 256 {
		var buf bytes.Buffer
		if err := png.Encode(&buf, im); err != nil {
			panic(err)
		}
		return buf.Bytes()
	}
	var d data
	d.u32(40, n, n*2)
	d.u16(1, 32)
	d.u32(0, n*n*4, 0, 0, 0, 0)
	stride := (n + 31) / 32 * 4
	mask := make([]byte, n*stride)
	for row := 0; row < n; row++ {
		for x := 0; x < n; x++ {
			c := im.NRGBAAt(x, n-1-row)
			d = append(d, c.B, c.G, c.R, c.A)
			if c.A == 0 {
				mask[row*stride+x/8] |= 0x80 >> uint(x%8)
			}
		}
	}
	d.write(mask)
	return d
}

func versionBlock(key string, isText bool, value data, children ...data) data {
	var d data
	if isText {
		d.u16(0, len(value)/2, 1)
	} else {
		d.u16(0, len(value), 0)
	}
	d.write(wide(key))
	d.align()
	d.write(value)
	for _, child := range children {
		d.align()
		d.write(child)
	}
	binary.LittleEndian.PutUint16(d, uint16(len(d)))
	return d
}
func version() data {
	var fixed, translation data
	fixed.u32(0xfeef04bd, 0x10000, 0x10002, 0, 0x10002, 0, 0x3f, 0, 0x40004, 1, 0, 0, 0)
	translation.u16(0x0409, 1200, 0x0804, 1200)
	field := func(k, v string) data { return versionBlock(k, true, wide(v)) }
	english := versionBlock("040904b0", true, nil,
		field("FileDescription", "MoveBreak · Sit, stand and step reminders"),
		field("FileVersion", "1.2.0.0"),
		field("InternalName", "MoveBreak"),
		field("OriginalFilename", "MoveBreak.exe"),
		field("ProductName", "MoveBreak"),
		field("ProductVersion", "1.2.0"),
	)
	table := versionBlock("080404b0", true, nil,
		field("FileDescription", "动一动 · 坐站与踏步提醒"),
		field("FileVersion", "1.2.0.0"),
		field("InternalName", "MoveBreak"),
		field("OriginalFilename", "MoveBreak.exe"),
		field("ProductName", "动一动"),
		field("ProductVersion", "1.2.0"),
	)
	return versionBlock("VS_VERSION_INFO", false, fixed,
		versionBlock("StringFileInfo", true, nil, english, table),
		versionBlock("VarFileInfo", true, nil, versionBlock("Translation", false, translation)))
}

const manifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity name="MoveBreak.Desktop" version="1.2.0.0" processorArchitecture="amd64" type="win32"/>
  <description>MoveBreak</description>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
    </application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">System</dpiAwareness>
    </windowsSettings>
  </application>
</assembly>`

// A resource directory contains sorted numeric type, ID and language levels.
func resources() (data, []int) {
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 256}
	var group data
	group.u16(0, 1, len(sizes))
	icons := make([]data, len(sizes))
	for i, n := range sizes {
		icons[i] = icon(n)
		group = append(group, byte(n), byte(n), 0, 0)
		group.u16(1, 32)
		group.u32(len(icons[i]))
		group.u16(i + 1)
	}
	kinds := []struct {
		id    int
		items []data
	}{
		{3, icons}, {14, []data{group}}, {16, []data{version()}}, {24, []data{data(manifest)}},
	}
	var r data
	const subdir = 1 << 31
	directory := func(n int) int {
		r.u32(0, 0, 0)
		r.u16(0, n)
		entries := len(r)
		r.write(make([]byte, 8*n))
		return entries
	}
	top := directory(len(kinds))
	var langs []int
	var payloads []data
	for i, kind := range kinds {
		r.patch(top+8*i, kind.id)
		r.patch(top+8*i+4, subdir|len(r))
		ids := directory(len(kind.items))
		for j, payload := range kind.items {
			r.patch(ids+8*j, j+1)
			r.patch(ids+8*j+4, subdir|len(r))
			lang := directory(1)
			r.patch(lang, 0) // Language-neutral resource.
			langs = append(langs, lang+4)
			payloads = append(payloads, payload)
		}
	}
	var reloc []int
	for i, pos := range langs {
		r.patch(pos, len(r))
		reloc = append(reloc, len(r))
		r.u32(0, len(payloads[i]), 0, 0)
	}
	for i, pos := range reloc {
		r.patch(pos, len(r))
		r.write(payloads[i])
		r.align()
	}
	return r, reloc
}

func main() {
	r, reloc := resources()
	const header = 20 + 40
	relpos := header + len(r)
	sympos := relpos + 10*len(reloc)
	var obj data
	obj.u16(0x8664, 1) // AMD64, one section.
	obj.u32(0, sympos, 2)
	obj.u16(0, 0)
	name := []byte(".rsrc\x00\x00\x00")
	obj.write(name)
	obj.u32(0, 0, len(r), header, relpos, 0)
	obj.u16(len(reloc), 0)
	obj.u32(0x40300040) // Initialized read-only data, DWORD alignment.
	obj.write(r)
	for _, pos := range reloc {
		obj.u32(pos, 0)
		obj.u16(3) // IMAGE_REL_AMD64_ADDR32NB.
	}
	obj.write(name)
	obj.u32(0)
	obj.u16(1, 0)
	obj = append(obj, 3, 1) // Static symbol + auxiliary section record.
	obj.u32(len(r))
	obj.u16(len(reloc), 0)
	obj.u32(0)
	obj.u16(0, 0, 0)
	obj.u32(4) // Empty string table.
	if err := os.WriteFile("resources_windows_amd64.syso", obj, 0644); err != nil {
		panic(err)
	}
}
