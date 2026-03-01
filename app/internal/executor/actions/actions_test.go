package actions

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"gohnnect.internal/gohnnect/internal/crypto"
	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/executor"
	"gohnnect.internal/gohnnect/internal/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func cfg(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func TestLabelAction(t *testing.T) {
	a := &LabelAction{}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"actionName": "step1",
	}), executor.ExecutionContext{})
	require.NoError(t, err)
	assert.Equal(t, "step1", out)
}

func TestCommentAction(t *testing.T) {
	a := &CommentAction{}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"actionDescription": "This is a comment",
	}), executor.ExecutionContext{})
	require.NoError(t, err)
	assert.Equal(t, "This is a comment", out)
}

func TestFinalizeExecutionAction(t *testing.T) {
	a := &FinalizeExecutionAction{}
	ctx := executor.ExecutionContext{"myVal": "hello"}

	_, err := a.Execute(context.Background(), cfg(map[string]any{
		"objectName": "myVal",
	}), ctx)
	require.Error(t, err)
	var sig *domain.ReturnSignal
	require.ErrorAs(t, err, &sig)
	assert.Equal(t, "hello", sig.Value)
}

func TestFinalizeExecutionAction_NoValue(t *testing.T) {
	a := &FinalizeExecutionAction{}
	_, err := a.Execute(context.Background(), cfg(map[string]any{}), executor.ExecutionContext{})
	require.Error(t, err)
	var sig *domain.ReturnSignal
	require.ErrorAs(t, err, &sig)
	assert.Nil(t, sig.Value)
}

func TestReturnValueAction(t *testing.T) {
	a := &ReturnValueAction{}
	ctx := executor.ExecutionContext{"result": 42.0}

	_, err := a.Execute(context.Background(), cfg(map[string]any{
		"objectName": "result",
	}), ctx)
	require.Error(t, err)
	var sig *domain.ReturnSignal
	require.ErrorAs(t, err, &sig)
	assert.Equal(t, 42.0, sig.Value)
}

func TestGoToAction(t *testing.T) {
	a := &GoToAction{}
	ctx := executor.ExecutionContext{"lastReturn": "prev"}

	_, err := a.Execute(context.Background(), cfg(map[string]any{
		"sourceObject": "targetStep",
	}), ctx)
	require.Error(t, err)
	var sig *domain.GoToSignal
	require.ErrorAs(t, err, &sig)
	assert.Equal(t, "targetStep", sig.Target)
	assert.Equal(t, "prev", sig.LastReturn)
}

func TestNextForAction(t *testing.T) {
	a := &NextForAction{}
	_, err := a.Execute(context.Background(), nil, executor.ExecutionContext{})
	require.Error(t, err)
	var sig *domain.ContinueSignal
	require.ErrorAs(t, err, &sig)
}

func TestFinalizeForAction(t *testing.T) {
	a := &FinalizeForAction{}
	_, err := a.Execute(context.Background(), nil, executor.ExecutionContext{})
	require.Error(t, err)
	var sig *domain.BreakSignal
	require.ErrorAs(t, err, &sig)
}

func TestReplaceValueInContext(t *testing.T) {
	a := &ReplaceValueInContextAction{}
	ctx := executor.ExecutionContext{
		"source": "hello world",
	}

	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"targetPath": "dest",
		"sourcePath": "source",
	}), ctx)
	require.NoError(t, err)
	assert.Equal(t, "hello world", out)
	assert.Equal(t, "hello world", ctx["dest"])
}

func TestReplaceValueInContext_DotPath(t *testing.T) {
	a := &ReplaceValueInContextAction{}
	ctx := executor.ExecutionContext{
		"src": map[string]any{"key": "nested"},
	}

	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"targetPath": "result",
		"sourcePath": "src.key",
	}), ctx)
	require.NoError(t, err)
	assert.Equal(t, "nested", out)
	assert.Equal(t, "nested", ctx["result"])
}

// ---- String ops tests ----

func TestStringReplaceAction(t *testing.T) {
	a := &StringReplaceAction{}
	// Token substitution already happened; the resolved value is in stringInput.
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"stringInput": "Hello World",
	}), executor.ExecutionContext{})
	require.NoError(t, err)
	assert.Equal(t, "Hello World", out)
}

func TestCreateStringValueAction(t *testing.T) {
	a := &CreateStringValueAction{}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"stringValue": "test123",
	}), executor.ExecutionContext{})
	require.NoError(t, err)
	assert.Equal(t, "test123", out)
}

func TestSubstringAction(t *testing.T) {
	a := &SubstringAction{}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"inputString":  "Hello World",
		"initialIndex": 0,
		"endIndex":     5,
	}), executor.ExecutionContext{})
	require.NoError(t, err)
	assert.Equal(t, "Hello", out)
}

func TestSubstringAction_NoEnd(t *testing.T) {
	a := &SubstringAction{}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"inputString":  "Hello",
		"initialIndex": 2,
	}), executor.ExecutionContext{})
	require.NoError(t, err)
	assert.Equal(t, "llo", out)
}

func TestIndexOfAction(t *testing.T) {
	a := &IndexOfAction{}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"inputString":      "Hello World",
		"charactersToFind": "World",
	}), executor.ExecutionContext{})
	require.NoError(t, err)
	assert.Equal(t, "6", out)
}

func TestRpadAction(t *testing.T) {
	a := &RpadAction{}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"inputString":  "123",
		"charToAdd":    "0",
		"numberOfChar": 7,
	}), executor.ExecutionContext{})
	require.NoError(t, err)
	assert.Equal(t, "1230000", out)
}

func TestLpadAction(t *testing.T) {
	a := &LpadAction{}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"inputString":  "123",
		"charToAdd":    "0",
		"numberOfChar": 7,
	}), executor.ExecutionContext{})
	require.NoError(t, err)
	assert.Equal(t, "0000123", out)
}

func TestRegexReplaceAction(t *testing.T) {
	a := &RegexReplaceAction{}
	ctx := executor.ExecutionContext{
		"input": "Hello 123 World 456",
	}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"targetPath":  "input",
		"regex":       "[0-9]+",
		"replacement": "NUM",
	}), ctx)
	require.NoError(t, err)
	assert.Equal(t, "Hello NUM World NUM", out)
}

func TestSplitByDelimiterAction(t *testing.T) {
	a := &SplitByDelimiterAction{}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"stringInput": "a;b;c",
		"delimiter":   ";",
	}), executor.ExecutionContext{})
	require.NoError(t, err)
	assert.Equal(t, []any{"a", "b", "c"}, out)
}

func TestJoinArrayAction(t *testing.T) {
	a := &JoinArrayAction{}
	ctx := executor.ExecutionContext{
		"arr": []any{"a", "b", "c"},
	}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"sourceArray":   "arr",
		"separatorChar": ",",
	}), ctx)
	require.NoError(t, err)
	assert.Equal(t, "a,b,c", out)
}

func TestConcatFromListAction(t *testing.T) {
	a := &ConcatFromListAction{}
	ctx := executor.ExecutionContext{
		"list": []any{"x", "y", "z"},
	}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"sourceList": "list",
		"concatChar": "-",
	}), ctx)
	require.NoError(t, err)
	assert.Equal(t, "x-y-z", out)
}

func TestGenerateHashMD5Action(t *testing.T) {
	a := &GenerateHashMD5Action{}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"stringInput": "test",
	}), executor.ExecutionContext{})
	require.NoError(t, err)
	assert.Equal(t, "098f6bcd4621d373cade4e832627b4f6", out)
}

// ---- Collection tests ----

func TestCreateEmptyListAction(t *testing.T) {
	a := &CreateEmptyListAction{}
	out, err := a.Execute(context.Background(), nil, executor.ExecutionContext{})
	require.NoError(t, err)
	assert.Equal(t, []any{}, out)
}

func TestCreateEmptyMapAction(t *testing.T) {
	a := &CreateEmptyMapAction{}
	out, err := a.Execute(context.Background(), nil, executor.ExecutionContext{})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{}, out)
}

func TestAddObjectToListAction(t *testing.T) {
	a := &AddObjectToListAction{}
	ctx := executor.ExecutionContext{
		"myList": []any{"a", "b"},
		"item":   "c",
	}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"sourceList":        "myList",
		"sourceObjectToAdd": "item",
	}), ctx)
	require.NoError(t, err)
	assert.Equal(t, true, out)
	assert.Equal(t, []any{"a", "b", "c"}, ctx["myList"])
}

func TestRemoveObjectFromListAction(t *testing.T) {
	a := &RemoveObjectFromListAction{}
	ctx := executor.ExecutionContext{
		"myList": []any{"a", "b", "c"},
		"item":   "b",
	}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"sourceList":           "myList",
		"sourceObjectToRemove": "item",
	}), ctx)
	require.NoError(t, err)
	assert.Equal(t, true, out)
	assert.Equal(t, []any{"a", "c"}, ctx["myList"])
}

func TestAddObjectToMapAction(t *testing.T) {
	a := &AddObjectToMapAction{}
	ctx := executor.ExecutionContext{
		"myMap": map[string]any{"a": 1},
		"val":   2,
	}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"sourceMap":         "myMap",
		"keyMap":            "b",
		"sourceObjectToAdd": "val",
	}), ctx)
	require.NoError(t, err)
	assert.Equal(t, true, out)
	assert.Equal(t, map[string]any{"a": 1, "b": 2}, ctx["myMap"])
}

func TestExtractMapKeysAction(t *testing.T) {
	a := &ExtractMapKeysAction{}
	ctx := executor.ExecutionContext{
		"myMap": map[string]any{"x": 1, "y": 2},
	}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"sourceObject": "myMap",
	}), ctx)
	require.NoError(t, err)
	keys := out.([]any)
	assert.Len(t, keys, 2)
	assert.Contains(t, keys, "x")
	assert.Contains(t, keys, "y")
}

func TestReturnByIndexFromListAction(t *testing.T) {
	a := &ReturnByIndexFromListAction{}
	ctx := executor.ExecutionContext{
		"arr": []any{"a", "b", "c"},
	}
	idx := 1
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"sourceObjectArray": "arr",
		"indexOfObject":     idx,
	}), ctx)
	require.NoError(t, err)
	assert.Equal(t, "b", out)
}

// ---- Date/Time tests ----

func TestDateNowAction(t *testing.T) {
	a := &DateNowAction{}
	out, err := a.Execute(context.Background(), nil, executor.ExecutionContext{})
	require.NoError(t, err)
	str, ok := out.(string)
	require.True(t, ok)
	assert.Contains(t, str, "T") // RFC3339 contains T
}

func TestLocalDateNowAction(t *testing.T) {
	a := &LocalDateNowAction{}
	out, err := a.Execute(context.Background(), nil, executor.ExecutionContext{})
	require.NoError(t, err)
	str, ok := out.(string)
	require.True(t, ok)
	assert.Regexp(t, `^\d{4}-\d{2}-\d{2}$`, str)
}

func TestJavaPatternToGo(t *testing.T) {
	tests := []struct {
		java string
		go_  string
	}{
		{"dd/MM/yyyy", "02/01/2006"},
		{"yyyy-MM-dd", "2006-01-02"},
		{"yyyy-MM-dd HH:mm:ss", "2006-01-02 15:04:05"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.go_, javaPatternToGo(tt.java), "pattern: %s", tt.java)
	}
}

// ---- Data conversion tests ----

func TestConvertJSONStringToObjectAction(t *testing.T) {
	a := &ConvertJSONStringToObjectAction{}
	ctx := executor.ExecutionContext{
		"jsonStr": `{"name":"test","value":42}`,
	}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"sourceObject": "jsonStr",
	}), ctx)
	require.NoError(t, err)
	m, ok := out.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "test", m["name"])
	assert.Equal(t, 42.0, m["value"])
}

func TestConvertObjectToJSONStringAction(t *testing.T) {
	a := &ConvertObjectToJSONStringAction{}
	ctx := executor.ExecutionContext{
		"obj": map[string]any{"key": "val"},
	}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"sourceObject": "obj",
	}), ctx)
	require.NoError(t, err)
	assert.Equal(t, `{"key":"val"}`, out)
}

func TestCSVToObjectListAction(t *testing.T) {
	a := &CSVToObjectListAction{}
	ctx := executor.ExecutionContext{
		"csv": "name;age\nAlice;30\nBob;25",
	}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"contentCSVName": "csv",
		"delimiter":      ";",
	}), ctx)
	require.NoError(t, err)
	list, ok := out.([]any)
	require.True(t, ok)
	assert.Len(t, list, 2)
	first := list[0].(map[string]any)
	assert.Equal(t, "Alice", first["name"])
	assert.Equal(t, "30", first["age"])
}

// ---- Monitoring/Misc tests ----

func TestCreateRandomUUIDAction(t *testing.T) {
	a := &CreateRandomUUIDAction{}
	out, err := a.Execute(context.Background(), nil, executor.ExecutionContext{})
	require.NoError(t, err)
	str, ok := out.(string)
	require.True(t, ok)
	assert.Len(t, str, 36)
	assert.Contains(t, str, "-")
}

func TestCustomStatusReturnAction(t *testing.T) {
	a := &CustomStatusReturnAction{}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"message":    "Created",
		"statusCode": 201,
	}), executor.ExecutionContext{})
	require.NoError(t, err)
	m, ok := out.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, 201, m["status"])
	assert.Equal(t, true, m["responseStatus"])
	assert.Equal(t, "Created", m["message"])
}

func TestValueValidationAction_NotNull_Fail(t *testing.T) {
	a := &ValueValidationAction{}
	ctx := executor.ExecutionContext{}
	_, err := a.Execute(context.Background(), cfg(map[string]any{
		"targetPath":    "missing",
		"validation":    "NOT_NULL",
		"fieldName":     "myField",
		"message":       "field is required",
		"stopExecution": true,
	}), ctx)
	require.Error(t, err)
	var sig *domain.ValidationErrorSignal
	require.ErrorAs(t, err, &sig)
	assert.Equal(t, "field is required", sig.Message)
}

func TestValueValidationAction_NotNull_Pass(t *testing.T) {
	a := &ValueValidationAction{}
	ctx := executor.ExecutionContext{"val": "present"}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"targetPath":    "val",
		"validation":    "NOT_NULL",
		"stopExecution": true,
	}), ctx)
	require.NoError(t, err)
	assert.Equal(t, "OK", out)
}

func TestThreadSleepAction(t *testing.T) {
	a := &ThreadSleepAction{}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"sleepTimeInMillis": 10,
	}), executor.ExecutionContext{})
	require.NoError(t, err)
	assert.Equal(t, "10", out)
}

// ---- Phase 8.6: Mocks for repo-dependent actions ----

// mockParameterRepo implements ParameterRepository for testing.
type mockParameterRepo struct {
	params map[string]*domain.Parameter
}

func (m *mockParameterRepo) GetByName(_ context.Context, _, _, name string) (*domain.Parameter, error) {
	p, ok := m.params[name]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return p, nil
}

// mockSequenceRepo implements SequenceRepository for testing.
type mockSequenceRepo struct {
	values map[string]int64
}

func (m *mockSequenceRepo) GetNextValue(_ context.Context, _, _, identifier string) (int64, error) {
	m.values[identifier]++
	return m.values[identifier], nil
}

// mockFromToRepo implements FromToRepository for testing.
type mockFromToRepo struct {
	entries []domain.FromTo
}

// mockCredentialRepo implements CredentialRepository for testing.
type mockCredentialRepo struct {
	creds map[string]*domain.Credential
}

func (m *mockCredentialRepo) GetByName(_ context.Context, _, _, name string) (*domain.Credential, error) {
	c, ok := m.creds[name]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return c, nil
}

func (m *mockFromToRepo) GetByFromAndCollection(_ context.Context, _, clientPrefix, collection, from string) (*domain.FromTo, error) {
	col := strings.ToUpper(collection)
	for _, ft := range m.entries {
		if ft.ClientPrefix == clientPrefix && ft.Collection == col && ft.From == from {
			return &ft, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *mockFromToRepo) ListByCollection(_ context.Context, _, clientPrefix, collection string) ([]domain.FromTo, error) {
	col := strings.ToUpper(collection)
	var result []domain.FromTo
	for _, ft := range m.entries {
		if ft.ClientPrefix == clientPrefix && ft.Collection == col {
			result = append(result, ft)
		}
	}
	return result, nil
}

func (m *mockFromToRepo) Create(_ context.Context, _ string, ft *domain.FromTo) error {
	ft.Collection = strings.ToUpper(ft.Collection)
	m.entries = append(m.entries, *ft)
	return nil
}

func (m *mockFromToRepo) Update(_ context.Context, _ string, ft *domain.FromTo) error {
	col := strings.ToUpper(ft.Collection)
	for i := range m.entries {
		if m.entries[i].ClientPrefix == ft.ClientPrefix && m.entries[i].Collection == col && m.entries[i].From == ft.From {
			m.entries[i].To = ft.To
			return nil
		}
	}
	return repository.ErrNotFound
}

func (m *mockFromToRepo) Delete(_ context.Context, _, clientPrefix, collection, from string) error {
	col := strings.ToUpper(collection)
	for i, ft := range m.entries {
		if ft.ClientPrefix == clientPrefix && ft.Collection == col && ft.From == from {
			m.entries = append(m.entries[:i], m.entries[i+1:]...)
			return nil
		}
	}
	return repository.ErrNotFound
}

func (m *mockFromToRepo) GetByToAndCollection(_ context.Context, _, clientPrefix, collection, toValue string) (*domain.FromTo, error) {
	col := strings.ToUpper(collection)
	for _, ft := range m.entries {
		if ft.ClientPrefix == clientPrefix && ft.Collection == col && ft.To == toValue {
			return &ft, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *mockFromToRepo) ListFromByToAndCollection(_ context.Context, _, clientPrefix, collection, toValue string) ([]string, error) {
	col := strings.ToUpper(collection)
	var result []string
	for _, ft := range m.entries {
		if ft.ClientPrefix == clientPrefix && ft.Collection == col && ft.To == toValue {
			result = append(result, ft.From)
		}
	}
	return result, nil
}

// ---- Phase 8.6: Parameter action tests ----

func TestParameterAction(t *testing.T) {
	// Encrypt a test value.
	encrypted, err := crypto.Encrypt("secret-value", "test-password")
	require.NoError(t, err)

	deps := &Deps{
		ParameterRepo: &mockParameterRepo{
			params: map[string]*domain.Parameter{
				"my.param": {Name: "my.param", Value: encrypted, ClientPrefix: "acme"},
			},
		},
		CryptoPasswd:  "test-password",
		DefaultSchema: "public",
	}

	a := &parameterAction{deps: deps}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"parameterName": "my.param",
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	assert.Equal(t, "secret-value", out)
}

func TestParameterCollectionAction(t *testing.T) {
	enc1, _ := crypto.Encrypt("val1", "pw")
	enc2, _ := crypto.Encrypt("val2", "pw")

	deps := &Deps{
		ParameterRepo: &mockParameterRepo{
			params: map[string]*domain.Parameter{
				"p1": {Name: "p1", Value: enc1, ClientPrefix: "acme"},
				"p2": {Name: "p2", Value: enc2, ClientPrefix: "acme"},
			},
		},
		CryptoPasswd:  "pw",
		DefaultSchema: "public",
	}

	a := &parameterCollectionAction{deps: deps}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"parameters": map[string]string{
			"alias1": "p1",
			"alias2": "p2",
			"alias3": "missing",
		},
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	m, ok := out.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "val1", m["alias1"])
	assert.Equal(t, "val2", m["alias2"])
	assert.Nil(t, m["alias3"]) // missing param → nil
}

// ---- Phase 8.6: Sequence action tests ----

func TestGetNextValueFromSequenceAction(t *testing.T) {
	deps := &Deps{
		SequenceRepo: &mockSequenceRepo{
			values: map[string]int64{"order-seq": 41},
		},
		DefaultSchema: "public",
	}

	a := &getNextValueFromSequenceAction{deps: deps}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"sequenceIdentifier": "order-seq",
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	assert.Equal(t, "42", out)

	// Call again — should get 43.
	out2, err := a.Execute(context.Background(), cfg(map[string]any{
		"sequenceIdentifier": "order-seq",
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	assert.Equal(t, "43", out2)
}

// ---- Phase 8.6: FromTo action tests ----

func newTestFromToRepo() *mockFromToRepo {
	return &mockFromToRepo{
		entries: []domain.FromTo{
			{Collection: "COLORS", From: "red", To: "vermelho", ClientPrefix: "acme"},
			{Collection: "COLORS", From: "blue", To: "azul", ClientPrefix: "acme"},
			{Collection: "COLORS", From: "green", To: "verde", ClientPrefix: "acme"},
			{Collection: "SIZES", From: "S", To: "small", ClientPrefix: "acme"},
			{Collection: "SIZES", From: "M", To: "medium", ClientPrefix: "acme"},
		},
	}
}

func newTestDepsFromTo() *Deps {
	return &Deps{
		FromToRepo:    newTestFromToRepo(),
		DefaultSchema: "public",
	}
}

func TestFromToAction(t *testing.T) {
	deps := newTestDepsFromTo()
	a := &fromToAction{deps: deps}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"collection": "colors",
		"from":       "red",
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	assert.Equal(t, "vermelho", out)
}

func TestFromToAction_NotFound(t *testing.T) {
	deps := newTestDepsFromTo()
	a := &fromToAction{deps: deps}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"collection": "colors",
		"from":       "purple",
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	assert.Equal(t, "", out)
}

func TestFromToByValueAction(t *testing.T) {
	deps := newTestDepsFromTo()
	a := &fromToByValueAction{deps: deps}
	// Reverse lookup: find 'from' by 'to' value.
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"collection": "colors",
		"from":       "azul", // actually the 'to' value we search by
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	assert.Equal(t, "blue", out)
}

func TestListFromToByValueAction(t *testing.T) {
	deps := &Deps{
		FromToRepo: &mockFromToRepo{
			entries: []domain.FromTo{
				{Collection: "CODES", From: "A1", To: "active", ClientPrefix: "acme"},
				{Collection: "CODES", From: "B2", To: "active", ClientPrefix: "acme"},
				{Collection: "CODES", From: "C3", To: "inactive", ClientPrefix: "acme"},
			},
		},
		DefaultSchema: "public",
	}
	a := &listFromToByValueAction{deps: deps}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"collection": "codes",
		"to":         "active",
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	assert.Equal(t, `["A1","B2"]`, out)
}

func TestGetFromToCollectionAction_Map(t *testing.T) {
	deps := newTestDepsFromTo()
	a := &getFromToCollectionAction{deps: deps}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"collection":   "sizes",
		"returnFormat": "MAP",
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	items, ok := out.([]map[string]any)
	require.True(t, ok)
	assert.Len(t, items, 2)
}

func TestGetFromToCollectionAction_JSON(t *testing.T) {
	deps := newTestDepsFromTo()
	a := &getFromToCollectionAction{deps: deps}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"collection":   "sizes",
		"returnFormat": "JSON",
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	str, ok := out.(string)
	require.True(t, ok)
	assert.Contains(t, str, "small")
	assert.Contains(t, str, "medium")
}

func TestGetFromToCollectionAction_XML(t *testing.T) {
	deps := newTestDepsFromTo()
	a := &getFromToCollectionAction{deps: deps}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"collection":   "sizes",
		"returnFormat": "XML",
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	str, ok := out.(string)
	require.True(t, ok)
	assert.Contains(t, str, "<fromtos>")
	assert.Contains(t, str, "<from>S</from>")
}

func TestCreateOrReplaceStringToFromToAction_Create(t *testing.T) {
	deps := newTestDepsFromTo()
	a := &createOrReplaceStringToFromToAction{deps: deps}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"collection": "colors",
		"from":       "purple",
		"to":         "roxo",
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	assert.Equal(t, "roxo", out)

	// Verify it was added.
	repo := deps.FromToRepo.(*mockFromToRepo)
	found := false
	for _, ft := range repo.entries {
		if ft.From == "purple" && ft.To == "roxo" {
			found = true
		}
	}
	assert.True(t, found, "new entry should exist")
}

func TestCreateOrReplaceStringToFromToAction_Replace(t *testing.T) {
	deps := newTestDepsFromTo()
	a := &createOrReplaceStringToFromToAction{deps: deps}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"collection": "colors",
		"from":       "red",
		"to":         "rojo",
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	assert.Equal(t, "rojo", out)

	// Verify it was updated (not duplicated).
	repo := deps.FromToRepo.(*mockFromToRepo)
	count := 0
	for _, ft := range repo.entries {
		if ft.From == "red" {
			count++
			assert.Equal(t, "rojo", ft.To)
		}
	}
	assert.Equal(t, 1, count)
}

func TestRemoveStringFromToAction(t *testing.T) {
	deps := newTestDepsFromTo()
	a := &removeStringFromToAction{deps: deps}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"collection": "colors",
		"from":       "blue",
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	assert.Equal(t, "ok", out)

	// Verify it was removed.
	repo := deps.FromToRepo.(*mockFromToRepo)
	for _, ft := range repo.entries {
		assert.NotEqual(t, "blue", ft.From)
	}
}

func TestRemoveStringFromToAction_NotFound(t *testing.T) {
	deps := newTestDepsFromTo()
	a := &removeStringFromToAction{deps: deps}
	// Should not error even if entry doesn't exist.
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"collection": "colors",
		"from":       "nonexistent",
	}), executor.ExecutionContext{"client": "acme"})
	require.NoError(t, err)
	assert.Equal(t, "ok", out)
}

// ---- Phase 8.7: HTTP action unit tests ----

func TestHeaderOasisSoapAction(t *testing.T) {
	a := &headerOasisSoapAction{}
	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"username": "admin",
		"password": "secret",
	}), executor.ExecutionContext{})
	require.NoError(t, err)
	str, ok := out.(string)
	require.True(t, ok)
	assert.Contains(t, str, "<wsse:Username>admin</wsse:Username>")
	assert.Contains(t, str, "PasswordText")
	assert.Contains(t, str, "<wsse:Nonce")
	assert.Contains(t, str, "<wsu:Created>")
}

func TestExtractJSONPath(t *testing.T) {
	tests := []struct {
		json     string
		path     string
		expected string
	}{
		{`{"access_token":"abc123"}`, "access_token", "abc123"},
		{`{"data":{"token":"xyz"}}`, "data.token", "xyz"},
		{`{"value":42}`, "value", "42"},
		{`{}`, "missing", ""},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.expected, extractJSONPath(tt.json, tt.path), "path: %s", tt.path)
	}
}

func TestExtractXMLTag(t *testing.T) {
	xml := `<soap:Envelope><soap:Body><result>OK</result></soap:Body></soap:Envelope>`
	assert.Equal(t, "OK", extractXMLTag(xml, "result"))
}

func TestWrapSOAPEnvelope(t *testing.T) {
	body := "<GetPrice><Item>Widget</Item></GetPrice>"
	wrapped := wrapSOAPEnvelope(body)
	assert.Contains(t, wrapped, "soapenv:Envelope")
	assert.Contains(t, wrapped, "soapenv:Body")
	assert.Contains(t, wrapped, body)

	// Already-wrapped body should not be double-wrapped.
	assert.Equal(t, wrapped, wrapSOAPEnvelope(wrapped))
}

func TestApplyAuth_Basic(t *testing.T) {
	req, _ := http.NewRequest("GET", "http://example.com", nil)
	cfg := &httpActionConfig{AuthType: "Basic"}
	applyAuth(req, cfg, "user", "pass")
	assert.Equal(t, "Basic "+base64.StdEncoding.EncodeToString([]byte("user:pass")), req.Header.Get("Authorization"))
}

func TestApplyAuth_Bearer(t *testing.T) {
	req, _ := http.NewRequest("GET", "http://example.com", nil)
	cfg := &httpActionConfig{AuthType: "Bearer"}
	applyAuth(req, cfg, "", "mytoken")
	assert.Equal(t, "Bearer mytoken", req.Header.Get("Authorization"))
}

func TestApplyAuth_Simple(t *testing.T) {
	req, _ := http.NewRequest("GET", "http://example.com", nil)
	cfg := &httpActionConfig{AuthType: "Simple", AuthToken: "X-Api-Key=abc123"}
	applyAuth(req, cfg, "", "")
	assert.Equal(t, "abc123", req.Header.Get("X-Api-Key"))
}

func TestApplyCustomHeaders(t *testing.T) {
	req, _ := http.NewRequest("GET", "http://example.com", nil)
	applyCustomHeaders(req, "Content-Type=application/xml; Accept=text/plain")
	assert.Equal(t, "application/xml", req.Header.Get("Content-Type"))
	assert.Equal(t, "text/plain", req.Header.Get("Accept"))
}

// ---- Schema derivation tests ----

func TestSchemaFromClientPrefix(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"acme-corp", "acme"},
		{"foo.bar", "foo_bar"},
		{"MYORG", "myorg"},
		{"senior.acme", "senior_acme"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.expected, schemaFromClientPrefix(tt.input))
	}
}

// ---- Registry test ----

func TestRegisterAll(t *testing.T) {
	r := executor.NewActionRegistry()
	RegisterAll(r)
	assert.Greater(t, r.Len(), 50, "should have registered 50+ native actions")

	// Spot-check some action types.
	assert.NotNil(t, r.Lookup(ActionPrefix+"LabelAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"StringReplaceAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"CreateEmptyListAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"DateNowAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"CreateRandomUUID"))

	// Java-only actions should NOT be registered.
	assert.Nil(t, r.Lookup(ActionPrefix+"IfAction"))
	assert.Nil(t, r.Lookup(ActionPrefix+"ExecuteJavaAction"))
}

func TestRegisterWithDeps(t *testing.T) {
	r := executor.NewActionRegistry()
	RegisterAll(r)
	countBefore := r.Len()

	deps := &Deps{
		ParameterRepo:  &mockParameterRepo{params: map[string]*domain.Parameter{}},
		SequenceRepo:   &mockSequenceRepo{values: map[string]int64{}},
		FromToRepo:     newTestFromToRepo(),
		CredentialRepo: &mockCredentialRepo{creds: map[string]*domain.Credential{}},
		DBConnector:    &mockDBConnector{},
		CryptoPasswd:   "test",
		DefaultSchema:  "public",
	}
	RegisterWithDeps(r, deps)

	// Should have 20 more actions: 2 parameter + 1 sequence + 7 fromto + 6 HTTP + 4 DB.
	assert.Equal(t, countBefore+20, r.Len())

	// Spot-check.
	assert.NotNil(t, r.Lookup(ActionPrefix+"ParameterAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"ParameterCollectionAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"GetNextValueFromSequenceAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"FromToAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"FromToByValueAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"ListFromToByValueAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"GetFromToCollectionAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"FromToCollectionsAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"CreateOrReplaceStringToFromToAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"RemoveStringFromToAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"WebServiceRestAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"WebServiceSoapAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"GetOAuthTokenAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"GetImageFromUrl"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"HeaderOasisSoapAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"ExecuteQueryDatabaseAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"ExecuteQuerySingleLineDatabaseAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"ExecuteTransactionQueryDatabaseAction"))
	assert.NotNil(t, r.Lookup(ActionPrefix+"ExecuteTransactionQueryDatabaseAndReturnIdAction"))
}

// ---- Mock DatabaseConnector -------------------------------------------------

type mockDBConnector struct {
	queryResult []map[string]any
	execResult  int64
	keysResult  map[string]any
	err         error
}

func (m *mockDBConnector) Query(ctx context.Context, clientPrefix, tenant, sql string) ([]map[string]any, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.queryResult, nil
}

func (m *mockDBConnector) Exec(ctx context.Context, clientPrefix, tenant, sql string) (int64, error) {
	if m.err != nil {
		return 0, m.err
	}
	return m.execResult, nil
}

func (m *mockDBConnector) ExecReturningKeys(ctx context.Context, clientPrefix, tenant, sql string) (map[string]any, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.keysResult, nil
}

// ---- Database Action Tests --------------------------------------------------

func TestExecuteQueryDatabaseAction(t *testing.T) {
	mockRows := []map[string]any{
		{"id": 1, "name": "alice"},
		{"id": 2, "name": "bob"},
	}
	deps := &Deps{
		DBConnector:   &mockDBConnector{queryResult: mockRows},
		DefaultSchema: "public",
	}
	a := &executeQueryDatabaseAction{deps: deps}
	execCtx := executor.ExecutionContext{"client": "e2etest"}

	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"tenant": "mydb",
		"query":  "SELECT id, name FROM users",
	}), execCtx)
	require.NoError(t, err)
	rows, ok := out.([]map[string]any)
	require.True(t, ok)
	assert.Len(t, rows, 2)
	assert.Equal(t, 1, rows[0]["id"])
	assert.Equal(t, "bob", rows[1]["name"])
}

func TestExecuteQueryDatabaseAction_RejectsDML(t *testing.T) {
	deps := &Deps{
		DBConnector:   &mockDBConnector{},
		DefaultSchema: "public",
	}
	a := &executeQueryDatabaseAction{deps: deps}
	execCtx := executor.ExecutionContext{"client": "e2etest"}

	_, err := a.Execute(context.Background(), cfg(map[string]any{
		"tenant": "mydb",
		"query":  "INSERT INTO users (name) VALUES ('test')",
	}), execCtx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not permitted")
}

func TestExecuteQueryDatabaseAction_MissingTenant(t *testing.T) {
	deps := &Deps{
		DBConnector:   &mockDBConnector{},
		DefaultSchema: "public",
	}
	a := &executeQueryDatabaseAction{deps: deps}
	execCtx := executor.ExecutionContext{"client": "e2etest"}

	_, err := a.Execute(context.Background(), cfg(map[string]any{
		"tenant": "",
		"query":  "SELECT 1",
	}), execCtx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Database not set")
}

func TestExecuteQuerySingleLineDatabaseAction(t *testing.T) {
	mockRows := []map[string]any{
		{"id": 1, "name": "alice"},
		{"id": 2, "name": "bob"},
	}
	deps := &Deps{
		DBConnector:   &mockDBConnector{queryResult: mockRows},
		DefaultSchema: "public",
	}
	a := &executeQuerySingleLineDatabaseAction{deps: deps}
	execCtx := executor.ExecutionContext{"client": "e2etest"}

	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"tenant": "mydb",
		"query":  "SELECT id, name FROM users LIMIT 1",
	}), execCtx)
	require.NoError(t, err)
	row, ok := out.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, 1, row["id"])
	assert.Equal(t, "alice", row["name"])
}

func TestExecuteQuerySingleLineDatabaseAction_Empty(t *testing.T) {
	deps := &Deps{
		DBConnector:   &mockDBConnector{queryResult: []map[string]any{}},
		DefaultSchema: "public",
	}
	a := &executeQuerySingleLineDatabaseAction{deps: deps}
	execCtx := executor.ExecutionContext{"client": "e2etest"}

	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"tenant": "mydb",
		"query":  "SELECT id FROM users WHERE 1=0",
	}), execCtx)
	require.NoError(t, err)
	assert.Nil(t, out)
}

func TestExecuteTransactionQueryDatabaseAction(t *testing.T) {
	deps := &Deps{
		DBConnector:   &mockDBConnector{execResult: 3},
		DefaultSchema: "public",
	}
	a := &executeTransactionQueryDatabaseAction{deps: deps}
	execCtx := executor.ExecutionContext{"client": "e2etest"}

	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"tenant": "mydb",
		"query":  "UPDATE users SET active = true WHERE status = 'pending'",
	}), execCtx)
	require.NoError(t, err)
	assert.Equal(t, int64(3), out)
}

func TestExecuteTransactionQueryDatabaseAction_RejectsSelect(t *testing.T) {
	deps := &Deps{
		DBConnector:   &mockDBConnector{},
		DefaultSchema: "public",
	}
	a := &executeTransactionQueryDatabaseAction{deps: deps}
	execCtx := executor.ExecutionContext{"client": "e2etest"}

	_, err := a.Execute(context.Background(), cfg(map[string]any{
		"tenant": "mydb",
		"query":  "SELECT * FROM users",
	}), execCtx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not permitted")
}

func TestExecuteTransactionQueryDatabaseAndReturnIdAction(t *testing.T) {
	keys := map[string]any{"id": int64(42)}
	deps := &Deps{
		DBConnector:   &mockDBConnector{keysResult: keys},
		DefaultSchema: "public",
	}
	a := &executeTransactionQueryDatabaseAndReturnIdAction{deps: deps}
	execCtx := executor.ExecutionContext{"client": "e2etest"}

	out, err := a.Execute(context.Background(), cfg(map[string]any{
		"tenant": "mydb",
		"query":  "INSERT INTO users (name) VALUES ('alice')",
	}), execCtx)
	require.NoError(t, err)
	result, ok := out.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, int64(42), result["id"])
}

func TestSQLGuards(t *testing.T) {
	tests := []struct {
		sql   string
		isDML bool
		isSel bool
	}{
		{"SELECT * FROM t", false, true},
		{"select * from t", false, true},
		{"  SELECT * FROM t", false, true},
		{"WITH cte AS (SELECT 1) SELECT * FROM cte", false, true},
		{"INSERT INTO t VALUES (1)", true, false},
		{"  insert into t values (1)", true, false},
		{"UPDATE t SET x = 1", true, false},
		{"DELETE FROM t WHERE id = 1", true, false},
		{"MERGE INTO t USING ...", true, false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.isDML, isDMLStatement(tt.sql), "isDML(%q)", tt.sql)
		assert.Equal(t, tt.isSel, isSelectStatement(tt.sql), "isSelect(%q)", tt.sql)
	}
}
