package services

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
)

const (
	MaxStructuredConfigBytes = 512 * 1024 // 512 KB guard for visual parsing
	maxConfigNestingDepth    = 16
)

type ConfigNode struct {
	Path      []string     `json:"path"`
	Key       string       `json:"key"`
	ValueType string       `json:"valueType"` // "string" | "number" | "bool" | "null" | "object" | "array"
	Value     string       `json:"value"`
	Comment   string       `json:"comment,omitempty"`
	Children  []ConfigNode `json:"children,omitempty"`
}

type ConfigPatch struct {
	Op        string   `json:"op"`                  // "set" | "add" | "delete"
	Path      []string `json:"path"`                // path segments
	ValueType string   `json:"valueType,omitempty"` // "string" | "number" | "bool" | "null" | "object" | "array"
	Value     string   `json:"value,omitempty"`
}

type ConfigDoc struct {
	Path           string `json:"path"`
	Name           string `json:"name"`
	Format         string `json:"format"` // "json" | "yaml" | "ini" | "env" | "raw"
	Supported      bool   `json:"supported"`
	FallbackReason string `json:"fallbackReason,omitempty"`
	// FallbackReasonInfo carries the coded error behind FallbackReason when the fallback came from a parse error.
	FallbackReasonInfo *apperr.Payload `json:"fallbackReasonInfo,omitempty"`
	Raw                string          `json:"raw"`
	Hash               string          `json:"hash"`
	Nodes              []ConfigNode    `json:"nodes"`
}

func HashText(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// DetectAndParseConfig inspects filePath & raw content, verifies whether it is a valid
// supported structured configuration (JSON / YAML / INI / .env / .properties), and parses
// it into a unified ConfigNode tree. Unsupported or invalid files gracefully fall back to raw mode.
func DetectAndParseConfig(filePath, raw string) ConfigDoc {
	base := path.Base(filePath)
	doc := ConfigDoc{
		Path:   filePath,
		Name:   base,
		Format: "raw",
		Raw:    raw,
		Hash:   HashText(raw),
		Nodes:  []ConfigNode{},
	}

	if len(raw) > MaxStructuredConfigBytes {
		doc.FallbackReason = i18n.T("services.configdoc.too_large")
		return doc
	}

	candidate := detectFormatCandidate(base, raw)
	switch candidate {
	case "json":
		doc.Format = "json"
		nodes, err := parseJSONConfig(raw)
		if err != nil {
			err = apperr.Wrap(err, "services.json_invalid", "JSON parse failed; switched to source mode")
			doc.FallbackReason, doc.FallbackReasonInfo = err.Error(), apperr.ToPayload(err)
			return doc
		}
		doc.Supported = true
		doc.Nodes = nodes
		return doc

	case "yaml":
		doc.Format = "yaml"
		nodes, err := parseYAMLConfig(raw)
		if err != nil {
			doc.FallbackReason, doc.FallbackReasonInfo = err.Error(), apperr.ToPayload(err)
			return doc
		}
		doc.Supported = true
		doc.Nodes = nodes
		return doc

	case "ini":
		doc.Format = "ini"
		nodes, err := parseINIConfig(raw)
		if err != nil {
			doc.FallbackReason, doc.FallbackReasonInfo = err.Error(), apperr.ToPayload(err)
			return doc
		}
		doc.Supported = true
		doc.Nodes = nodes
		return doc

	case "env":
		doc.Format = "env"
		nodes, err := parseEnvConfig(raw)
		if err != nil {
			doc.FallbackReason, doc.FallbackReasonInfo = err.Error(), apperr.ToPayload(err)
			return doc
		}
		doc.Supported = true
		doc.Nodes = nodes
		return doc

	default:
		doc.FallbackReason = i18n.T("services.configdoc.unsupported")
		return doc
	}
}

func detectFormatCandidate(baseName, raw string) string {
	lower := strings.ToLower(strings.TrimSpace(baseName))
	ext := strings.ToLower(path.Ext(lower))

	switch ext {
	case ".json":
		return "json"
	case ".yaml", ".yml":
		return "yaml"
	case ".ini", ".cnf", ".cfg":
		return "ini"
	case ".properties":
		return "env"
	}

	if lower == ".env" || strings.HasPrefix(lower, ".env.") || strings.HasSuffix(lower, ".env") {
		return "env"
	}

	// For generic .conf files, check if it looks like INI (avoid Nginx brace blocks)
	if ext == ".conf" {
		if !looksLikeBraceConfig(raw) && looksLikeINI(raw) {
			return "ini"
		}
		return "raw"
	}

	// Content sniff for extensionless files that are strict JSON objects/arrays
	trim := strings.TrimSpace(raw)
	if (strings.HasPrefix(trim, "{") && strings.HasSuffix(trim, "}")) ||
		(strings.HasPrefix(trim, "[") && strings.HasSuffix(trim, "]")) {
		if json.Valid([]byte(trim)) {
			return "json"
		}
	}
	return "raw"
}

func looksLikeBraceConfig(raw string) bool {
	braceLines := 0
	for _, line := range strings.Split(raw, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if strings.HasSuffix(t, "{") || t == "}" {
			braceLines++
		}
	}
	return braceLines >= 2
}

func looksLikeINI(raw string) bool {
	kvCount := 0
	sectionCount := 0
	for _, line := range strings.Split(raw, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, ";") {
			continue
		}
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") && len(t) > 2 {
			sectionCount++
			continue
		}
		if idx := strings.IndexByte(t, '='); idx > 0 {
			k := strings.TrimSpace(t[:idx])
			if k != "" && !strings.ContainsAny(k, " \t;{}()") {
				kvCount++
			}
		}
	}
	return kvCount >= 1 && (sectionCount >= 1 || kvCount >= 2)
}

// ApplyConfigPatches applies structured patches losslessly to origRaw and returns the updated text.
func ApplyConfigPatches(filePath, origRaw, format string, patches []ConfigPatch) (string, error) {
	if len(patches) == 0 {
		return origRaw, nil
	}
	switch format {
	case "json":
		return applyJSONPatches(origRaw, patches)
	case "yaml":
		return applyYAMLPatches(origRaw, patches)
	case "ini":
		return applyINIPatches(origRaw, patches)
	case "env":
		return applyEnvPatches(origRaw, patches)
	default:
		return "", apperr.New("services.format_not_patchable", "format {format} does not support structured edits", "format", strconv.Quote(format))
	}
}

// ==================== ORDERED JSON ====================

type jsonValue struct {
	kind     string // "object" | "array" | "string" | "number" | "bool" | "null"
	strVal   string
	numVal   string
	boolVal  bool
	objKeys  []string
	objMap   map[string]*jsonValue
	arrItems []*jsonValue
}

func parseOrderedJSON(raw string) (*jsonValue, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	val, err := decodeJSONValue(dec, 0)
	if err != nil {
		return nil, err
	}
	// Ensure no trailing garbage
	if tok, err := dec.Token(); err != io.EOF {
		return nil, apperr.New("services.json_trailing_content", "unexpected trailing content: {token}", "token", fmt.Sprint(tok))
	}
	return val, nil
}

func decodeJSONValue(dec *json.Decoder, depth int) (*jsonValue, error) {
	if depth > maxConfigNestingDepth {
		return nil, apperr.New("services.json_too_deep", "JSON nesting is too deep")
	}
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	return decodeJSONFromToken(dec, tok, depth)
}

func decodeJSONFromToken(dec *json.Decoder, tok json.Token, depth int) (*jsonValue, error) {
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			obj := &jsonValue{kind: "object", objMap: make(map[string]*jsonValue)}
			for dec.More() {
				kTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				k, ok := kTok.(string)
				if !ok {
					return nil, apperr.New("services.json_key_not_string", "JSON object keys must be strings")
				}
				v, err := decodeJSONValue(dec, depth+1)
				if err != nil {
					return nil, err
				}
				if _, exists := obj.objMap[k]; !exists {
					obj.objKeys = append(obj.objKeys, k)
				}
				obj.objMap[k] = v
			}
			// Consume '}'
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return obj, nil

		case '[':
			arr := &jsonValue{kind: "array"}
			for dec.More() {
				v, err := decodeJSONValue(dec, depth+1)
				if err != nil {
					return nil, err
				}
				arr.arrItems = append(arr.arrItems, v)
			}
			// Consume ']'
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return arr, nil
		}
		return nil, apperr.New("services.json_invalid_delim", "invalid delimiter {delim}", "delim", t.String())
	case string:
		return &jsonValue{kind: "string", strVal: t}, nil
	case json.Number:
		return &jsonValue{kind: "number", numVal: t.String()}, nil
	case bool:
		return &jsonValue{kind: "bool", boolVal: t}, nil
	case nil:
		return &jsonValue{kind: "null"}, nil
	default:
		return nil, apperr.New("services.json_unknown_token", "unknown JSON token type {type}", "type", fmt.Sprintf("%T", tok))
	}
}

func parseJSONConfig(raw string) ([]ConfigNode, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, apperr.New("services.json_empty", "the file is empty")
	}
	root, err := parseOrderedJSON(raw)
	if err != nil {
		return nil, err
	}
	if root.kind != "object" && root.kind != "array" {
		return nil, apperr.New("services.json_root_not_container", "the root node is not a JSON object or array")
	}
	return jsonValueToNodes(root, nil), nil
}

func jsonValueToNodes(v *jsonValue, parentPath []string) []ConfigNode {
	if v.kind == "object" {
		nodes := make([]ConfigNode, 0, len(v.objKeys))
		for _, k := range v.objKeys {
			child := v.objMap[k]
			p := appendPath(parentPath, k)
			nodes = append(nodes, buildJSONConfigNode(k, p, child))
		}
		return nodes
	}
	if v.kind == "array" {
		nodes := make([]ConfigNode, 0, len(v.arrItems))
		for i, item := range v.arrItems {
			idx := strconv.Itoa(i)
			p := appendPath(parentPath, idx)
			nodes = append(nodes, buildJSONConfigNode("["+idx+"]", p, item))
		}
		return nodes
	}
	return []ConfigNode{}
}

func buildJSONConfigNode(key string, p []string, v *jsonValue) ConfigNode {
	node := ConfigNode{
		Path:      p,
		Key:       key,
		ValueType: v.kind,
	}
	switch v.kind {
	case "string":
		node.Value = v.strVal
	case "number":
		node.Value = v.numVal
	case "bool":
		if v.boolVal {
			node.Value = "true"
		} else {
			node.Value = "false"
		}
	case "null":
		node.Value = ""
	case "object", "array":
		node.Children = jsonValueToNodes(v, p)
	}
	return node
}

func detectIndent(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		if len(line) == 0 {
			continue
		}
		if line[0] == '\t' {
			return "\t"
		}
		if line[0] == ' ' {
			spaces := 0
			for spaces < len(line) && line[spaces] == ' ' {
				spaces++
			}
			if spaces >= 4 {
				return "    "
			}
			if spaces >= 2 {
				return "  "
			}
		}
	}
	return "  "
}

func applyJSONPatches(origRaw string, patches []ConfigPatch) (string, error) {
	root, err := parseOrderedJSON(origRaw)
	if err != nil {
		return "", apperr.Wrap(err, "services.json_parse_original_failed", "failed to parse the original JSON")
	}
	for _, patch := range patches {
		if err := applyJSONPatch(root, patch); err != nil {
			return "", err
		}
	}
	indent := detectIndent(origRaw)
	var buf bytes.Buffer
	writeOrderedJSON(&buf, root, indent, 0)
	if strings.HasSuffix(origRaw, "\n") {
		buf.WriteByte('\n')
	}
	return buf.String(), nil
}

var rfc8259NumberRe = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?$`)

func makeJSONValue(vtype, val string) (*jsonValue, error) {
	switch vtype {
	case "string", "":
		return &jsonValue{kind: "string", strVal: val}, nil
	case "number":
		t := strings.TrimSpace(val)
		if !rfc8259NumberRe.MatchString(t) {
			return nil, apperr.New("services.json_invalid_number", "invalid JSON number {value}", "value", strconv.Quote(val))
		}
		return &jsonValue{kind: "number", numVal: t}, nil
	case "bool":
		b, err := strconv.ParseBool(strings.TrimSpace(strings.ToLower(val)))
		if err != nil {
			return nil, apperr.New("services.invalid_bool", "invalid boolean {value}", "value", strconv.Quote(val))
		}
		return &jsonValue{kind: "bool", boolVal: b}, nil
	case "null":
		return &jsonValue{kind: "null"}, nil
	case "object":
		if strings.TrimSpace(val) == "" {
			return &jsonValue{kind: "object", objMap: make(map[string]*jsonValue)}, nil
		}
		v, err := parseOrderedJSON(val)
		if err != nil || v.kind != "object" {
			return nil, apperr.New("services.json_invalid_object", "invalid JSON object value")
		}
		return v, nil
	case "array":
		if strings.TrimSpace(val) == "" {
			return &jsonValue{kind: "array"}, nil
		}
		v, err := parseOrderedJSON(val)
		if err != nil || v.kind != "array" {
			return nil, apperr.New("services.json_invalid_array", "invalid JSON array value")
		}
		return v, nil
	default:
		return nil, apperr.New("services.unsupported_value_type", "unsupported value type {type}", "type", strconv.Quote(vtype))
	}
}

func applyJSONPatch(root *jsonValue, patch ConfigPatch) error {
	if len(patch.Path) == 0 {
		return apperr.New("services.patch_path_required", "patch path is required")
	}
	cur := root
	for i := 0; i < len(patch.Path)-1; i++ {
		seg := patch.Path[i]
		switch cur.kind {
		case "object":
			next, ok := cur.objMap[seg]
			if !ok {
				return apperr.New("services.json_path_not_found", "path segment {seg} not found", "seg", strconv.Quote(seg))
			}
			cur = next
		case "array":
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(cur.arrItems) {
				return apperr.New("services.json_index_out_of_range", "array index out of range: {index}", "index", seg)
			}
			cur = cur.arrItems[idx]
		default:
			return apperr.New("services.json_path_not_container", "path segment {seg} is not a container", "seg", strconv.Quote(seg))
		}
	}

	last := patch.Path[len(patch.Path)-1]
	switch patch.Op {
	case "set", "add":
		newVal, err := makeJSONValue(patch.ValueType, patch.Value)
		if err != nil {
			return err
		}
		if cur.kind == "object" {
			if _, exists := cur.objMap[last]; !exists {
				cur.objKeys = append(cur.objKeys, last)
			}
			cur.objMap[last] = newVal
			return nil
		}
		if cur.kind == "array" {
			if patch.Op == "add" && (last == "-" || last == strconv.Itoa(len(cur.arrItems))) {
				cur.arrItems = append(cur.arrItems, newVal)
				return nil
			}
			idx, err := strconv.Atoi(last)
			if err != nil || idx < 0 || idx >= len(cur.arrItems) {
				return apperr.New("services.json_index_out_of_range", "array index out of range: {index}", "index", last)
			}
			cur.arrItems[idx] = newVal
			return nil
		}
		return apperr.New("services.json_parent_not_container", "the target parent is not an object or array")

	case "delete":
		if cur.kind == "object" {
			delete(cur.objMap, last)
			filtered := cur.objKeys[:0]
			for _, k := range cur.objKeys {
				if k != last {
					filtered = append(filtered, k)
				}
			}
			cur.objKeys = filtered
			return nil
		}
		if cur.kind == "array" {
			idx, err := strconv.Atoi(last)
			if err != nil || idx < 0 || idx >= len(cur.arrItems) {
				return apperr.New("services.json_index_out_of_range", "array index out of range: {index}", "index", last)
			}
			cur.arrItems = append(cur.arrItems[:idx], cur.arrItems[idx+1:]...)
			return nil
		}
		return apperr.New("services.json_parent_not_container", "the target parent is not an object or array")
	default:
		return apperr.New("services.unsupported_patch_op", "unsupported operation {op}", "op", strconv.Quote(patch.Op))
	}
}

func writeOrderedJSON(buf *bytes.Buffer, v *jsonValue, indent string, depth int) {
	switch v.kind {
	case "string":
		b, _ := json.Marshal(v.strVal)
		buf.Write(b)
	case "number":
		buf.WriteString(v.numVal)
	case "bool":
		if v.boolVal {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case "null":
		buf.WriteString("null")
	case "object":
		if len(v.objKeys) == 0 {
			buf.WriteString("{}")
			return
		}
		buf.WriteString("{\n")
		for i, k := range v.objKeys {
			buf.WriteString(strings.Repeat(indent, depth+1))
			kb, _ := json.Marshal(k)
			buf.Write(kb)
			buf.WriteString(": ")
			writeOrderedJSON(buf, v.objMap[k], indent, depth+1)
			if i < len(v.objKeys)-1 {
				buf.WriteByte(',')
			}
			buf.WriteByte('\n')
		}
		buf.WriteString(strings.Repeat(indent, depth))
		buf.WriteByte('}')
	case "array":
		if len(v.arrItems) == 0 {
			buf.WriteString("[]")
			return
		}
		buf.WriteString("[\n")
		for i, item := range v.arrItems {
			buf.WriteString(strings.Repeat(indent, depth+1))
			writeOrderedJSON(buf, item, indent, depth+1)
			if i < len(v.arrItems)-1 {
				buf.WriteByte(',')
			}
			buf.WriteByte('\n')
		}
		buf.WriteString(strings.Repeat(indent, depth))
		buf.WriteByte(']')
	}
}

// ==================== LOSSLESS YAML (yaml.Node AST) ====================

func countYAMLDocuments(raw string) int {
	dec := yaml.NewDecoder(strings.NewReader(raw))
	count := 0
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return -1
		}
		if doc.Kind != 0 {
			count++
		}
	}
	return count
}

func parseYAMLConfig(raw string) ([]ConfigNode, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, apperr.New("services.yaml_empty", "the YAML file is empty; switched to source mode")
	}
	if docCount := countYAMLDocuments(raw); docCount > 1 {
		return nil, apperr.New("services.yaml_multi_doc", "multi-document YAML (---) found; switched to source mode to keep the formatting intact")
	}
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(raw), &root); err != nil {
		return nil, apperr.Wrap(err, "services.yaml_invalid", "YAML parse failed; switched to source mode")
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 {
		return nil, apperr.New("services.yaml_root_empty", "the YAML root node is empty; switched to source mode")
	}
	top := root.Content[0]
	if top.Kind != yaml.MappingNode && top.Kind != yaml.SequenceNode {
		return nil, apperr.New("services.yaml_root_not_container", "the YAML root is not a mapping or list; switched to source mode")
	}
	if yamlContainsAlias(top, 0) {
		return nil, apperr.New("services.yaml_alias", "YAML aliases (*alias) found; switched to source mode to keep references intact")
	}
	nodes, err := yamlNodeToConfigNodes(top, nil, 0)
	if err != nil {
		return nil, err
	}
	return nodes, nil
}

func yamlContainsAlias(n *yaml.Node, depth int) bool {
	if n == nil || depth > maxConfigNestingDepth {
		return false
	}
	if n.Kind == yaml.AliasNode {
		return true
	}
	for _, c := range n.Content {
		if yamlContainsAlias(c, depth+1) {
			return true
		}
	}
	return false
}

func yamlNodeToConfigNodes(n *yaml.Node, parentPath []string, depth int) ([]ConfigNode, error) {
	if depth > maxConfigNestingDepth {
		return nil, apperr.New("services.yaml_too_deep", "YAML nesting is too deep; switched to source mode")
	}
	switch n.Kind {
	case yaml.MappingNode:
		nodes := make([]ConfigNode, 0, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			kNode := n.Content[i]
			vNode := n.Content[i+1]
			p := appendPath(parentPath, kNode.Value)
			cn, err := buildYAMLConfigNode(kNode.Value, p, kNode, vNode, depth+1)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, cn)
		}
		return nodes, nil

	case yaml.SequenceNode:
		nodes := make([]ConfigNode, 0, len(n.Content))
		for i, item := range n.Content {
			idx := strconv.Itoa(i)
			p := appendPath(parentPath, idx)
			cn, err := buildYAMLConfigNode("["+idx+"]", p, nil, item, depth+1)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, cn)
		}
		return nodes, nil
	default:
		return []ConfigNode{}, nil
	}
}

func buildYAMLConfigNode(key string, p []string, kNode, vNode *yaml.Node, depth int) (ConfigNode, error) {
	comment := combineYAMLComment(kNode, vNode)
	cn := ConfigNode{
		Path:    p,
		Key:     key,
		Comment: comment,
	}
	switch vNode.Kind {
	case yaml.MappingNode:
		cn.ValueType = "object"
		children, err := yamlNodeToConfigNodes(vNode, p, depth)
		if err != nil {
			return cn, err
		}
		cn.Children = children
	case yaml.SequenceNode:
		cn.ValueType = "array"
		children, err := yamlNodeToConfigNodes(vNode, p, depth)
		if err != nil {
			return cn, err
		}
		cn.Children = children
	case yaml.ScalarNode:
		cn.ValueType = classifyYAMLScalar(vNode)
		if cn.ValueType == "null" {
			cn.Value = ""
		} else {
			cn.Value = vNode.Value
		}
	default:
		cn.ValueType = "string"
		cn.Value = vNode.Value
	}
	return cn, nil
}

func combineYAMLComment(kNode, vNode *yaml.Node) string {
	var parts []string
	if kNode != nil {
		if c := strings.TrimSpace(kNode.HeadComment); c != "" {
			parts = append(parts, c)
		}
		if c := strings.TrimSpace(kNode.LineComment); c != "" {
			parts = append(parts, c)
		}
	}
	if vNode != nil {
		if c := strings.TrimSpace(vNode.LineComment); c != "" {
			parts = append(parts, c)
		}
	}
	return strings.Join(parts, " ")
}

func classifyYAMLScalar(n *yaml.Node) string {
	switch n.ShortTag() {
	case "!!bool":
		return "bool"
	case "!!int", "!!float":
		return "number"
	case "!!null":
		return "null"
	default:
		return "string"
	}
}

func detectYAMLIndent(raw string) int {
	for _, line := range strings.Split(raw, "\n") {
		if len(line) == 0 || line[0] != ' ' {
			continue
		}
		trimmed := strings.TrimLeft(line, " ")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		n := len(line) - len(trimmed)
		if n == 2 || n == 4 {
			return n
		}
	}
	return 2
}

func applyYAMLPatches(origRaw string, patches []ConfigPatch) (string, error) {
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(origRaw), &root); err != nil {
		return "", apperr.Wrap(err, "services.yaml_parse_original_failed", "failed to parse the original YAML")
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 {
		return "", apperr.New("services.yaml_doc_empty", "the YAML document is empty")
	}
	top := root.Content[0]
	for _, patch := range patches {
		if err := applyYAMLPatch(top, patch); err != nil {
			return "", err
		}
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(detectYAMLIndent(origRaw))
	if err := enc.Encode(&root); err != nil {
		_ = enc.Close()
		return "", err
	}
	_ = enc.Close()
	return buf.String(), nil
}

func makeYAMLScalarNode(vtype, val string) (*yaml.Node, error) {
	switch vtype {
	case "bool":
		b, err := strconv.ParseBool(strings.TrimSpace(strings.ToLower(val)))
		if err != nil {
			return nil, apperr.New("services.invalid_bool", "invalid boolean {value}", "value", strconv.Quote(val))
		}
		s := "false"
		if b {
			s = "true"
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: s}, nil
	case "number":
		t := strings.TrimSpace(val)
		if _, err := strconv.ParseInt(t, 10, 64); err == nil {
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: t}, nil
		}
		if _, err := strconv.ParseFloat(t, 64); err == nil {
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: t}, nil
		}
		return nil, apperr.New("services.invalid_number", "invalid number {value}", "value", strconv.Quote(val))
	case "null":
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}, nil
	case "object":
		return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}, nil
	case "array":
		return &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}, nil
	default:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: val}, nil
	}
}

func updateYAMLScalarInPlace(target *yaml.Node, vtype, val string) error {
	next, err := makeYAMLScalarNode(vtype, val)
	if err != nil {
		return err
	}
	// Preserve existing comments and preferred quote style when still string
	prevStyle := target.Style
	target.Kind = next.Kind
	target.Tag = next.Tag
	target.Value = next.Value
	target.Content = next.Content
	if vtype == "string" && (prevStyle == yaml.DoubleQuotedStyle || prevStyle == yaml.SingleQuotedStyle) {
		target.Style = prevStyle
	} else {
		target.Style = 0
	}
	return nil
}

func applyYAMLPatch(root *yaml.Node, patch ConfigPatch) error {
	if len(patch.Path) == 0 {
		return apperr.New("services.patch_path_required", "patch path is required")
	}
	cur := root
	for i := 0; i < len(patch.Path)-1; i++ {
		seg := patch.Path[i]
		switch cur.Kind {
		case yaml.MappingNode:
			found := (*yaml.Node)(nil)
			for j := 0; j+1 < len(cur.Content); j += 2 {
				if cur.Content[j].Value == seg {
					found = cur.Content[j+1]
					break
				}
			}
			if found == nil {
				return apperr.New("services.yaml_path_not_found", "YAML path segment {seg} not found", "seg", strconv.Quote(seg))
			}
			cur = found
		case yaml.SequenceNode:
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(cur.Content) {
				return apperr.New("services.yaml_index_out_of_range", "YAML array index out of range: {index}", "index", seg)
			}
			cur = cur.Content[idx]
		default:
			return apperr.New("services.yaml_path_not_container", "YAML path segment {seg} is not a container node", "seg", strconv.Quote(seg))
		}
	}

	last := patch.Path[len(patch.Path)-1]
	switch patch.Op {
	case "set", "add":
		if cur.Kind == yaml.MappingNode {
			for j := 0; j+1 < len(cur.Content); j += 2 {
				if cur.Content[j].Value == last {
					return updateYAMLScalarInPlace(cur.Content[j+1], patch.ValueType, patch.Value)
				}
			}
			valNode, err := makeYAMLScalarNode(patch.ValueType, patch.Value)
			if err != nil {
				return err
			}
			keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: last}
			cur.Content = append(cur.Content, keyNode, valNode)
			return nil
		}
		if cur.Kind == yaml.SequenceNode {
			if patch.Op == "add" && (last == "-" || last == strconv.Itoa(len(cur.Content))) {
				valNode, err := makeYAMLScalarNode(patch.ValueType, patch.Value)
				if err != nil {
					return err
				}
				cur.Content = append(cur.Content, valNode)
				return nil
			}
			idx, err := strconv.Atoi(last)
			if err != nil || idx < 0 || idx >= len(cur.Content) {
				return apperr.New("services.yaml_index_out_of_range", "YAML array index out of range: {index}", "index", last)
			}
			return updateYAMLScalarInPlace(cur.Content[idx], patch.ValueType, patch.Value)
		}
		return apperr.New("services.yaml_parent_not_container", "the target parent is not a YAML mapping or list")

	case "delete":
		if cur.Kind == yaml.MappingNode {
			for j := 0; j+1 < len(cur.Content); j += 2 {
				if cur.Content[j].Value == last {
					cur.Content = append(cur.Content[:j], cur.Content[j+2:]...)
					return nil
				}
			}
			return nil
		}
		if cur.Kind == yaml.SequenceNode {
			idx, err := strconv.Atoi(last)
			if err != nil || idx < 0 || idx >= len(cur.Content) {
				return apperr.New("services.yaml_index_out_of_range", "YAML array index out of range: {index}", "index", last)
			}
			cur.Content = append(cur.Content[:idx], cur.Content[idx+1:]...)
			return nil
		}
		return apperr.New("services.yaml_parent_not_container", "the target parent is not a YAML mapping or list")
	default:
		return apperr.New("services.unsupported_patch_op", "unsupported operation {op}", "op", strconv.Quote(patch.Op))
	}
}

// ==================== LINE-PRESERVING INI ====================

// iniGlobalSection is the internal id of entries before the first [section]. Real
// section headers always start with "[", so the empty string cannot collide.
const iniGlobalSection = ""

// iniGlobalSectionKey is the i18n key of the global section's display name, used as
// its path segment in the INI editor and as its header in systemd unit blocks.
const iniGlobalSectionKey = "services.ini.global_section"

// iniSectionLabel returns the name shown (and sent back in patch paths) for sec.
func iniSectionLabel(sec string) string {
	if sec == iniGlobalSection {
		return i18n.T(iniGlobalSectionKey)
	}
	return sec
}

// isINIGlobalSectionLabel accepts the global-section label in any language, since the
// frontend may send back a label produced before the UI language changed.
func isINIGlobalSectionLabel(s string) bool {
	return s == i18n.TL(i18n.ZH, iniGlobalSectionKey) || s == i18n.TL(i18n.EN, iniGlobalSectionKey)
}

func parseINIConfig(raw string) ([]ConfigNode, error) {
	type secData struct {
		name  string
		items []ConfigNode
	}
	var order []string
	bySec := make(map[string]*secData)
	getOrCreate := func(sec string) *secData {
		if d, ok := bySec[sec]; ok {
			return d
		}
		d := &secData{name: sec}
		bySec[sec] = d
		order = append(order, sec)
		return d
	}

	curSec := iniGlobalSection
	kvTotal := 0
	pendingComment := ""
	keyOcc := make(map[string]map[string]int)

	for _, line := range strings.Split(raw, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" {
			pendingComment = ""
			continue
		}
		if strings.HasPrefix(trim, "#") || strings.HasPrefix(trim, ";") {
			if pendingComment == "" {
				pendingComment = trim
			} else {
				pendingComment += " " + trim
			}
			continue
		}
		if strings.HasPrefix(trim, "[") && strings.HasSuffix(trim, "]") && len(trim) > 2 {
			curSec = trim
			getOrCreate(curSec)
			pendingComment = ""
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			pendingComment = ""
			continue
		}
		key := strings.TrimSpace(line[:eq])
		valRaw := strings.TrimSpace(line[eq+1:])
		if key == "" {
			continue
		}
		val, inlineCmt := splitInlineComment(valRaw)
		cmt := strings.TrimSpace(strings.TrimSpace(pendingComment + " " + inlineCmt))
		pendingComment = ""

		if keyOcc[curSec] == nil {
			keyOcc[curSec] = make(map[string]int)
		}
		occ := keyOcc[curSec][key]
		keyOcc[curSec][key] = occ + 1
		secLabel := iniSectionLabel(curSec)
		nodePath := []string{secLabel, key}
		if occ > 0 {
			nodePath = []string{secLabel, key, strconv.Itoa(occ)}
		}

		sec := getOrCreate(curSec)
		sec.items = append(sec.items, ConfigNode{
			Path:      nodePath,
			Key:       key,
			ValueType: inferScalarType(val),
			Value:     val,
			Comment:   cmt,
		})
		kvTotal++
	}

	if kvTotal == 0 && len(order) == 0 {
		return nil, apperr.New("services.ini_no_entries", "no INI entries found in the file; switched to source mode")
	}

	nodes := make([]ConfigNode, 0, len(order))
	for _, secName := range order {
		d := bySec[secName]
		label := iniSectionLabel(secName)
		nodes = append(nodes, ConfigNode{
			Path:      []string{label},
			Key:       label,
			ValueType: "object",
			Children:  d.items,
		})
	}
	return nodes, nil
}

func applyINIPatches(origRaw string, patches []ConfigPatch) (string, error) {
	hasTrailingNL := strings.HasSuffix(origRaw, "\n")
	lines := strings.Split(strings.TrimSuffix(origRaw, "\n"), "\n")

	for _, patch := range patches {
		if len(patch.Path) == 1 && patch.Op == "add" && patch.ValueType == "object" {
			secHeader := patch.Path[0]
			if !strings.HasPrefix(secHeader, "[") {
				secHeader = "[" + secHeader + "]"
			}
			lines = append(lines, "", secHeader)
			continue
		}
		if len(patch.Path) != 2 && len(patch.Path) != 3 {
			return "", apperr.New("services.ini_invalid_path", "invalid INI patch path: {path}", "path", fmt.Sprint(patch.Path))
		}
		targetSec, targetKey := patch.Path[0], patch.Path[1]
		if isINIGlobalSectionLabel(targetSec) {
			targetSec = iniGlobalSection
		}
		targetOcc := 0
		if len(patch.Path) == 3 {
			occ, err := strconv.Atoi(patch.Path[2])
			if err != nil || occ < 0 {
				return "", apperr.New("services.ini_invalid_occurrence", "invalid INI duplicate-key index: {path}", "path", fmt.Sprint(patch.Path))
			}
			targetOcc = occ
		}

		curSec := iniGlobalSection
		foundIdx := -1
		seenOcc := 0
		secStartIdx := -1
		secLastContentIdx := -1

		for i, line := range lines {
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "[") && strings.HasSuffix(trim, "]") && !strings.HasPrefix(trim, "#") && !strings.HasPrefix(trim, ";") {
				curSec = trim
				if curSec == targetSec {
					secStartIdx = i
					secLastContentIdx = i
				}
				continue
			}
			if curSec != targetSec {
				continue
			}
			if trim != "" {
				secLastContentIdx = i
			}
			if trim == "" || strings.HasPrefix(trim, "#") || strings.HasPrefix(trim, ";") {
				continue
			}
			if eq := strings.IndexByte(line, '='); eq > 0 {
				k := strings.TrimSpace(line[:eq])
				if k == targetKey {
					if seenOcc == targetOcc && foundIdx == -1 {
						foundIdx = i
					}
					seenOcc++
				}
			}
		}

		switch patch.Op {
		case "set", "add":
			if foundIdx >= 0 {
				lines[foundIdx] = replaceKVLinePreservingStyle(lines[foundIdx], patch.Value)
			} else if secLastContentIdx >= 0 {
				newLine := fmt.Sprintf("%s = %s", targetKey, patch.Value)
				lines = insertLineAt(lines, secLastContentIdx+1, newLine)
			} else if targetSec == iniGlobalSection {
				newLine := fmt.Sprintf("%s = %s", targetKey, patch.Value)
				lines = insertLineAt(lines, 0, newLine)
			} else if secStartIdx >= 0 {
				newLine := fmt.Sprintf("%s = %s", targetKey, patch.Value)
				lines = insertLineAt(lines, secStartIdx+1, newLine)
			} else {
				secHeader := targetSec
				if !strings.HasPrefix(secHeader, "[") {
					secHeader = "[" + secHeader + "]"
				}
				lines = append(lines, "", secHeader, fmt.Sprintf("%s = %s", targetKey, patch.Value))
			}

		case "delete":
			if foundIdx >= 0 {
				lines = append(lines[:foundIdx], lines[foundIdx+1:]...)
			}
		default:
			return "", apperr.New("services.unsupported_patch_op", "unsupported operation {op}", "op", strconv.Quote(patch.Op))
		}
	}

	out := strings.Join(lines, "\n")
	if hasTrailingNL || !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out, nil
}

// ==================== LINE-PRESERVING .ENV / .PROPERTIES ====================

func parseEnvConfig(raw string) ([]ConfigNode, error) {
	var nodes []ConfigNode
	pendingComment := ""

	for _, line := range strings.Split(raw, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" {
			pendingComment = ""
			continue
		}
		if strings.HasPrefix(trim, "#") {
			if pendingComment == "" {
				pendingComment = trim
			} else {
				pendingComment += " " + trim
			}
			continue
		}
		work := strings.TrimPrefix(trim, "export ")
		work = strings.TrimSpace(work)
		eq := strings.IndexByte(work, '=')
		if eq <= 0 {
			pendingComment = ""
			continue
		}
		key := strings.TrimSpace(work[:eq])
		valRaw := strings.TrimSpace(work[eq+1:])
		if key == "" || strings.ContainsAny(key, " \t") {
			pendingComment = ""
			continue
		}
		val, inlineCmt := parseEnvValue(valRaw)
		cmt := strings.TrimSpace(strings.TrimSpace(pendingComment + " " + inlineCmt))
		pendingComment = ""

		nodes = append(nodes, ConfigNode{
			Path:      []string{key},
			Key:       key,
			ValueType: inferScalarType(val),
			Value:     val,
			Comment:   cmt,
		})
	}

	if len(nodes) == 0 && strings.TrimSpace(raw) != "" {
		return nil, apperr.New("services.env_no_entries", "no KEY=VALUE entries found in the file; switched to source mode")
	}
	return nodes, nil
}

func parseEnvValue(raw string) (string, string) {
	if len(raw) >= 2 && (raw[0] == '"' || raw[0] == '\'') {
		q := raw[0]
		for i := 1; i < len(raw); i++ {
			if raw[i] == '\\' && q == '"' && i+1 < len(raw) {
				i++
				continue
			}
			if raw[i] == q {
				val := raw[1:i]
				if q == '"' {
					if unq, err := strconv.Unquote(raw[:i+1]); err == nil {
						val = unq
					}
				}
				rest := strings.TrimSpace(raw[i+1:])
				if strings.HasPrefix(rest, "#") {
					return val, rest
				}
				return val, ""
			}
		}
	}
	return splitInlineComment(raw)
}

func applyEnvPatches(origRaw string, patches []ConfigPatch) (string, error) {
	hasTrailingNL := strings.HasSuffix(origRaw, "\n")
	lines := strings.Split(strings.TrimSuffix(origRaw, "\n"), "\n")

	for _, patch := range patches {
		if len(patch.Path) != 1 {
			return "", apperr.New("services.env_invalid_path", "invalid ENV patch path: {path}", "path", fmt.Sprint(patch.Path))
		}
		targetKey := patch.Path[0]
		foundIdx := -1
		for i, line := range lines {
			trim := strings.TrimSpace(line)
			if trim == "" || strings.HasPrefix(trim, "#") {
				continue
			}
			work := strings.TrimSpace(strings.TrimPrefix(trim, "export "))
			if eq := strings.IndexByte(work, '='); eq > 0 {
				k := strings.TrimSpace(work[:eq])
				if k == targetKey {
					foundIdx = i
					break
				}
			}
		}

		switch patch.Op {
		case "set", "add":
			if foundIdx >= 0 {
				lines[foundIdx] = replaceEnvLinePreservingStyle(lines[foundIdx], patch.Value)
			} else {
				lines = append(lines, formatEnvAssignment(targetKey, patch.Value))
			}
		case "delete":
			if foundIdx >= 0 {
				lines = append(lines[:foundIdx], lines[foundIdx+1:]...)
			}
		default:
			return "", apperr.New("services.unsupported_patch_op", "unsupported operation {op}", "op", strconv.Quote(patch.Op))
		}
	}

	out := strings.Join(lines, "\n")
	if hasTrailingNL || !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out, nil
}

// ==================== HELPERS ====================

func appendPath(base []string, seg string) []string {
	out := make([]string, len(base)+1)
	copy(out, base)
	out[len(base)] = seg
	return out
}

func inferScalarType(val string) string {
	low := strings.ToLower(strings.TrimSpace(val))
	if low == "true" || low == "false" {
		return "bool"
	}
	if low != "" {
		if _, err := strconv.ParseInt(low, 10, 64); err == nil {
			// Avoid treating leading-zero strings like "0755" or "0012" as numbers
			if len(low) == 1 || low[0] != '0' {
				return "number"
			}
		}
		if strings.Contains(low, ".") {
			if _, err := strconv.ParseFloat(low, 64); err == nil {
				return "number"
			}
		}
	}
	return "string"
}

func splitInlineComment(raw string) (string, string) {
	inSingle, inDouble := false, false
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
		} else if ch == '"' && !inSingle {
			inDouble = !inDouble
		} else if !inSingle && !inDouble && (ch == '#' || ch == ';') {
			if i > 0 && (raw[i-1] == ' ' || raw[i-1] == '\t') {
				return strings.TrimSpace(raw[:i]), strings.TrimSpace(raw[i:])
			}
		}
	}
	return strings.TrimSpace(raw), ""
}

func replaceKVLinePreservingStyle(line, newVal string) string {
	eq := strings.IndexByte(line, '=')
	if eq < 0 {
		return line
	}
	left := line[:eq+1]
	right := line[eq+1:]
	leadingSpace := ""
	for i := 0; i < len(right) && (right[i] == ' ' || right[i] == '\t'); i++ {
		leadingSpace += string(right[i])
	}
	_, inlineCmt := splitInlineComment(strings.TrimSpace(right))
	out := left + leadingSpace + newVal
	if inlineCmt != "" {
		out += " " + inlineCmt
	}
	return out
}

func replaceEnvLinePreservingStyle(line, newVal string) string {
	eq := strings.IndexByte(line, '=')
	if eq < 0 {
		return line
	}
	left := line[:eq+1]
	right := strings.TrimSpace(line[eq+1:])
	_, inlineCmt := parseEnvValue(right)

	formatted := newVal
	if len(right) >= 2 && right[0] == '"' {
		formatted = strconv.Quote(newVal)
	} else if len(right) >= 2 && right[0] == '\'' && !strings.ContainsRune(newVal, '\'') {
		formatted = "'" + newVal + "'"
	} else if strings.ContainsAny(newVal, " \t#\"'") {
		formatted = strconv.Quote(newVal)
	}

	out := left + formatted
	if inlineCmt != "" {
		out += " " + inlineCmt
	}
	return out
}

func formatEnvAssignment(key, val string) string {
	if strings.ContainsAny(val, " \t#\"'") {
		return fmt.Sprintf("%s=%s", key, strconv.Quote(val))
	}
	return fmt.Sprintf("%s=%s", key, val)
}

func insertLineAt(lines []string, idx int, line string) []string {
	if idx < 0 {
		idx = 0
	}
	if idx >= len(lines) {
		return append(lines, line)
	}
	out := make([]string, 0, len(lines)+1)
	out = append(out, lines[:idx]...)
	out = append(out, line)
	out = append(out, lines[idx:]...)
	return out
}
