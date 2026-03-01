package domain

import (
	"context"
	"encoding/json"
	"time"
)

// ---- Workflow types --------------------------------------------------------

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

// Workflow is the live/main version of a workflow, including operational columns.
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
	LogLevel                             LogLevel        `json:"loglevel"`
	LastModifiedBy                       string          `json:"lastmodifiedby"`
	CreatedAt                            time.Time       `json:"createdat"`
	LastModified                         time.Time       `json:"lastmodified"`
	KeyValues                            []KeyValue      `json:"keyValues,omitempty"`
}

// WorkflowStaging is the editable draft — definition columns only, no operational columns.
type WorkflowStaging struct {
	WorkflowName        string          `json:"workflowname"`
	ClientPrefix        string          `json:"clientprefix"`
	IntegrationType     IntegrationType `json:"integrationtype"`
	StarterAction       json.RawMessage `json:"starteraction"`
	URLReintegrate      string          `json:"urlreintegrate"`
	Active              ActiveStatus    `json:"active"`
	WorkflowDescription string          `json:"workflowdescription"`
	RoutingKey          string          `json:"routingkey"`
	Timeout             int             `json:"timeout"`
	Multithread         int             `json:"multithread"`
	LogLevel            LogLevel        `json:"loglevel"`
	LastModifiedBy      string          `json:"lastmodifiedby"`
	CreatedAt           time.Time       `json:"createdat"`
	LastModified        time.Time       `json:"lastmodified"`
	KeyValues           []KeyValue      `json:"keyValues,omitempty"`
}

// WorkflowHistoric is a versioned snapshot stored in workflow_historic.
type WorkflowHistoric struct {
	ID                  int64           `json:"id"` // auto-increment PK used for rollback
	WorkflowName        string          `json:"workflowname"`
	ClientPrefix        string          `json:"clientprefix"`
	IntegrationType     IntegrationType `json:"integrationtype"`
	StarterAction       json.RawMessage `json:"starteraction"`
	URLReintegrate      string          `json:"urlreintegrate"`
	Active              ActiveStatus    `json:"active"`
	WorkflowDescription string          `json:"workflowdescription"`
	RoutingKey          string          `json:"routingkey"`
	Timeout             int             `json:"timeout"`
	Multithread         int             `json:"multithread"`
	LogLevel            LogLevel        `json:"loglevel"`
	LastModifiedBy      string          `json:"lastmodifiedby"`
	CreatedAt           time.Time       `json:"createdat"`
	LastModified        time.Time       `json:"lastmodified"`
}

// WorkflowDefinition carries the definition columns used by the VersionStore interface.
type WorkflowDefinition struct {
	WorkflowName        string          `json:"workflowname"`
	ClientPrefix        string          `json:"clientprefix"`
	IntegrationType     IntegrationType `json:"integrationtype"`
	StarterAction       json.RawMessage `json:"starteraction"`
	URLReintegrate      string          `json:"urlreintegrate"`
	Active              ActiveStatus    `json:"active"`
	WorkflowDescription string          `json:"workflowdescription"`
	RoutingKey          string          `json:"routingkey"`
	Timeout             int             `json:"timeout"`
	Multithread         int             `json:"multithread"`
	LogLevel            LogLevel        `json:"loglevel"`
	LastModifiedBy      string          `json:"lastmodifiedby"`
	CreatedAt           time.Time       `json:"createdat"`
	LastModified        time.Time       `json:"lastmodified"`
}

// DefaultTimeout is 4 hours in seconds — applied when Timeout is 0 or negative.
const DefaultTimeout = 14400

// DefaultRoutingKey is the default AMQP/pool routing key.
const DefaultRoutingKey = "community"

// ApplyDefaults fills in sensible defaults for a Workflow.
func ApplyWorkflowDefaults(w *Workflow) {
	if w.RoutingKey == "" {
		w.RoutingKey = DefaultRoutingKey
	}
	if w.Timeout <= 0 {
		w.Timeout = DefaultTimeout
	}
	if w.Multithread < 1 {
		w.Multithread = 1
	}
}

// ApplyStagingDefaults fills in sensible defaults for a WorkflowStaging.
func ApplyStagingDefaults(w *WorkflowStaging) {
	if w.RoutingKey == "" {
		w.RoutingKey = DefaultRoutingKey
	}
	if w.Timeout <= 0 {
		w.Timeout = DefaultTimeout
	}
	if w.Multithread < 1 {
		w.Multithread = 1
	}
}

// ---- KeyValue --------------------------------------------------------------

type KeyValue struct {
	ClientPrefix   string    `json:"clientPrefix"`
	Key            string    `json:"key"`
	Value          string    `json:"value"`
	CreatedAt      time.Time `json:"createdAt"`
	LastModified   time.Time `json:"lastModified"`
	LastModifiedBy string    `json:"lastModifiedBy"`
}

// ---- Credential ------------------------------------------------------------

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
	Password       string         `json:"password"` // encrypted at rest; blanked in public reads
	Type           CredentialType `json:"type"`
	ClientPrefix   string         `json:"clientPrefix"`
	CreatedAt      time.Time      `json:"createdAt"`
	LastModified   time.Time      `json:"lastModified"`
	LastModifiedBy string         `json:"lastModifiedBy"`
}

// ---- Parameter -------------------------------------------------------------

type Parameter struct {
	Name           string    `json:"parameterName"`
	Value          string    `json:"parameterValue"` // encrypted at rest; decrypted on internal reads
	Description    string    `json:"parameterDescription"`
	ClientPrefix   string    `json:"clientPrefix"`
	CreatedAt      time.Time `json:"createdAt"`
	LastModified   time.Time `json:"lastModified"`
	LastModifiedBy string    `json:"lastModifiedBy"`
}

// ---- FromTo ----------------------------------------------------------------

type FromTo struct {
	Collection     string    `json:"collection"` // always stored UPPERCASE
	From           string    `json:"from"`       // Base64 encoded in HTTP layer only
	To             string    `json:"to"`
	ClientPrefix   string    `json:"clientPrefix"`
	CreatedAt      time.Time `json:"createdAt"`
	LastModified   time.Time `json:"lastModified"`
	LastModifiedBy string    `json:"lastModifiedBy"`
}

// ---- Sequence --------------------------------------------------------------

type Sequence struct {
	Identifier     string    `json:"identifier"`
	ClientPrefix   string    `json:"clientPrefix"`
	Value          int64     `json:"value"`
	CreatedAt      time.Time `json:"createdAt"`
	LastModified   time.Time `json:"lastModified"`
	LastModifiedBy string    `json:"lastModifiedBy"`
}

// ---- Client (tenant) -------------------------------------------------------

type Client struct {
	URLPrefix string    `json:"urlPrefix"`
	Active    string    `json:"active"`   // 'S'/'N'
	Platform  string    `json:"platform"` // 'S' = multi-tenant server mode enabled
	CutDate   time.Time `json:"cutdate"`  // activation date; must be in the past for scheduling
}

// ---- DatabaseConfig (cruddatabase) -----------------------------------------

// DriverClassname identifies the database driver for a DataSource configuration.
type DriverClassname string

const (
	DriverPostgres    DriverClassname = "Postgres"
	DriverPostgresSSL DriverClassname = "PostgresSSL"
	DriverMySQL       DriverClassname = "MySql"
	DriverSQLServer   DriverClassname = "SQLServer"
	DriverOracle      DriverClassname = "Oracle"
)

// ValidDriverClassnames is the set of all supported driver classnames.
var ValidDriverClassnames = []DriverClassname{
	DriverPostgres, DriverPostgresSSL, DriverMySQL, DriverSQLServer, DriverOracle,
}

// IsValidDriverClassname checks if the given string is a valid driver classname.
func IsValidDriverClassname(s string) bool {
	for _, d := range ValidDriverClassnames {
		if string(d) == s {
			return true
		}
	}
	return false
}

// DatabaseConfig is a named external database connection configuration.
// The `tenant` field is the DataSource name (NOT the same as clientPrefix).
type DatabaseConfig struct {
	Tenant         string          `json:"tenant"`
	ClientPrefix   string          `json:"clientPrefix"`
	Classname      DriverClassname `json:"classname"`
	URLConnection  string          `json:"urlConnection"` // encrypted at rest
	CredentialName string          `json:"credentialName"`
	Active         ActiveStatus    `json:"active"`
	CreatedAt      time.Time       `json:"createdAt"`
	LastModified   time.Time       `json:"lastModified"`
	LastModifiedBy string          `json:"lastModifiedBy"`
}

// ---- AIConfig --------------------------------------------------------------

type AIProvider string

const (
	AIProviderOpenAI            AIProvider = "OpenAI"
	AIProviderAnthropic         AIProvider = "Anthropic"
	AIProviderAzure             AIProvider = "Azure"
	AIProviderGoogle            AIProvider = "Google"
	AIProviderAWS               AIProvider = "AWS"
	AIProviderGroq              AIProvider = "Groq"
	AIProviderMistral           AIProvider = "Mistral"
	AIProviderHuggingFaceOllama AIProvider = "HuggingFaceOllama"
	AIProviderSambanova         AIProvider = "Sambanova"
	AIProviderWatsonx           AIProvider = "Watsonx"
	AIProviderDeepSeek          AIProvider = "DeepSeek"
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

// ---- Monitoring ------------------------------------------------------------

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
	LogLevelDebug   LogLevel = "DEBUG"
	LogLevelInfo    LogLevel = "INFO"
	LogLevelWarn    LogLevel = "WARN"
	LogLevelError   LogLevel = "ERROR"
	LogLevelFatal   LogLevel = "FATAL"
	LogLevelInherit LogLevel = "INHERIT"
)

// MonitoringProcess is one record per workflow execution.
// ID format: "{TYPE}_{yyyy-MM-dd_HH-mm-ss}.{nanos}"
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

// MonitoringLine is a single log line within an execution.
type MonitoringLine struct {
	ID                  int64          `json:"id"`
	Timestamp           time.Time      `json:"timestamp"`
	Level               LogLevel       `json:"level"`
	Message             string         `json:"msg"` // max 8000 bytes
	HasDetails          bool           `json:"hasDetails"`
	Details             map[string]any `json:"details,omitempty"`
	IDToReintegrate     string         `json:"idToReintegrate,omitempty"`
	ClientPrefix        string         `json:"clientPrefix"`
	MonitoringProcessID string         `json:"monitoringProcessId"`
	ActionName          string         `json:"actionName,omitempty"`
	ActionType          string         `json:"actionType,omitempty"`
}

// MonitoringLineDetails stores the large details blob separately.
type MonitoringLineDetails struct {
	LineID  int64          `json:"lineId"`
	Details map[string]any `json:"details"`
}

// MaxMessageBytes is the per-line message truncation limit.
const MaxMessageBytes = 8000

// MaxDebugBytesPerExecution is the total DEBUG bytes cap per execution (5 MB).
const MaxDebugBytesPerExecution = 5_000_000

// ---- Compile validation ----------------------------------------------------

type CompileSeverity string

const (
	CompileSeverityInfo     CompileSeverity = "INFO"
	CompileSeverityAlert    CompileSeverity = "ALERT"
	CompileSeverityError    CompileSeverity = "ERROR"
	CompileSeverityCritical CompileSeverity = "CRITICAL"
)

type CompileMessage struct {
	Severity   CompileSeverity `json:"severity"`
	ActionName string          `json:"actionName"`
	Message    string          `json:"message"`
}

// ---- Executor registry -----------------------------------------------------

type ExecutorStatus string

const (
	ExecutorStatusHealthy   ExecutorStatus = "HEALTHY"
	ExecutorStatusDegraded  ExecutorStatus = "DEGRADED"
	ExecutorStatusUnhealthy ExecutorStatus = "UNHEALTHY"
)

type ExecutorPool struct {
	PoolName    string    `json:"poolName"`
	PoolDNSName string    `json:"poolDnsName"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
}

type ExecutorRegistry struct {
	ID               string         `json:"id"`
	Address          string         `json:"address"` // gRPC host:port
	PoolName         string         `json:"poolName"`
	Status           ExecutorStatus `json:"status"`
	LastSeen         *time.Time     `json:"lastSeen"`
	RegisteredAt     time.Time      `json:"registeredAt"`
	CPUPercent       float64        `json:"cpuPercent"`
	MemoryUsedBytes  int64          `json:"memoryUsedBytes"`
	MemoryLimitBytes int64          `json:"memoryLimitBytes"`
	JVMHeapUsed      int64          `json:"jvmHeapUsed"`
	JVMHeapMax       int64          `json:"jvmHeapMax"`
	ThreadCount      int            `json:"threadCount"`
	MetricsUpdatedAt *time.Time     `json:"metricsUpdatedAt"`
}

type ExecutorTenantPool struct {
	ClientPrefix string `json:"clientPrefix"`
	PoolName     string `json:"poolName"`
}

// ---- VersionStore types ----------------------------------------------------

type VersionMeta struct {
	ModifiedBy  string
	Description string
	ModifiedAt  time.Time
}

type VersionSummary struct {
	ID          string    `json:"id"`
	ModifiedBy  string    `json:"modifiedBy"`
	Description string    `json:"description"`
	ModifiedAt  time.Time `json:"modifiedAt"`
}

// ---- Flow control signals (used by executor) --------------------------------

// ReturnSignal signals that execution should end and return Value as result.
type ReturnSignal struct{ Value any }

func (r *ReturnSignal) Error() string { return "RETURN" }

// GoToSignal signals a jump to the named Target action in the chain.
type GoToSignal struct {
	Target     string
	LastReturn any
}

func (g *GoToSignal) Error() string { return "GOTO:" + g.Target }

// ContinueSignal is the loop-continue signal inside ForAction/ForMapAction.
type ContinueSignal struct{}

func (c *ContinueSignal) Error() string { return "CONTINUE" }

// BreakSignal is the loop-break signal inside ForAction/ForMapAction.
type BreakSignal struct{}

func (b *BreakSignal) Error() string { return "BREAK" }

// ValidationErrorSignal aborts the chain with a specific HTTP status.
type ValidationErrorSignal struct {
	Status    int
	Message   string
	APIFormat bool
}

func (v *ValidationErrorSignal) Error() string { return v.Message }

// CancelledSignal aborts the chain because execution was cancelled (HTTP 499).
type CancelledSignal struct{}

func (c *CancelledSignal) Error() string { return "CANCELLED" }

// ActionError wraps an unexpected action failure with execution context.
type ActionError struct {
	ActionName   string
	WorkflowName string
	LogID        string
	ClientPrefix string
	Cause        error
}

func (a *ActionError) Error() string {
	if a.Cause != nil {
		return a.Cause.Error()
	}
	return "action error in " + a.ActionName
}

func (a *ActionError) Unwrap() error { return a.Cause }

// ---- Dashboard -------------------------------------------------------------

type DashboardExecution struct {
	ClientPrefix        string            `json:"clientPrefix"`
	WorkflowName        string            `json:"workflowName"`
	ProcessType         string            `json:"processType"`
	LastExecutionStart  *time.Time        `json:"lastExecutionStart"`
	LastExecutionEnd    *time.Time        `json:"lastExecutionEnd"`
	LastExecutionStatus *MonitoringStatus `json:"lastExecutionStatus"`
	RunningCount        int               `json:"runningCount"`
}

// ---- Execution queue -------------------------------------------------------

type QueueStatus string

const (
	QueueStatusPending QueueStatus = "PENDING"
	QueueStatusRunning QueueStatus = "RUNNING"
	QueueStatusDone    QueueStatus = "DONE"
	QueueStatusFailed  QueueStatus = "FAILED"
)

type ExecutionQueueItem struct {
	ID              int64           `json:"id"`
	ClientPrefix    string          `json:"clientPrefix"`
	WorkflowName    string          `json:"workflowName"`
	IntegrationType IntegrationType `json:"integrationType"`
	Payload         json.RawMessage `json:"payload"` // serialized ExecutionContext seed
	PoolName        string          `json:"poolName"`
	Status          QueueStatus     `json:"status"`
	Attempts        int             `json:"attempts"`
	MaxAttempts     int             `json:"maxAttempts"`
	ScheduledAt     time.Time       `json:"scheduledAt"`
	ClaimedAt       *time.Time      `json:"claimedAt"`
	ClaimedBy       string          `json:"claimedBy"`
	CompletedAt     *time.Time      `json:"completedAt"`
	CreatedAt       time.Time       `json:"createdAt"`
}

// ---- VersionStore interface -------------------------------------------------

// VersionStore persists snapshots of workflow definitions.
// Phase 1: DBVersionStore (writes to workflow_historic).
// Future: GitVersionStore (commits JSON to a Git repo).
type VersionStore interface {
	// SaveVersion saves a definition snapshot and returns an opaque version ID.
	// For DBVersionStore the ID is the stringified bigint PK.
	SaveVersion(ctx context.Context, schema, clientPrefix, workflowName string, def WorkflowDefinition, meta VersionMeta) (string, error)

	// ListVersions returns version summaries, newest first.
	ListVersions(ctx context.Context, schema, clientPrefix, workflowName string) ([]VersionSummary, error)

	// GetVersion returns a single version by its opaque ID.
	GetVersion(ctx context.Context, schema, clientPrefix, workflowName, versionID string) (*WorkflowDefinition, error)
}

// ---- Job schedule ----------------------------------------------------------

type JobSchedule struct {
	ID             string     `json:"id"`
	ClientPrefix   string     `json:"clientPrefix"`
	WorkflowName   string     `json:"workflowName"`
	CronExpression string     `json:"cronExpression"`
	PoolName       string     `json:"poolName"`
	Timeout        int        `json:"timeout"`
	Multithread    int        `json:"multithread"`
	Active         bool       `json:"active"`
	NextRunAt      *time.Time `json:"nextRunAt"`
	LastRunAt      *time.Time `json:"lastRunAt"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}
