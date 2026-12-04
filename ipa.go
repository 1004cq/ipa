package main

import (
	"archive/zip"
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
}

func inspectIPA(filename string) (AppInfo, error) {
	reader, err := zip.OpenReader(filename)
	if err != nil {
		return AppInfo{}, fmt.Errorf("open IPA: %w", err)
	}
	defer reader.Close()
	for _, file := range reader.File {
		name := path.Clean(file.Name)
		if !strings.HasPrefix(name, "Payload/") || !strings.HasSuffix(name, ".app/Info.plist") || strings.Contains(name, "..") {
			continue
		}
		if file.UncompressedSize64 > 4<<20 {
			return AppInfo{}, errors.New("Info.plist is too large")
		}
		rc, err := file.Open()
		if err != nil {
			return AppInfo{}, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, 4<<20))
		rc.Close()
		if err != nil {
			return AppInfo{}, err
		}
		dict, err := plistDict(data)
		if err != nil {
			return AppInfo{}, fmt.Errorf("parse Info.plist: %w", err)
		}
		info := AppInfo{
			BundleID: plistString(dict["CFBundleIdentifier"]),
			Version:  plistString(dict["CFBundleShortVersionString"]),
			Name:     plistString(dict["CFBundleDisplayName"]),
		}
		if info.Version == "" {
			info.Version = plistString(dict["CFBundleVersion"])
		}
		if info.Name == "" {
			info.Name = plistString(dict["CFBundleName"])
		}
		if info.BundleID == "" || info.Version == "" {
			return AppInfo{}, errors.New("Info.plist missing bundle identifier or version")
		}
		if info.Name == "" {
			info.Name = info.BundleID
		}
		return info, nil
	}
	return AppInfo{}, errors.New("Payload/*.app/Info.plist not found")
}
