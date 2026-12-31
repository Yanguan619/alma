package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestSelfTestEnvIsHermetic: the self-test runs in the environment of whoever
// launched the pack — which, on a developer's machine, is a running Alma. Its
// ALMA_VERSION made the packaged Go server report the *running* app's version
// as its own ("version": "0.4.3202" against "goVersion": "0.4.3220",
// versionMismatch: true), and its ALMA_RESOURCES_PATH / ALMA_WEB_DIR /
// MYGO_APP_DIR point at the installed copy rather than the one just packed.
// The self-test has to test the package, so those four are cleared.
func TestSelfTestEnvIsHermetic(t *testing.T) {
	for _, kv := range []string{
		"ALMA_VERSION=0.4.3202",
		"ALMA_RESOURCES_PATH=D:\\Program Files\\Alma\\alma-server\\resources",
		"ALMA_WEB_DIR=D:\\Program Files\\Alma\\alma-server\\resources\\web",
		"MYGO_APP_DIR=D:\\Program Files\\Alma",
		"ALMA_PORT=23001",
		"ALMA_DATA_DIR=C:\\Users\\someone\\AppData\\Roaming\\alma",
		"ALMA_KEEP_ME=1",
	} {
		t.Setenv(kv[:strings.IndexByte(kv, '=')], kv[strings.IndexByte(kv, '=')+1:])
	}

	sandbox := t.TempDir()
	env := selfTestEnv(sandbox)
	got := map[string]string{}
	for _, kv := range env {
		if i := strings.IndexByte(kv, '='); i >= 0 {
			got[strings.ToUpper(kv[:i])] = kv[i+1:]
		}
	}

	for _, name := range []string{"ALMA_RESOURCES_PATH", "ALMA_WEB_DIR", "MYGO_APP_DIR"} {
		if _, ok := got[name]; ok {
			t.Errorf("%s is still in the self-test's environment (%q); it describes the running app", name, got[name])
		}
	}
	if v, ok := got["ALMA_VERSION"]; ok {
		t.Errorf("ALMA_VERSION is still %q; the package would report the running app's version", v)
	}
	// The three that were already cleared stay cleared, but present as empty
	// so a child that looks them up does not fall back to its own default.
	for _, name := range []string{"ALMA_PORT", "ALMA_DATA_DIR", "ALMA_SERVER_CMD"} {
		if v, ok := got[name]; !ok || v != "" {
			t.Errorf("%s should be set to the empty string, got %q (present: %v)", name, v, ok)
		}
	}
	if got["ALMA_KEEP_ME"] != "1" {
		t.Errorf("an unrelated variable was dropped from the environment: %q", got["ALMA_KEEP_ME"])
	}
	if got["ALMA_SELFTEST_DATA_DIR"] != sandbox {
		t.Errorf("ALMA_SELFTEST_DATA_DIR = %q, want %q", got["ALMA_SELFTEST_DATA_DIR"], sandbox)
	}
	if want := filepath.Join(sandbox, "report.json"); got["ALMA_SELFTEST_REPORT"] != want {
		t.Errorf("ALMA_SELFTEST_REPORT = %q, want %q", got["ALMA_SELFTEST_REPORT"], want)
	}
	if want := filepath.Join(sandbox, "home"); got["HOME"] != want {
		t.Errorf("HOME = %q, want %q", got["HOME"], want)
	}
}
