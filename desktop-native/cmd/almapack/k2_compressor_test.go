package main

import "testing"

// -win-compressor is the installer's NSIS SetCompressor: it goes into
// mygo.json's windows.compressor, and only for a Windows build.
func TestK2CompressorConfig(t *testing.T) {
	for _, tt := range []struct {
		name, goos, flag string
		want             string // "" = windows.compressor is left out
	}{
		{"unset", "windows", "", ""},
		{"/SOLID zlib", "windows", "/SOLID zlib", "/SOLID zlib"},
		{"trimmed", "windows", "  zlib \n", "zlib"},
		{"darwin ignores it", "darwin", "/SOLID zlib", ""},
	} {
		p := &packer{goos: tt.goos}
		p.k2.winCompressor = tt.flag
		cfg := map[string]any{"windows": map[string]any{"signCommand": "signtool %1"}}
		p.k2CompressorConfig(cfg)
		win, _ := cfg["windows"].(map[string]any)
		got, _ := win["compressor"].(string)
		if got != tt.want {
			t.Errorf("%s: windows.compressor = %q, want %q", tt.name, got, tt.want)
		}
		if win["signCommand"] != "signtool %1" {
			t.Errorf("%s: k2CompressorConfig dropped the other windows keys: %v", tt.name, win)
		}
	}
	// A config with no windows section yet gets one.
	p := &packer{goos: "windows"}
	p.k2.winCompressor = "/SOLID zlib"
	cfg := map[string]any{}
	p.k2CompressorConfig(cfg)
	if win, _ := cfg["windows"].(map[string]any); win["compressor"] != "/SOLID zlib" {
		t.Errorf("no windows section: %v", cfg)
	}
}
