# Development Guide — Domain Types

All domain types are pure Go structs in `internal/domain/domain.go`.
No DB tags, no HTTP tags on domain types. JSON tags are allowed where needed to match the Java/API naming convention.

---

## Workflow

```go
type IntegrationType string
const (
    IntegrationTypeREST   IntegrationType = "REST"
    IntegrationTypeJOB    IntegrationType = "JOB"
    IntegrationTypeSOCKET IntegrationType = "SOCKET"
)

type ActiveStatus string
const (
    ActiveStatusYes ActiveStatus = "S"
    ActiveStatusNo  ActiveStatus = "N"
)

type Workflow struct {
    WorkflowName                         string          `json:"workflowname"`
    ClientPrefix                         string          `json:"clientprefix"`
    IntegrationType                      IntegrationType `json:"integrationtype"`
    StarterAction                        json.RawMessage `json:"starteraction"`
    URLReintegrate                       string          `json:"urlreintegrate"`
    Active                               ActiveStatus    `json:"active"`
    WorkflowDescription                  string          `json:"workflowdescription"`
    MaxFailuresBeforeDeactivation        int             `json:"maxfailuresbeforedeactivation"`
    EmailsToNotifyAfterFailure           string          `json:"emailstonotifyafterfailure"`
    PendingNotificationAboutDeactivation bool            `json:"pendingnotificationaboutdeactivation"`
    PendingJobSchedulingRemoval          bool            `json:"pendingjobschedulingremoval"`
    ConsecutiveFailureCount              int             `json:"consecutivefailurecount"`
    RoutingKey                           string          `json:"routingkey"`
    Timeout                              int             `json:"timeout"`
    Multithread                          int             `json:"multithread"`
    LastModifiedBy                       string          `json:"lastmodifiedby"`
    CreatedAt                            time.Time       `json:"createdat"`
    LastModified                         time.Time       `json:"lastmodified"`
    KeyValues                            []KeyValue      `json:"keyValues,omitempty"`
}

// WorkflowStaging is the editable draft. Identical structure to Workflow
// but stored in workflow_staging table and lacks operational columns.
type WorkflowStaging struct { /* same definition columns only */ }

// WorkflowHistoric is a versioned snapshot from workflow_historic.
type WorkflowHistoric struct {
    ID int64 `json:"id"` // auto-increment PK, used for rollback
    // ... all staging columns
}
```

**Defaults:**
- `RoutingKey`: if empty or null → `"community"`
- `Timeout`: if 0 or null → `14400` (4 hours) — **no unlimited executions**
- `Multithread`: minimum `1`

---

## Credential

```go
type CredentialType string
const (
    CredentialTypeBasic            CredentialType = "BASIC"
    CredentialTypeBearer           CredentialType = "BEARER"
    CredentialTypeDatabase         CredentialType = "DATABASE"
    CredentialTypeEmail            CredentialType = "EMAIL"
    CredentialTypeShare            CredentialType = "SHARE"
    CredentialTypeAuthenticationWS CredentialType = "AUTHENTICATION_WS"
    CredentialTypeAuthorizationWS  CredentialType = "AUTHORIZATION_WS"
)

type Credential struct {
    Name           string         `json:"credentialName"`
    Username       string         `json:"username"`
    Password       string         `json:"password"` // encrypted at rest, blanked in public reads
    Type           CredentialType `json:"type"`
    ClientPrefix   string         `json:"clientPrefix"`
    CreatedAt      time.Time      `json:"createdAt"`
    LastModified   time.Time      `json:"lastModified"`
    LastModifiedBy string         `json:"lastModifiedBy"`
}
```

---

## Parameter

```go
type Parameter struct {
    Name           string    `json:"parameterName"`
    Value          string    `json:"parameterValue"` // encrypted at rest
    Description    string    `json:"parameterDescription"`
    ClientPrefix   string    `json:"clientPrefix"`
    CreatedAt      time.Time `json:"createdAt"`
    LastModified   time.Time `json:"lastModified"`
    LastModifiedBy string    `json:"lastModifiedBy"`
}
```

---

## KeyValue

```go
type KeyValue struct {
    ClientPrefix   string    `json:"clientPrefix"`
    Key            string    `json:"key"`
    Value          string    `json:"value"`
    CreatedAt      time.Time `json:"createdAt"`
    LastModified   time.Time `json:"lastModified"`
    LastModifiedBy string    `json:"lastModifiedBy"`
}
```

---

## FromTo

```go
type FromTo struct {
    Collection     string    `json:"collection"` // always stored UPPERCASE
    From           string    `json:"from"`       // URL-encoded as Base64 in HTTP layer
    To             string    `json:"to"`
    ClientPrefix   string    `json:"clientPrefix"`
    CreatedAt      time.Time `json:"createdAt"`
    LastModified   time.Time `json:"lastModified"`
    LastModifiedBy string    `json:"lastModifiedBy"`
}
```

---

## Sequence

```go
type Sequence struct {
    Identifier     string    `json:"identifier"`
    ClientPrefix   string    `json:"clientPrefix"`
    Value          int64     `json:"value"`
    CreatedAt      time.Time `json:"createdAt"`
    LastModified   time.Time `json:"lastModified"`
    LastModifiedBy string    `json:"lastModifiedBy"`
}
```

---

## Client (tenant)

```go
type Client struct {
    URLPrefix string    `json:"urlPrefix"`
    Active    string    `json:"active"`   // 'S'/'N'
    Platform  string    `json:"platform"` // 'S' = multi-tenant server mode enabled
    CutDate   time.Time `json:"cutdate"`  // activation date, must be in the past
    // additional fields as needed
}
```

---

## AIConfig

```go
type AIProvider string
const (
    AIProviderOpenAI             AIProvider = "OpenAI"
    AIProviderAnthropic          AIProvider = "Anthropic"
    AIProviderAzure              AIProvider = "Azure"
    AIProviderGoogle             AIProvider = "Google"
    AIProviderAWS                AIProvider = "AWS"
    AIProviderGroq               AIProvider = "Groq"
    AIProviderMistral            AIProvider = "Mistral"
    AIProviderHuggingFaceOllama  AIProvider = "HuggingFaceOllama"
    AIProviderSambanova          AIProvider = "Sambanova"
    AIProviderWatsonx            AIProvider = "Watsonx"
    AIProviderDeepSeek           AIProvider = "DeepSeek"
)

type AIConfig struct {
    ID             int64      `json:"id"`
    ClientPrefix   string     `json:"clientPrefix"`
    Provider       AIProvider `json:"provider"`
    Name           string     `json:"name"`
    HashKey        string     `json:"hashkey"`
    Active         bool       `json:"active"`
    JSON           string     `json:"json"`
    CreatedAt      time.Time  `json:"createdAt"`
    LastModified   time.Time  `json:"lastModified"`
    LastModifiedBy string     `json:"lastModifiedBy"`
}
```

---

## Monitoring

```go
type MonitoringStatus string
const (
    MonitoringStatusRunning   MonitoringStatus = "RUNNING"
    MonitoringStatusFatal     MonitoringStatus = "FATAL"
    MonitoringStatusSuccess   MonitoringStatus = "SUCCESS"
    MonitoringStatusError     MonitoringStatus = "ERROR"
    MonitoringStatusCancelled MonitoringStatus = "CANCELLED"
    MonitoringStatusTimeout   MonitoringStatus = "TIMEOUT"
)

type LogLevel string
const (
    LogLevelDebug LogLevel = "DEBUG"
    LogLevelInfo  LogLevel = "INFO"
    LogLevelWarn  LogLevel = "WARN"
    LogLevelError LogLevel = "ERROR"
    LogLevelFatal LogLevel = "FATAL"
)

type MonitoringProcess struct {
    MonitoringProcessID   string           `json:"monitoringProcessId"`
    ProcessType           string           `json:"processType"`
    IntegrationIdentifier string           `json:"integrationIdentifier"`
    ResultStatus          MonitoringStatus `json:"resultStatus"`
    StartDateTime         time.Time        `json:"startDateTime"`
    EndDateTime           *time.Time       `json:"endDateTime"`
    IsJob                 bool             `json:"job"`
    ClientPrefix          string           `json:"clientPrefix"`
    TotalBytes            int64            `json:"totalBytes"`
    Lines                 []MonitoringLine `json:"lines,omitempty"`
}

type MonitoringLine struct {
    ID                  int64          `json:"id"`
    Timestamp           string         `json:"timestamp"`
    Level               LogLevel       `json:"level"`
    Message             string         `json:"msg"`       // max 8000 bytes
    Details             map[string]any `json:"details,omitempty"`
    HasDetails          bool           `json:"hasDetails"`
    IDToReintegrate     string         `json:"idToReintegrate,omitempty"`
    ClientPrefix        string         `json:"clientPrefix"`
    MonitoringProcessID string         `json:"monitoringProcessId"`
}
```

**MonitoringProcess ID format:** `"{EXECUTION_TYPE}_{yyyy-MM-dd_HH-mm-ss}.{nanos}"`

**Log limits:**
- Per-line message: 8,000 bytes (truncate with `"...[truncated]"` suffix)
- Per-execution DEBUG total: 5,000,000 bytes (5 MB)
