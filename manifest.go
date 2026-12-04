package main

import (
	"encoding/xml"
	"fmt"
	"strings"
)

type manifest struct {
	XMLName xml.Name     `xml:"plist"`
	Version string       `xml:"version,attr"`
	Dict    manifestDict `xml:"dict"`
}

type manifestDict struct {
	Payload []any `xml:"-"`
}

func generateManifest(info AppInfo, ipaURL string) string {
	escape := func(value string) string { return xmlEscape(value) }
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>items</key>
  <array>
    <dict>
      <key>assets</key>
      <array>
        <dict>
          <key>kind</key><string>software-package</string>
          <key>url</key><string>%s</string>
        </dict>
      </array>
      <key>metadata</key>
      <dict>
        <key>bundle-identifier</key><string>%s</string>
        <key>bundle-version</key><string>%s</string>
        <key>kind</key><string>software</string>
        <key>title</key><string>%s</string>
      </dict>
    </dict>
  </array>
</dict>
</plist>
`, escape(ipaURL), escape(info.BundleID), escape(info.Version), escape(info.Name))
}

func xmlEscape(value string) string {
	var out strings.Builder
	_ = xml.EscapeText(&out, []byte(value))
	return out.String()
}
