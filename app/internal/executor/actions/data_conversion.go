package actions

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"gohnnect.internal/gohnnect/internal/executor"
)

func registerDataConversion(r *executor.ActionRegistry) {
	r.Register(ActionPrefix+"ConvertJsonStringToJsonObjectAction", &ConvertJSONStringToObjectAction{})
	r.Register(ActionPrefix+"ConvertObjectToJsonStringAction", &ConvertObjectToJSONStringAction{})
	r.Register(ActionPrefix+"ConvertObjectToMapStringObjectAction", &ConvertObjectToMapAction{})
	r.Register(ActionPrefix+"ConvertMapStringObjectToJsonStringAction", &ConvertMapToJSONStringAction{})
	r.Register(ActionPrefix+"ConvertJsonArrayStringToListObjectAction", &ConvertJSONArrayToListAction{})
	r.Register(ActionPrefix+"ConvertListMapStringObjectToJsonArrayStringAction", &ConvertListMapToJSONArrayAction{})
	r.Register(ActionPrefix+"ConvertXmlToJsonStringAction", &ConvertXMLToJSONAction{})
	r.Register(ActionPrefix+"ConvertXmlStringToObjectAction", &ConvertXMLToObjectAction{})
	r.Register(ActionPrefix+"ConvertObjectToXmlStringAction", &ConvertObjectToXMLAction{})
	r.Register(ActionPrefix+"ConvertToByteStreamAction", &ConvertToByteStreamAction{})
	r.Register(ActionPrefix+"ConvertFromByteStreamAction", &ConvertFromByteStreamAction{})
	r.Register(ActionPrefix+"ConvertFileToBase64String", &ConvertFileToBase64Action{})
	r.Register(ActionPrefix+"CSVToObjectListAction", &CSVToObjectListAction{})
	r.Register(ActionPrefix+"CSVFromObjectListAction", &CSVFromObjectListAction{})
	r.Register(ActionPrefix+"FillColumnsNamesAction", &FillColumnsNamesAction{})
}

// ---- ConvertJsonStringToJsonObjectAction ------------------------------------
// Config: {"sourceObject": "contextKey"}  (value is a JSON string)

type ConvertJSONStringToObjectAction struct{}

func (a *ConvertJSONStringToObjectAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceObject string `json:"sourceObject"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.SourceObject, execCtx)
	str := fmt.Sprintf("%v", val)

	var result any
	if err := json.Unmarshal([]byte(str), &result); err != nil {
		return nil, fmt.Errorf("ConvertJsonStringToJsonObject: invalid JSON: %w", err)
	}
	return result, nil
}

// ---- ConvertObjectToJsonStringAction ----------------------------------------
// Config: {"sourceObject": "contextKey"}

type ConvertObjectToJSONStringAction struct{}

func (a *ConvertObjectToJSONStringAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceObject string `json:"sourceObject"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.SourceObject, execCtx)
	b, err := json.Marshal(val)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// ---- ConvertObjectToMapStringObjectAction -----------------------------------

type ConvertObjectToMapAction struct{}

func (a *ConvertObjectToMapAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceObject string `json:"sourceObject"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.SourceObject, execCtx)

	// If it's already a map, return as-is.
	if m, ok := val.(map[string]any); ok {
		return m, nil
	}

	// Try JSON round-trip.
	b, err := json.Marshal(val)
	if err != nil {
		return nil, err
	}
	var result map[string]any
	if err := json.Unmarshal(b, &result); err != nil {
		// Could be a string containing JSON.
		if str, ok := val.(string); ok {
			if err := json.Unmarshal([]byte(str), &result); err == nil {
				return result, nil
			}
		}
		return nil, fmt.Errorf("ConvertObjectToMap: cannot convert to map: %w", err)
	}
	return result, nil
}

// ---- ConvertMapStringObjectToJsonStringAction --------------------------------
// Config: {"sourceObject": "contextKey", "processInsideNodes": false}

type ConvertMapToJSONStringAction struct{}

func (a *ConvertMapToJSONStringAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceObject       string `json:"sourceObject"`
		ProcessInsideNodes bool   `json:"processInsideNodes"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.SourceObject, execCtx)

	if cfg.ProcessInsideNodes {
		// Deep-process: parse any nested JSON strings into objects before serializing.
		val = deepParseJSON(val)
	}

	b, err := json.Marshal(val)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// deepParseJSON recursively parses any string values that look like JSON.
func deepParseJSON(val any) any {
	switch v := val.(type) {
	case string:
		var parsed any
		if err := json.Unmarshal([]byte(v), &parsed); err == nil {
			return deepParseJSON(parsed)
		}
		return v
	case map[string]any:
		for k, item := range v {
			v[k] = deepParseJSON(item)
		}
		return v
	case []any:
		for i, item := range v {
			v[i] = deepParseJSON(item)
		}
		return v
	}
	return val
}

// ---- ConvertJsonArrayStringToListObjectAction --------------------------------

type ConvertJSONArrayToListAction struct{}

func (a *ConvertJSONArrayToListAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceObject string `json:"sourceObject"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.SourceObject, execCtx)
	str := fmt.Sprintf("%v", val)

	var result []any
	if err := json.Unmarshal([]byte(str), &result); err != nil {
		return nil, fmt.Errorf("ConvertJsonArrayStringToListObject: invalid JSON array: %w", err)
	}
	return result, nil
}

// ---- ConvertListMapStringObjectToJsonArrayStringAction -----------------------

type ConvertListMapToJSONArrayAction struct{}

func (a *ConvertListMapToJSONArrayAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceObject string `json:"sourceObject"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.SourceObject, execCtx)
	b, err := json.Marshal(val)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// ---- ConvertXmlToJsonStringAction -------------------------------------------
// Simple XML → JSON conversion.

type ConvertXMLToJSONAction struct{}

func (a *ConvertXMLToJSONAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceObject string `json:"sourceObject"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.SourceObject, execCtx)
	xmlStr := fmt.Sprintf("%v", val)

	result := xmlToMap(xmlStr)
	b, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// ---- ConvertXmlStringToObjectAction -----------------------------------------
// Config: {"sourceObject": "contextKey", "tagXmlFilter": "optionalTag"}

type ConvertXMLToObjectAction struct{}

func (a *ConvertXMLToObjectAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceObject string `json:"sourceObject"`
		TagXmlFilter string `json:"tagXmlFilter"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.SourceObject, execCtx)
	xmlStr := fmt.Sprintf("%v", val)

	result := xmlToMap(xmlStr)

	// If tagXmlFilter is set, extract that specific tag.
	if cfg.TagXmlFilter != "" {
		if m, ok := result.(map[string]any); ok {
			if filtered, ok := m[cfg.TagXmlFilter]; ok {
				return filtered, nil
			}
		}
	}
	return result, nil
}

// ---- ConvertObjectToXmlStringAction -----------------------------------------

type ConvertObjectToXMLAction struct{}

func (a *ConvertObjectToXMLAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceObject string `json:"sourceObject"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.SourceObject, execCtx)

	// Simple map-to-XML conversion.
	var buf strings.Builder
	buf.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>")
	mapToXML(&buf, "root", val)
	return buf.String(), nil
}

// ---- ConvertToByteStreamAction ----------------------------------------------
// Config: {"typeContentInput": "text/plain", "encoding": "UTF-8", "contentToConvert": "contextKey"}

type ConvertToByteStreamAction struct{}

func (a *ConvertToByteStreamAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		ContentToConvert string `json:"contentToConvert"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.ContentToConvert, execCtx)
	str := fmt.Sprintf("%v", val)
	return []byte(str), nil
}

// ---- ConvertFromByteStreamAction --------------------------------------------
// Config: {"typeContentReturn": "text/plain", "encoding": "UTF-8", "contentToConvertName": "contextKey"}

type ConvertFromByteStreamAction struct{}

func (a *ConvertFromByteStreamAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		ContentToConvertName string `json:"contentToConvertName"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.ContentToConvertName, execCtx)
	switch v := val.(type) {
	case []byte:
		return string(v), nil
	case string:
		return v, nil
	default:
		return fmt.Sprintf("%v", val), nil
	}
}

// ---- ConvertFileToBase64String ----------------------------------------------

type ConvertFileToBase64Action struct{}

func (a *ConvertFileToBase64Action) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		File string `json:"file"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.File, execCtx)
	switch v := val.(type) {
	case []byte:
		return base64.StdEncoding.EncodeToString(v), nil
	case string:
		return base64.StdEncoding.EncodeToString([]byte(v)), nil
	default:
		return "", fmt.Errorf("ConvertFileToBase64: unsupported type %T", val)
	}
}

// ---- CSVToObjectListAction --------------------------------------------------
// Config: {"contentCSVName": "contextKey", "delimiter": ";"}

type CSVToObjectListAction struct{}

func (a *CSVToObjectListAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		ContentCSVName string `json:"contentCSVName"`
		Delimiter      string `json:"delimiter"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.ContentCSVName, execCtx)

	var content string
	switch v := val.(type) {
	case []byte:
		content = string(v)
	case string:
		content = v
	default:
		content = fmt.Sprintf("%v", val)
	}

	delimiter := ','
	if cfg.Delimiter != "" {
		delimiter = rune(cfg.Delimiter[0])
	}

	reader := csv.NewReader(strings.NewReader(content))
	reader.Comma = delimiter
	reader.LazyQuotes = true

	// Read header row.
	headers, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("CSVToObjectList: read header: %w", err)
	}

	var result []any
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue // skip malformed rows
		}

		row := make(map[string]any, len(headers))
		for i, h := range headers {
			if i < len(record) {
				row[h] = record[i]
			} else {
				row[h] = ""
			}
		}
		result = append(result, row)
	}

	return result, nil
}

// ---- CSVFromObjectListAction ------------------------------------------------
// Config: {"objectListName": "contextKey", "delimiter": ";"}

type CSVFromObjectListAction struct{}

func (a *CSVFromObjectListAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		ObjectListName string `json:"objectListName"`
		Delimiter      string `json:"delimiter"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.ObjectListName, execCtx)
	list, ok := val.([]any)
	if !ok || len(list) == 0 {
		return "", nil
	}

	delimiter := ','
	if cfg.Delimiter != "" {
		delimiter = rune(cfg.Delimiter[0])
	}

	// Collect all headers from the first map.
	var headers []string
	if first, ok := list[0].(map[string]any); ok {
		for k := range first {
			headers = append(headers, k)
		}
	}

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	writer.Comma = delimiter

	_ = writer.Write(headers)

	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		record := make([]string, len(headers))
		for i, h := range headers {
			record[i] = fmt.Sprintf("%v", m[h])
		}
		_ = writer.Write(record)
	}
	writer.Flush()

	return buf.Bytes(), nil
}

// ---- FillColumnsNamesAction -------------------------------------------------
// Config: {"sourceArrayObject": "contextKey (String[])", "sourceListObject": "contextKey (List<String> column names)"}

type FillColumnsNamesAction struct{}

func (a *FillColumnsNamesAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceArrayObject string `json:"sourceArrayObject"`
		SourceListObject  string `json:"sourceListObject"`
	}
	_ = json.Unmarshal(config, &cfg)

	arrVal := resolveContextValue(cfg.SourceArrayObject, execCtx)
	colVal := resolveContextValue(cfg.SourceListObject, execCtx)

	values := toStringSlice(arrVal)
	columns := toStringSlice(colVal)

	result := make(map[string]any, len(columns))
	for i, col := range columns {
		if i < len(values) {
			result[col] = values[i]
		} else {
			result[col] = ""
		}
	}
	return result, nil
}

// ---- XML helpers -----------------------------------------------------------

// xmlToMap converts XML to a map[string]any (simplified, handles common cases).
func xmlToMap(xmlStr string) any {
	decoder := xml.NewDecoder(strings.NewReader(xmlStr))
	result, _ := xmlDecodeElement(decoder, xml.StartElement{})
	return result
}

func xmlDecodeElement(d *xml.Decoder, _ xml.StartElement) (any, error) {
	result := make(map[string]any)
	var textContent strings.Builder

	for {
		tok, err := d.Token()
		if err != nil {
			break
		}

		switch t := tok.(type) {
		case xml.StartElement:
			child, _ := xmlDecodeElement(d, t)
			name := t.Name.Local
			if existing, ok := result[name]; ok {
				// Convert to array if duplicate keys.
				switch v := existing.(type) {
				case []any:
					result[name] = append(v, child)
				default:
					result[name] = []any{v, child}
				}
			} else {
				result[name] = child
			}
		case xml.CharData:
			textContent.Write(t)
		case xml.EndElement:
			text := strings.TrimSpace(textContent.String())
			if len(result) == 0 {
				return text, nil
			}
			if text != "" {
				result["_text"] = text
			}
			return result, nil
		}
	}

	if len(result) == 0 {
		return strings.TrimSpace(textContent.String()), nil
	}
	return result, nil
}

func mapToXML(buf *strings.Builder, tag string, val any) {
	buf.WriteString("<" + tag + ">")
	switch v := val.(type) {
	case map[string]any:
		for k, item := range v {
			mapToXML(buf, k, item)
		}
	case []any:
		for _, item := range v {
			mapToXML(buf, "item", item)
		}
	default:
		buf.WriteString(fmt.Sprintf("%v", v))
	}
	buf.WriteString("</" + tag + ">")
}
