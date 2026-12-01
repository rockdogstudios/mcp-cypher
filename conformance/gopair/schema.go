package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// This conformance peer reads the public v1 schema. It supports exactly the assertions
// used in its definitions; a new assertion requires an explicit implementation.
type rule struct {
	Kind                 string          `json:"type"`
	Constant             any             `json:"const"`
	Reference            string          `json:"$ref"`
	Properties           map[string]rule `json:"properties"`
	Required             []string        `json:"required"`
	Additional           *bool           `json:"additionalProperties"`
	Pattern              string          `json:"pattern"`
	Format               string          `json:"format"`
	MinLength, MaxLength int
	Enum                 []string
	Minimum              *int
}

var defs map[string]rule

func loadSchema(path string) error {
	data, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	var doc struct {
		Defs json.RawMessage `json:"$defs"`
	}
	if e = json.Unmarshal(data, &doc); e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(doc.Defs))
	d.DisallowUnknownFields()
	return d.Decode(&defs)
}
func (r rule) accepts(v any) bool {
	if r.Reference != "" {
		entry, ok := defs[strings.TrimPrefix(r.Reference, "#/$defs/")]
		return ok && entry.accepts(v)
	}
	if r.Constant != nil {
		return reflect.DeepEqual(r.Constant, v)
	}
	if r.Enum != nil {
		s, ok := v.(string)
		return ok && slices.Contains(r.Enum, s)
	}
	switch r.Kind {
	case "object":
		m, ok := v.(obj)
		if !ok {
			return false
		}
		for _, name := range r.Required {
			if _, ok := m[name]; !ok {
				return false
			}
		}
		for name, x := range m {
			sub, ok := r.Properties[name]
			if !ok {
				if r.Additional != nil && !*r.Additional {
					return false
				}
				continue
			}
			if !sub.accepts(x) {
				return false
			}
		}
		return true
	case "integer":
		n, ok := v.(float64)
		return ok && math.Trunc(n) == n && (r.Minimum == nil || n >= float64(*r.Minimum))
	case "string":
		s, ok := v.(string)
		if !ok {
			return false
		}
		n := utf8.RuneCountInString(s)
		if n < r.MinLength || (r.MaxLength != 0 && n > r.MaxLength) {
			return false
		}
		if r.Pattern != "" {
			match, e := regexp.MatchString(r.Pattern, s)
			if e != nil || !match {
				return false
			}
		}
		if r.Format == "uri" {
			u, e := url.Parse(s)
			return e == nil && u.IsAbs()
		}
		return r.Format == ""
	}
	return false
}
func strictObject(raw []byte) (obj, error) {
	if !utf8.Valid(raw) {
		return nil, errors.New("invalid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if e := scanValue(dec, 0); e != nil {
		return nil, e
	}
	if _, e := dec.Token(); e != io.EOF {
		return nil, denied
	}
	var m obj
	if e := json.Unmarshal(raw, &m); e != nil || m == nil {
		return nil, denied
	}
	return m, nil
}
func scanValue(d *json.Decoder, depth int) error {
	if depth > 32 {
		return denied
	}
	t, e := d.Token()
	if e != nil {
		return e
	}
	switch t {
	case json.Delim('{'):
		keys := map[string]bool{}
		for d.More() {
			key, e := d.Token()
			if e != nil {
				return e
			}
			name, ok := key.(string)
			if !ok || keys[name] {
				return denied
			}
			keys[name] = true
			if e := scanValue(d, depth+1); e != nil {
				return e
			}
		}
		end, e := d.Token()
		if e != nil || end != json.Delim('}') {
			return denied
		}
	case json.Delim('['):
		for d.More() {
			if e := scanValue(d, depth+1); e != nil {
				return e
			}
		}
		end, e := d.Token()
		if e != nil || end != json.Delim(']') {
			return denied
		}
	}
	return nil
}
