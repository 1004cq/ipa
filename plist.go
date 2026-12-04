package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	maxPlistObjects = 100000
	maxPlistItems   = 100000
	maxPlistDepth   = 128
)

func parsePlist(data []byte) (any, error) {
	data = bytes.TrimSpace(data)
	if bytes.HasPrefix(data, []byte("bplist00")) {
		return parseBinaryPlist(data)
	}
	return parseXMLPlist(data)
}
func parseXMLPlist(data []byte) (any, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		if start, ok := tok.(xml.StartElement); ok && start.Name.Local != "plist" {
			return parseXMLElement(dec, start, 0)
		}
	}
}
func parseXMLElement(dec *xml.Decoder, start xml.StartElement, depth int) (any, error) {
	if depth > maxPlistDepth {
		return nil, errors.New("plist nesting too deep")
	}
	switch start.Name.Local {
	case "dict":
		result := map[string]any{}
		var key string
		items := 0
		for {
			tok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			switch t := tok.(type) {
			case xml.StartElement:
				items++
				if items > maxPlistItems {
					return nil, errors.New("plist dictionary too large")
				}
				if t.Name.Local == "key" {
					var value string
					if err := dec.DecodeElement(&value, &t); err != nil {
						return nil, err
					}
					key = value
				} else {
					value, err := parseXMLElement(dec, t, depth+1)
					if err != nil {
						return nil, err
					}
					if key != "" {
						result[key] = value
						key = ""
					}
				}
			case xml.EndElement:
				if t.Name == start.Name {
					return result, nil
				}
			}
		}
	case "array":
		result := make([]any, 0)
		items := 0
		for {
			tok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			switch t := tok.(type) {
			case xml.StartElement:
				items++
				if items > maxPlistItems {
					return nil, errors.New("plist array too large")
				}
				value, err := parseXMLElement(dec, t, depth+1)
				if err != nil {
					return nil, err
				}
				result = append(result, value)
			case xml.EndElement:
				if t.Name == start.Name {
					return result, nil
				}
			}
		}
	case "string", "key", "date", "real", "integer", "data":
		var text string
		if err := dec.DecodeElement(&text, &start); err != nil {
			return nil, err
		}
		text = strings.TrimSpace(text)
		switch start.Name.Local {
		case "integer":
			return strconv.ParseInt(text, 10, 64)
		case "real":
			return strconv.ParseFloat(text, 64)
		case "data":
			return base64.StdEncoding.DecodeString(text)
		default:
			return text, nil
		}
	case "true":
		if err := consumeElement(dec, start); err != nil {
			return nil, err
		}
		return true, nil
	case "false":
		if err := consumeElement(dec, start); err != nil {
			return nil, err
		}
		return false, nil
	default:
		return nil, fmt.Errorf("unsupported plist element %q", start.Name.Local)
	}
}
func consumeElement(dec *xml.Decoder, start xml.StartElement) error {
	for {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		if end, ok := tok.(xml.EndElement); ok && end.Name == start.Name {
			return nil
		}
	}
}

func parseBinaryPlist(data []byte) (any, error) {
	if len(data) < 40 || string(data[:8]) != "bplist00" {
		return nil, errors.New("invalid binary plist")
	}
	trailer := data[len(data)-32:]
	offsetSize, refSize := int(trailer[6]), int(trailer[7])
	if offsetSize < 1 || offsetSize > 8 || refSize < 1 || refSize > 8 {
		return nil, errors.New("invalid binary plist sizes")
	}
	numObjects, top, offsetTable := binary.BigEndian.Uint64(trailer[8:16]), binary.BigEndian.Uint64(trailer[16:24]), binary.BigEndian.Uint64(trailer[24:32])
	if numObjects == 0 || numObjects > maxPlistObjects || top >= numObjects || offsetTable >= uint64(len(data)) {
		return nil, errors.New("invalid binary plist trailer")
	}
	if numObjects > (uint64(len(data))-offsetTable)/uint64(offsetSize) {
		return nil, errors.New("invalid binary plist offset table")
	}
	offsets := make([]uint64, int(numObjects))
	for i := uint64(0); i < numObjects; i++ {
		off, ok := readSizedInt(data[offsetTable+i*uint64(offsetSize):], offsetSize)
		if !ok || off >= uint64(len(data)) {
			return nil, errors.New("invalid offset table")
		}
		offsets[i] = off
	}
	p := &binaryPlist{data: data, offsets: offsets, refSize: refSize, visiting: map[uint64]bool{}}
	return p.object(top, 0)
}

type binaryPlist struct {
	data     []byte
	offsets  []uint64
	refSize  int
	visiting map[uint64]bool
}

func (p *binaryPlist) object(index uint64, depth int) (any, error) {
	if depth > maxPlistDepth || index >= uint64(len(p.offsets)) || p.visiting[index] {
		return nil, errors.New("invalid or cyclic plist object")
	}
	p.visiting[index] = true
	defer delete(p.visiting, index)
	off := p.offsets[index]
	marker := p.data[off]
	kind, info := marker>>4, marker&0x0f
	count, next, err := p.count(info, off+1)
	if err != nil {
		return nil, err
	}
	if next > uint64(len(p.data)) {
		return nil, errors.New("invalid plist object bounds")
	}
	switch kind {
	case 0x0:
		switch info {
		case 0x8:
			return false, nil
		case 0x9:
			return true, nil
		case 0x0:
			return nil, nil
		}
	case 0x1:
		if count > 8 || !within(next, count, uint64(len(p.data))) {
			return nil, errors.New("invalid integer")
		}
		v, _ := readSizedInt(p.data[next:], int(count))
		return int64(v), nil
	case 0x2:
		if (count != 4 && count != 8) || !within(next, count, uint64(len(p.data))) {
			return nil, errors.New("invalid real")
		}
		if count == 4 {
			return float64(math.Float32frombits(binary.BigEndian.Uint32(p.data[next : next+4]))), nil
		}
		return math.Float64frombits(binary.BigEndian.Uint64(p.data[next : next+8])), nil
	case 0x4:
		if !within(next, count, uint64(len(p.data))) {
			return nil, errors.New("invalid data")
		}
		return append([]byte(nil), p.data[next:next+count]...), nil
	case 0x5, 0x6:
		width := uint64(1)
		if kind == 0x6 {
			width = 2
		}
		if count > maxPlistItems || count > uint64(len(p.data))/width || !within(next, count*width, uint64(len(p.data))) {
			return nil, errors.New("invalid string")
		}
		if kind == 0x5 {
			return string(p.data[next : next+count]), nil
		}
		runes := make([]uint16, int(count))
		for i := range runes {
			runes[i] = binary.BigEndian.Uint16(p.data[next+uint64(i)*2:])
		}
		return string(utf16.Decode(runes)), nil
	case 0x8:
		if count == 0 || count > 8 || !within(next, count, uint64(len(p.data))) {
			return nil, errors.New("invalid uid")
		}
		return int64(readSizedIntMust(p.data[next : next+count])), nil
	case 0xa, 0xc:
		if count > maxPlistItems || count > (uint64(len(p.data))-next)/uint64(p.refSize) {
			return nil, errors.New("invalid array")
		}
		result := make([]any, 0, int(count))
		for i := uint64(0); i < count; i++ {
			ref, ok := p.ref(next + i*uint64(p.refSize))
			if !ok {
				return nil, errors.New("invalid array ref")
			}
			value, err := p.object(ref, depth+1)
			if err != nil {
				return nil, err
			}
			result = append(result, value)
		}
		return result, nil
	case 0xd:
		if count > maxPlistItems || count > (uint64(len(p.data))-next)/uint64(p.refSize) {
			return nil, errors.New("invalid dictionary")
		}
		refs := next + count*uint64(p.refSize)
		if !within(refs, count*uint64(p.refSize), uint64(len(p.data))) {
			return nil, errors.New("invalid dictionary refs")
		}
		result := map[string]any{}
		for i := uint64(0); i < count; i++ {
			k, ok1 := p.ref(next + i*uint64(p.refSize))
			v, ok2 := p.ref(refs + i*uint64(p.refSize))
			if !ok1 || !ok2 {
				return nil, errors.New("invalid dict ref")
			}
			key, err := p.object(k, depth+1)
			if err != nil {
				return nil, err
			}
			value, err := p.object(v, depth+1)
			if err != nil {
				return nil, err
			}
			if s, ok := key.(string); ok {
				result[s] = value
			}
		}
		return result, nil
	}
	return nil, fmt.Errorf("unsupported binary plist type 0x%x", kind)
}
func (p *binaryPlist) count(info byte, pos uint64) (uint64, uint64, error) {
	if info != 0xf {
		return uint64(info), pos, nil
	}
	if pos >= uint64(len(p.data)) {
		return 0, 0, errors.New("invalid extended count")
	}
	marker := p.data[pos]
	if marker>>4 != 0x1 {
		return 0, 0, errors.New("invalid extended count")
	}
	power := marker & 0xf
	if power > 3 {
		return 0, 0, errors.New("extended count too large")
	}
	size := 1 << power
	v, ok := readSizedInt(p.data[pos+1:], size)
	if !ok || v > maxPlistItems {
		return 0, 0, errors.New("extended count too large")
	}
	return v, pos + 1 + uint64(size), nil
}
func (p *binaryPlist) ref(pos uint64) (uint64, bool) {
	if !within(pos, uint64(p.refSize), uint64(len(p.data))) {
		return 0, false
	}
	return readSizedIntMust(p.data[pos : pos+uint64(p.refSize)]), true
}
func within(start, size, length uint64) bool { return start <= length && size <= length-start }
func readSizedInt(data []byte, size int) (uint64, bool) {
	if size < 1 || size > 8 || len(data) < size {
		return 0, false
	}
	var v uint64
	for _, b := range data[:size] {
		v = v<<8 | uint64(b)
	}
	return v, true
}
func readSizedIntMust(data []byte) uint64 { v, _ := readSizedInt(data, len(data)); return v }
func plistString(value any) string {
	if s, ok := value.(string); ok {
		return s
	}
	return ""
}
func plistDict(data []byte) (map[string]any, error) {
	value, err := parsePlist(data)
	if err != nil {
		return nil, err
	}
	dict, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("plist root is not a dictionary")
	}
	return dict, nil
}
