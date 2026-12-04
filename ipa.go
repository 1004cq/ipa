package main

import (
	"archive/zip"
	"bytes"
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
	IconURL  string `json:"iconUrl,omitempty"`
	IconData []byte `json:"-"`
	IconExt  string `json:"-"`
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
		info.IconData, info.IconExt = extractIcon(reader.File, path.Dir(name), dict)
		return info, nil
	}
	return AppInfo{}, errors.New("Payload/*.app/Info.plist not found")
}

func extractIcon(files []*zip.File, appDir string, dict map[string]any) ([]byte, string) {
	candidates := iconCandidates(dict)
	var best *zip.File
	for _, file := range files {
		name := path.Clean(file.Name)
		if !strings.HasPrefix(name, appDir+"/") || file.FileInfo().IsDir() || file.UncompressedSize64 > 8<<20 {
			continue
		}
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".png") && !strings.HasSuffix(lower, ".jpg") && !strings.HasSuffix(lower, ".jpeg") {
			continue
		}
		base := strings.TrimSuffix(path.Base(name), path.Ext(name))
		for _, candidate := range candidates {
			if base == candidate || strings.TrimSuffix(candidate, path.Ext(candidate)) == base {
				if best == nil || file.UncompressedSize64 > best.UncompressedSize64 {
					best = file
				}
			}
		}
	}
	if best == nil {
		for _, file := range files {
			name := path.Clean(file.Name)
			lower := strings.ToLower(name)
			if strings.HasPrefix(name, appDir+"/") && (strings.HasSuffix(lower, ".png") || strings.HasSuffix(lower, ".jpg") || strings.HasSuffix(lower, ".jpeg")) && strings.Contains(lower, "icon") && file.UncompressedSize64 <= 8<<20 {
				best = file
				break
			}
		}
	}
	if best == nil {
		return nil, ""
	}
	rc, err := best.Open()
	if err != nil {
		return nil, ""
	}
	data, err := io.ReadAll(io.LimitReader(rc, 8<<20))
	rc.Close()
	if err != nil || len(data) == 0 {
		return nil, ""
	}
	ext := ".png"
	if bytes.HasPrefix(data, []byte("\xff\xd8\xff")) {
		ext = ".jpg"
	}
	return data, ext
}

func iconCandidates(dict map[string]any) []string {
	seen := map[string]bool{}
	var result []string
	var walk func(any)
	walk = func(value any) {
		switch v := value.(type) {
		case string:
			name := strings.TrimSpace(path.Base(v))
			if name != "" && !seen[name] {
				seen[name] = true
				result = append(result, name)
			}
		case []any:
			for _, item := range v {
				walk(item)
			}
		case map[string]any:
			for key, item := range v {
				if key == "CFBundleIconFiles" || key == "CFIconFiles" || key == "CFPrimaryIcon" || key == "CFBundleIcons" {
					walk(item)
				}
			}
		}
	}
	walk(dict)
	return result
}
