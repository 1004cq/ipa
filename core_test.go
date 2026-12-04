package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseXMLPlistAndRecord(t *testing.T) {
	data := []byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>UDID</key><string>0000000000000000000000000000000000000001</string><key>PRODUCT</key><string>iPhone</string><key>VERSION</key><string>17.5</string></dict></plist>`)
	dict, err := plistDict(data)
	if err != nil {
		t.Fatal(err)
	}
	record, err := recordFromPlist(dict)
	if err != nil {
		t.Fatal(err)
	}
	if record.UDID == "" || record.Product != "iPhone" || record.Version != "17.5" {
		t.Fatalf("unexpected record: %+v", record)
	}
}

func TestInspectIPA(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.ipa")
	out, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	entry, err := zw.Create("Payload/Demo.app/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = entry.Write([]byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>com.example.demo</string><key>CFBundleShortVersionString</key><string>2.3.4</string><key>CFBundleDisplayName</key><string>Demo &amp; Test</string><key>CFBundleIconFiles</key><array><string>AppIcon60x60</string></array></dict></plist>`))
	icon, err := zw.Create("Payload/Demo.app/AppIcon60x60@2x.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = icon.Write([]byte("\x89PNG\r\n\x1a\nicon"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := inspectIPA(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.BundleID != "com.example.demo" || info.Version != "2.3.4" || info.Name != "Demo & Test" {
		t.Fatalf("unexpected info: %+v", info)
	}
	if len(info.IconData) == 0 || info.IconExt != ".png" {
		t.Fatalf("icon was not extracted: ext=%q bytes=%d", info.IconExt, len(info.IconData))
	}
}

func TestManifestUsesAppInfo(t *testing.T) {
	manifest := generateManifest(AppInfo{BundleID: "com.example.demo", Version: "1.2", Name: "A & B"}, "https://example.com/signed/x.ipa")
	for _, value := range []string{"com.example.demo", "1.2", "A &amp; B", "https://example.com/signed/x.ipa"} {
		if !strings.Contains(manifest, value) {
			t.Errorf("manifest missing %q", value)
		}
	}
	if !bytes.Contains([]byte(manifest), []byte("bundle-identifier")) {
		t.Error("missing metadata")
	}
}

func TestParseBinaryPlist(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString("YnBsaXN0MDDTAQIDBAUGXfATQ0ZCdW5kbGVEaXNwbGF5TmFtZV8QEkNGQnVuZGxlSWRlbnRpZmllcl8QGkNGQnVuZGxlU2hvcnRWZXJzaW9uU3RyaW5nW0JpbmFyeSBEZW1vXxASY29tLmV4YW1wbGUuYmluYXJ5UzMuMQgPJTpXY3gAAAAAAAABAQAAAAAAAAAHAAAAAAAAAAAAAAAAAAAAfA==")
	if err != nil {
		t.Fatal(err)
	}
	dict, err := plistDict(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := plistString(dict["CFBundleIdentifier"]); got != "com.example.binary" {
		t.Fatalf("unexpected identifier: %q", got)
	}
}

func TestMalformedBinaryPlistReturnsError(t *testing.T) {
	cases := [][]byte{
		append([]byte("bplist00"), make([]byte, 32)...),
		append(append([]byte("bplist00"), make([]byte, 32)...), 0),
	}
	for _, data := range cases {
		if _, err := parsePlist(data); err == nil {
			t.Error("malformed binary plist was accepted")
		}
	}
}
