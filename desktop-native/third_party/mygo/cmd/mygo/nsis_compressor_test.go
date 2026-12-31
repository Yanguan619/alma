package main

import (
	"strings"
	"testing"
)

// alma patch: windows.compressor picks the SetCompressor of the installer
// script, and nothing but a SetCompressor argument may be given.

func TestInstallerScriptCompressor(t *testing.T) {
	cfg := func(compressor string) *Config {
		c := &Config{
			Name:       "Alma",
			Slug:       "alma",
			Identifier: "com.yetone.alma",
			Version:    "0.4.3220",
		}
		c.Windows.Compressor = compressor
		return c
	}
	files := "  File \"C:\\stage\\Alma.exe\"\n"
	for _, tt := range []struct {
		compressor string
		want       string
	}{
		{"", "SetCompressor /SOLID lzma\n"},
		{"/SOLID lzma", "SetCompressor /SOLID lzma\n"},
		{"/SOLID zlib", "SetCompressor /SOLID zlib\n"},
		{"zlib", "SetCompressor zlib\n"},
		{"  bzip2  ", "SetCompressor bzip2\n"},
	} {
		script, err := installerScript(cfg(tt.compressor), `C:\stage\a-setup.exe`, "Alma.exe", files, "", "")
		if err != nil {
			t.Fatalf("installerScript(%q): %v", tt.compressor, err)
		}
		if !strings.Contains(script, tt.want) {
			t.Errorf("installerScript(%q) does not hold %q", tt.compressor, tt.want)
		}
		if n := strings.Count(script, "SetCompressor"); n != 1 {
			t.Errorf("installerScript(%q) has %d SetCompressor lines, want 1", tt.compressor, n)
		}
	}
}

func TestCheckCompressorRejectsWhatIsNotOne(t *testing.T) {
	for _, bad := range []string{
		"lz4",
		"/SOLID",
		"zlib\nFile C:\\Windows\\System32\\evil.exe",
		"/SOLID zlib\n!include evil.nsh",
		"/FINAL /SOLID zlib",
	} {
		if err := checkCompressor(bad); err == nil {
			t.Errorf("checkCompressor(%q) = nil, want an error", bad)
		}
	}
	c := &Config{Name: "Alma", Slug: "alma", Identifier: "com.yetone.alma", Version: "1.0.0"}
	c.Windows.Compressor = "zlib\nOutFile evil.exe"
	if err := c.validate(); err == nil {
		t.Error("Config.validate accepted a compressor that is not one")
	}
	c.Windows.Compressor = "/SOLID zlib"
	if err := c.validate(); err != nil {
		t.Errorf("Config.validate rejected /SOLID zlib: %v", err)
	}
}
