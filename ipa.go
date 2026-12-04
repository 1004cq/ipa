package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

type AppInfo struct {
	BundleID string `json:"bundleId"`
	Version  string `json:"version"`
	Name     string `json:"name"`
	Icon     string `json:"icon,omitempty"` // base64 data URL
}

func inspectIPA(filename string) (AppInfo, error) {
	reader, err := zip.OpenReader(filename)
	if err != nil {
		return AppInfo{}, fmt.Errorf("open IPA: %w", err)
	}
	defer reader.Close()

	var info AppInfo
	var iconData []byte

	for _, file := range reader.File {
		name := path.Clean(file.Name)
		if !strings.HasPrefix(name, "Payload/") || strings.Contains(name, "..") {
			continue
		}

		// Parse Info.plist
		if strings.HasSuffix(name, ".app/Info.plist") {
			if file.UncompressedSize64 > 4<<20 {
				return AppInfo{}, errors.New("Info.plist is too large")
			}
			rc, err := file.Open()
			if err != nil {
				continue
			}
			data, err := io.ReadAll(io.LimitReader(rc, 4<<20))
			rc.Close()
			if err != nil {
				continue
			}
			dict, err := plistDict(data)
			if err != nil {
				continue
			}
			info.BundleID = plistString(dict["CFBundleIdentifier"])
			info.Version = plistString(dict["CFBundleShortVersionString"])
			info.Name = plistString(dict["CFBundleDisplayName"])
			if info.Version == "" {
				info.Version = plistString(dict["CFBundleVersion"])
			}
			if info.Name == "" {
				info.Name = plistString(dict["CFBundleName"])
			}
		}

		// Extract icon (prefer larger ones)
		if strings.Contains(strings.ToLower(name), "appicon") && (strings.HasSuffix(name, ".png") || strings.HasSuffix(name, ".jpg")) {
			if file.UncompressedSize64 > 2<<20 {
				continue
			}
			rc, err := file.Open()
			if err != nil {
				continue
			}
			data, err := io.ReadAll(io.LimitReader(rc, 2<<20))
			rc.Close()
			if err == nil && len(data) > len(iconData) {
				iconData = data
			}
		}
	}

	if info.BundleID == "" || info.Version == "" {
		return AppInfo{}, errors.New("Info.plist missing bundle identifier or version")
	}
	if info.Name == "" {
		info.Name = info.BundleID
	}
	if len(iconData) > 0 {
		mime := "image/png"
		if bytes.HasPrefix(iconData, []byte{0xFF, 0xD8}) {
			mime = "image/jpeg"
		}
		info.Icon = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(iconData)
	}
	return info, nil
}
