package store

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
)

// PreserveUnknownJSON carries over JSON fields this build does not know about.
//
// prev is the document as last persisted (possibly written by a newer build), next is
// what this build is about to write after marshalling typ. Any object key in prev that
// does not map to a field of typ is copied into next, recursively:
//   - struct fields are matched by their json name (case-insensitive, like encoding/json);
//   - map values are matched by key;
//   - slice elements that are objects are matched by their "id" (plus "kind" when present).
//
// Keys that typ does know are never copied back, so deleting a known item or clearing an
// omitempty field still works. Elements or map entries missing from next are not revived.
// When nothing needs to be carried over, next is returned unchanged.
func PreserveUnknownJSON(prev, next []byte, typ reflect.Type) ([]byte, error) {
	if len(bytes.TrimSpace(prev)) == 0 || len(bytes.TrimSpace(next)) == 0 {
		return next, nil
	}
	merged, changed, err := mergeUnknown(json.RawMessage(prev), json.RawMessage(next), typ)
	if err != nil || !changed {
		return next, err
	}
	return merged, nil
}

var rawMessageType = reflect.TypeOf(json.RawMessage(nil))

func mergeUnknown(prev, next json.RawMessage, typ reflect.Type) (json.RawMessage, bool, error) {
	for typ != nil && typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ == nil || typ == rawMessageType {
		return next, false, nil
	}
	switch typ.Kind() {
	case reflect.Struct:
		return mergeStruct(prev, next, typ)
	case reflect.Map:
		return mergeMap(prev, next, typ.Elem())
	case reflect.Slice, reflect.Array:
		if typ.Elem().Kind() == reflect.Uint8 {
			return next, false, nil // []byte is a base64 string
		}
		return mergeSlice(prev, next, typ.Elem())
	default:
		return next, false, nil
	}
}

func isJSONObject(b json.RawMessage) bool {
	b = bytes.TrimSpace(b)
	return len(b) > 0 && b[0] == '{'
}

func isJSONArray(b json.RawMessage) bool {
	b = bytes.TrimSpace(b)
	return len(b) > 0 && b[0] == '['
}

func mergeStruct(prev, next json.RawMessage, typ reflect.Type) (json.RawMessage, bool, error) {
	if !isJSONObject(prev) || !isJSONObject(next) {
		return next, false, nil
	}
	var po, no map[string]json.RawMessage
	if err := json.Unmarshal(prev, &po); err != nil {
		return nil, false, err
	}
	if err := json.Unmarshal(next, &no); err != nil {
		return nil, false, err
	}
	fields := jsonFields(typ)
	changed := false
	for k, pv := range po {
		ft, known := lookupField(fields, k)
		if !known {
			if _, exists := no[k]; !exists {
				no[k] = pv
				changed = true
			}
			continue
		}
		nv, exists := no[k]
		if !exists {
			continue
		}
		mv, c, err := mergeUnknown(pv, nv, ft)
		if err != nil {
			return nil, false, err
		}
		if c {
			no[k] = mv
			changed = true
		}
	}
	if !changed {
		return next, false, nil
	}
	out, err := json.Marshal(no)
	return out, true, err
}

func mergeMap(prev, next json.RawMessage, elem reflect.Type) (json.RawMessage, bool, error) {
	if !isJSONObject(prev) || !isJSONObject(next) {
		return next, false, nil
	}
	var po, no map[string]json.RawMessage
	if err := json.Unmarshal(prev, &po); err != nil {
		return nil, false, err
	}
	if err := json.Unmarshal(next, &no); err != nil {
		return nil, false, err
	}
	changed := false
	for k, nv := range no {
		pv, ok := po[k]
		if !ok {
			continue
		}
		mv, c, err := mergeUnknown(pv, nv, elem)
		if err != nil {
			return nil, false, err
		}
		if c {
			no[k] = mv
			changed = true
		}
	}
	if !changed {
		return next, false, nil
	}
	out, err := json.Marshal(no)
	return out, true, err
}

// elementIdentity returns "kind\x00id" for objects with a string id, or "" if there is none.
func elementIdentity(b json.RawMessage) string {
	if !isJSONObject(b) {
		return ""
	}
	var probe struct {
		ID   *string `json:"id"`
		Kind string  `json:"kind"`
	}
	if err := json.Unmarshal(b, &probe); err != nil || probe.ID == nil || *probe.ID == "" {
		return ""
	}
	return probe.Kind + "\x00" + *probe.ID
}

func mergeSlice(prev, next json.RawMessage, elem reflect.Type) (json.RawMessage, bool, error) {
	if !isJSONArray(prev) || !isJSONArray(next) {
		return next, false, nil
	}
	var pa, na []json.RawMessage
	if err := json.Unmarshal(prev, &pa); err != nil {
		return nil, false, err
	}
	if err := json.Unmarshal(next, &na); err != nil {
		return nil, false, err
	}
	byID := make(map[string]json.RawMessage, len(pa))
	for _, pv := range pa {
		if id := elementIdentity(pv); id != "" {
			if _, dup := byID[id]; !dup {
				byID[id] = pv
			}
		}
	}
	if len(byID) == 0 {
		return next, false, nil
	}
	changed := false
	for i, nv := range na {
		id := elementIdentity(nv)
		if id == "" {
			continue
		}
		pv, ok := byID[id]
		if !ok {
			continue
		}
		mv, c, err := mergeUnknown(pv, nv, elem)
		if err != nil {
			return nil, false, err
		}
		if c {
			na[i] = mv
			changed = true
		}
	}
	if !changed {
		return next, false, nil
	}
	out, err := json.Marshal(na)
	return out, true, err
}

// jsonFields maps each json field name of a struct type to the field's type,
// flattening embedded structs the way encoding/json does.
func jsonFields(typ reflect.Type) map[string]reflect.Type {
	out := make(map[string]reflect.Type)
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if f.Anonymous && name == "" {
			ft := f.Type
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				for k, v := range jsonFields(ft) {
					if _, exists := out[k]; !exists {
						out[k] = v
					}
				}
				continue
			}
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		out[name] = f.Type
	}
	return out
}

func lookupField(fields map[string]reflect.Type, key string) (reflect.Type, bool) {
	if t, ok := fields[key]; ok {
		return t, true
	}
	for name, t := range fields {
		if strings.EqualFold(name, key) {
			return t, true
		}
	}
	return nil, false
}
