# Integration Platform — Rewrite Specification

## Context & Goal

Go rewrite of an integration middleware. **Workflows written in Java (action chains) must continue to work unchanged.** Go owns orchestration, HTTP handling, config, and execution lifecycle; Java executor owns action logic.

---

## Workflow Model

### Top-Level Fields

| Field | Type | Description |
|---|---|---|
| `workflowname` | string | Unique identifier within a tenant |
| `integrationtype` | string | `REST` (HTTP trigger) or `JOB` (CRON trigger) |
| `starteraction` | JSON | Serialized action chain linked list |
| `urlreintegrate` | string | URL called on execution failure (reintegration) |
| `active` | `S`/`N` | Whether the workflow is enabled |
| `clientprefix` | string | Tenant identifier |
| `workflowdescription` | string | Human-readable description |
| `maxfailuresbeforedeactivation` | int | Auto-deactivate after N consecutive failures (0 = disabled) |
| `emailstonotifyafterfailure` | string | Comma-separated emails for failure alerts |
| `pendingnotificationaboutdeactivation` | bool | Deactivation alert pending send |
| `pendingjobschedulingremoval` | bool | JOB trigger pending removal from scheduler |
| `consecutivefailurecount` | int | Current failure streak |
| `routingkey` | string | Pool name. Default `"community"` if null/empty. `"quarantine"` triggers compile ALERT. |
| `timeout` | int | Execution timeout in seconds. `0`/null → **14400 s (4 hours)** — no unlimited execution |
| `multithread` | int | Max concurrent executions (minimum 1) |
| `keyValues` | list | Arbitrary per-workflow key-value metadata. Reserved key: `"deploy_description"` |
| `diffs` | transient | Never persisted, never populated — ignore in Go rewrite |
| `idHistoric` | transient | Set when reading a historic version; used to build event `id` as `"<workflowName>.<idHistoric>"` |

### Trigger Types

**REST** — workflow mounted as an HTTP endpoint. Auth configured on `RestStarterAction`:
- `wsAuthorizationType`: `Nenhum`, `Basic`, `Bearer`
- `wsAuthorizationToken`: token for incoming request validation
- `wsAuthorizationBean`: optional custom auth class (Java side)
- `credentialName`: credential store reference (preferred over inline token)
- `restMethod`: HTTP method accepted (`POST`, `GET`, etc.)

**JOB** — CRON trigger. Managed by the built-in scheduler (no external Quartz). See DEV-WORKERS.md.

**SOCKET** — Socket trigger. Implementation deferred; document the type.

### Staging & Versioning

Every workflow has two stored versions:
- `_staging` — editable draft. All `save()` calls write here.
- `main` — live version that executes. Promoted via `applyToMain()`.

**Column split:** Staging/historic tables store only definition columns: `workflowName`, `workflowDescription`, `integrationType`, `starterAction`, `urlReintegrate`, `active`, `clientPrefix`, `routingkey`, `timeout`, `multithread`, `lastModifiedBy`, `createdAt`, `lastModified`. Operational columns (`maxfailuresbeforedeactivation`, `emailstonotifyafterfailure`, `pendingnotificationaboutdeactivation`, `pendingjobschedulingremoval`, `consecutivefailurecount`) exist only on the main table.

On first `create()`: write to both staging and main simultaneously.

`applyToMain()`: MD5 comparison before writing; excludes `lastModified`, `createdAt`, `lastModifiedBy`, `diffs`, `deploy_description` from hash. Writes current main to `workflow_historic` (auto-generated numeric `id`/`idHistoric` PK), then copies staging to main.

**Staging HTTP endpoints:**
- `POST /{clientPrefix}/workflows/apply/{workflowName}` — promote staging to main
- `GET /{clientPrefix}/workflows/historic/{workflowName}` — list historic versions
- `GET /{clientPrefix}/workflows/historic/read/{id}` — read a specific historic version
- `POST /{clientPrefix}/workflows/historic/rollback/{id}` — rollback staging to a historic version
- `POST /{clientPrefix}/workflows/{workflowName}/diff` — diff provided workflow vs current staging (MD5)
- `POST /{clientPrefix}/workflows/{workflowName}/mainDiff` — diff staging vs current main (MD5)

### Tenant (`client`) Table

JOB scheduling eligibility requires:
- `client.active = 'S'`
- `client.platform = 'S'` (multi-tenant server mode)
- `client.cutdate` is in the past

`clientPrefix` maps to the `urlPrefix` column of the `client` table.

---

## Action Chain

`starteraction` JSON is a **linked list** of action nodes:

```json
{
  "actionName": "unique-name-in-chain",
  "actionDescription": "optional human label",
  "actionType": "br.com.senior.plutaoapp.workflow.actions.SomeAction",
  "disableLogs": false,
  "disableAction": false,
  "canceled": false,
  "logLevel": "INHERIT",
  "nextAction": { ... },
  "alternativeAction": { ... }
}
```

- `actionName` — step identifier AND the context key where output is stored
- `actionType` — fully-qualified Java class name; contract between Go runtime and Java executor
- `disableAction` — if true, step is skipped (output not written to context)
- `disableLogs` — suppress log output for this step
- `canceled` — runtime flag; canceled action is skipped
- `nextAction` — next step in main chain
- `alternativeAction` — false-branch for `IfAction`, loop body for `ForAction`/`ForMapAction`, try-body for `TryCatchAction`
- `logLevel` — optional log override: `DEBUG`, `INFO`, `WARN`, `ERROR`, `INHERIT` (absent = INHERIT)

### Compile-time Validation

Every `save()` triggers `Compile()`, which walks the full chain and returns `CompileMessage` objects:

| Level | Meaning |
|---|---|
| `INFO` | Informational notice |
| `ALERT` | Warning (e.g. `"quarantine"` routing key, invalid `logLevel`) |
| `ERROR` | Non-fatal issue |
| `CRITICAL` | Blocks saving — return HTTP 400 |

Standalone endpoint: `POST /workflows/compile` — validate without saving.

### Context Map

`map[string]any` passed through every action. Each action reads prior outputs and writes its own output under its `actionName`.

**Keys injected at execution start (REST):**

| Key | Description |
|---|---|
| `body` | Raw HTTP request body. `""` for GET. On JSON parse failure, `error_stacktrace` is set but execution continues. |
| `params` | `map[string][]string` query parameters |
| `headers` | `map[string]string` all request headers |
| `method` | HTTP method string |
| `client` | Resolved `clientPrefix` |
| `nomeMetodo` | Workflow name |
| `workflow` | `*Workflow` struct |
| `lastReturn` | Updated after each action with its output |
| `error_stacktrace` | `map[string]any` with `error`, `message`, `stacktrace` on parse failure |

**Additional keys for JOB:**
- `urlReintegrate` — workflow's `urlreintegrate` field value

**Internal keys (injected but never logged/serialized):**
- `mlog`, `applicationContext`, `objectMapper`, `firstAction`

### Flow-Control Signals

| Signal / Exception | Thrown by | Go behavior |
|---|---|---|
| `ReturnActionException` | `FinalizeExecutionAction`, `ReturnValueAction` | SUCCESS; carry return object as response body |
| `GoToActionException` | `GoToAction` | Re-walk chain from named target action |
| `ContinueActionException` | `NextForExecutionObjectAction` | Loop continue in `ForAction`/`ForMapAction` |
| `BreakActionException` | `FinalizeForExecutionAction` | Loop break in `ForAction`/`ForMapAction` |
| `ValidationErrorException` | `ConditionalErrorAction`, `ValueValidationAction` | Abort; respond with exception's HTTP `status`; `apiFormat` controls envelope |
| `CanceledProcessException` | `Thread.interrupted()` or `action.canceled=true` | Abort; respond HTTP 499 |
| `ActionProcessingException` | Any unexpected action exception | Abort; respond HTTP 400 with `{actionName, workflowName, logId, clientPrefix, message}` |
| Unhandled `Throwable` | — | Re-throw → HTTP 500 |

### Token Substitution

Many action fields use `#action-name#` tokens resolved against the context:
```
"#param-url-zendesk#/api/v2/tickets/#body-ticket#"
```
Dot notation for sub-keys: `"#params.url-zendesk#"` (from `ParameterCollectionAction` output)

---

## Action Type Reference

All action classes: `br.com.senior.plutaoapp.workflow.actions.*`

**[Java only]** = requires Java executor (SpEL/BeanShell). All others CAN be reimplemented natively in Go.

### Flow Control

| Action | Key Fields | Output | Notes |
|---|---|---|---|
| `IfAction` | `condition` (SpEL) | none | **[Java only]** True→next, false→alternative |
| `ForAction` | `listObjectName`, `alternativeAction` (loop body) | none | Iterates List |
| `ForMapAction` | `mapObjectName`, `alternativeAction` (loop body) | Boolean | Iterates Map |
| `NextForExecutionObjectAction` | — | flow | `continue` inside For loop |
| `FinalizeForExecutionAction` | — | flow | `break` inside For loop |
| `TryCatchAction` | `alternativeAction` (try body) | none | Catches all errors in body |
| `GoToAction` | `sourceObject` (target actionName) | boolean | Jump to named action |
| `FinalizeExecutionAction` | `objectName` (optional) | flow | End execution, optionally return value |
| `ReturnValueAction` | `objectName` | Object | Return value without stopping chain |
| `LabelAction` | — | String | No-op jump target |
| `CommentAction` | — | String | No-op annotation |

### Conditions & Errors

| Action | Key Fields | Output | Notes |
|---|---|---|---|
| `ConditionalErrorAction` | `condition` (SpEL), `errorMessage`, `stopExecution`, `apiFormat` | String | **[Java only]** |
| `ValueValidationAction` | `targetPath`, `validation`, `parameters`, `valueIsOptional`, `fieldName`, `message`, `stopExecution`, `apiFormat` | String | |

### Expressions & Value Setting

| Action | Key Fields | Output | Notes |
|---|---|---|---|
| `SetValueExpressionAction` | `expression` (SpEL) | Object | **[Java only]** |
| `SetValueConditionAction` | `condition` (SpEL), `trueValue`, `falseValue` (context keys) | Object | **[Java only]** |
| `SetStringConditionAction` | `condition` (SpEL), `trueValue`, `falseValue` (strings) | String | **[Java only]** |
| `ReplaceValueInContextAction` | `targetPath`, `sourcePath` | String | |

### Java Execution

| Action | Key Fields | Output | Notes |
|---|---|---|---|
| `ExecuteJavaAction` | `code` (BeanShell Java source) | Object | **[Java only — cannot be reimplemented]** Full context injected as variables |

### Parameters & Config

| Action | Key Fields | Output |
|---|---|---|
| `ParameterAction` | `parameterName` | String |
| `ParameterCollectionAction` | `parameters` (Map alias→paramKey) | Map&lt;String,String&gt; |
| `GetNextValueFromSequenceAction` | `sequenceIdentifier` | String |
| `CustomStatusReturnAction` | `message`, `statusCode`, `baseMapName` | Map&lt;String,Object&gt; |
| `ReturnLogIdentifierAction` | — | String |

### HTTP / Web Services

| Action | Key Fields | Output |
|---|---|---|
| `WebServiceRestAction` | `wsUrl`, `wsMethod`, `wsAuthenticationType`, `wsAuthenticationToken`, `wsAuthenticationBean`, `credentialName`, `customHeader`, `ignoreException`, `content`, `returnEncoding`, `responseType`, `connectAndReadTimeout` (default 720000ms), `sslValidation` | JsonString |
| `WebServiceSoapAction` | Same as REST + `tagXmlFilter` | XML |
| `WebServiceSoapWithCustomHeadersAction` **[deprecated]** | Same as SOAP + `customHeaders` (key=value semicolon-separated) | XML |
| `GetOAuthTokenAction` | `wsUrl`, `wsMethod`, `ignoreException`, `credentialName`, `customHeader`, `returnEncoding`, `requestBody` (with `#CREDENTIAL_USER#`/`#CREDENTIAL_PASS#`), `wayExtractTokenFromResponse` (dot path), `connectAndReadTimeout` | JsonString |
| `GetImageFromUrl` | `stringImageUrl`, `stringImagePrefix`, `stringImageExtension`, `stringApiUrl`, `wsAuthenticationType`, `wsAuthenticationToken` | String |
| `HeaderOasisSoapAction` | `username`, `password` | String |
| `ReturnDocuSignTokenAction` | `apiUsername`, `integrationKey`, `publicKey`, `privateKey`, `production` | String |

Auth type `Simple` (for REST/SOAP): parses `wsAuthenticationToken` as `headerName=headerValue` and injects as custom header.

`sslValidation = "S"` disables hostname verification and trusts all certs.

### Database

| Action | Key Fields | Output |
|---|---|---|
| `ExecuteQueryDatabaseAction` | `tenant`, `query` | List&lt;Map&lt;String,Object&gt;&gt; |
| `ExecuteQuerySingleLineDatabaseAction` | `tenant`, `query` | Map&lt;String,Object&gt; |
| `ExecuteTransactionQueryDatabaseAction` | `tenant`, `query` | int (affected rows) |
| `ExecuteTransactionQueryDatabaseAndReturnIdAction` | `tenant`, `query` | Map&lt;String,Object&gt; (includes generated keys) |

### From-To (Lookup)

| Action | Key Fields | Output |
|---|---|---|
| `FromToAction` | `collection`, `from` | String |
| `FromToByValueAction` | `collection`, `from` (the `to` value to search) | String |
| `ListFromToByValueAction` | `collection`, `to` | String (JSON array) |
| `GetFromToCollectionAction` | `collection`, `returnFormat` (MAP/JSON/XML) | List&lt;FromTo&gt; |
| `CreateOrReplaceStringToFromToAction` | `collection`, `from`, `to` | String |
| `RemoveStringFromToAction` | `collection`, `from` | String |
| `FromToCollectionsAction` **[deprecated]** | `collection` | List&lt;FromTo&gt; |

### String Operations

| Action | Key Fields | Output |
|---|---|---|
| `StringReplaceAction` | `stringInput` (template) | String |
| `CreateStringValueAction` | `stringValue` | String |
| `SubstringAction` | `inputString`, `initialIndex`, `endIndex` | String |
| `IndexOfAction` | `inputString`, `charactersToFind`, `initialIndex` | String |
| `RpadAction` | `inputString`, `charToAdd` (default `'0'`), `numberOfChar` | String |
| `LpadAction` | `inputString`, `charToAdd` (default `'0'`), `numberOfChar` | String |
| `RegexReplaceAction` | `targetPath`, `regex`, `replacement` | String |
| `DecimalStringFormatedStringAction` | `decimalValue`, `format` | String |
| `SplitStringByDelimiterAction` | `stringInput`, `delimiter` | String[] |
| `SplitStringByColumnLenghtAction` | `stringInput` (context key), `listColumnsSize` | List&lt;String[]&gt; |
| `SplitStringFromFileByDelimiterAction` | `stringInput` (context key), `delimiter` | List&lt;String[]&gt; |
| `JoinArrayIntoStringAction` | `sourceArray`, `separatorChar`, `prefixChar` | String |
| `ConcatStringFromListStringAction` | `sourceList`, `concatChar` | String |
| `GenerateHashMD5FromString` | `stringInput` | String |

### Data / Type Conversion

| Action | Key Fields | Output |
|---|---|---|
| `ConvertJsonStringToJsonObjectAction` | `sourceObject` (JsonString) | Map&lt;String,Object&gt; |
| `ConvertObjectToJsonStringAction` | `sourceObject` | JsonString |
| `ConvertObjectToMapStringObjectAction` | `sourceObject` | Map&lt;String,Object&gt; |
| `ConvertMapStringObjectToJsonStringAction` | `sourceObject`, `processInsideNodes` (bool) | JsonString |
| `ConvertJsonArrayStringToListObjectAction` | `sourceObject` (JsonString array) | List&lt;Object&gt; |
| `ConvertListMapStringObjectToJsonArrayStringAction` | `sourceObject` | JsonArrayString |
| `ConvertXmlToJsonStringAction` | `sourceObject` (XML) | JsonString |
| `ConvertXmlStringToObjectAction` | `sourceObject` (XmlString), `tagXmlFilter` | Map&lt;String,Object&gt; |
| `ConvertObjectToXmlStringAction` | `sourceObject` | List&lt;Object&gt; |
| `ConvertToByteStreamAction` | `typeContentInput`, `encoding`, `contentToConvert` | ByteStream |
| `ConvertFromByteStreamAction` | `typeContentReturn`, `encoding`, `contentToConvertName` | String |
| `ConvertFileToBase64String` | `file` (SeniorConnectFile) | String |
| `ReturnPDFFromBase64Action` | `rootPath`, `base64`, `prefixFileName` | String (file path) |
| `CSVToObjectListAction` | `contentCSVName` (ByteStream), `delimiter` | List&lt;Map&lt;String,Object&gt;&gt; |
| `CSVFromObjectListAction` | `objectListName`, `delimiter` | ByteStream |
| `CreateExcelXlsxAction` | `listMapSource` | byte[] |
| `FillColumnsNamesAction` | `sourceArrayObject` (String[]), `sourceListObject` (List&lt;String&gt; column names) | Map&lt;String,Object&gt; |

### Date / Time

| Action | Key Fields | Output |
|---|---|---|
| `DateNowAction` | — | Date |
| `LocalDateNowAction` | — | String |
| `DateNowTimestampAction` | `dateTimeZone`, `pattern` (default `dd/MM/yyyy`), `days` (optional offset) | String |
| `ConvertDateToStringAction` | `dateToConvert`, `pattern` (default `dd/MM/yyyy`) | String |
| `ConvertLocalDateToStringAction` | `dateToConvert`, `pattern` | String |
| `ConvertStringToLocalDate` | `dateToConvert`, `pattern` | LocalDate |
| `ConvertDateToLocalDateAction` | `targetPath` (Date) | String |
| `ConvertLocalDateToDateAction` | `targetPath` (LocalDate) | String |
| `ConvertDateStringToNewFormatDateString` | `dateToConvert`, `patternFrom`, `patternTo` | String |
| `SumDayInDateAction` | `dateToConvert`, `days` (int, may be negative), `datePattern` | String |
| `DaysBetweenDatesActions` | `startDate` (LocalDate), `endDate` (LocalDate) | long |
| `DateOperationsAction` | `targetPath` (Date/LocalDate), `operations` (list) | String |

### Collections

| Action | Key Fields | Output |
|---|---|---|
| `ListStringAction` | `listaString` (list of strings) | List&lt;String&gt; |
| `CreateEmptyListAction` | — | List&lt;Object&gt; |
| `CreateEmptyMapAction` | — | Map&lt;String,Object&gt; |
| `AddObjectToListAction` | `sourceList`, `sourceObjectToAdd` | boolean |
| `AddStringToListStringAction` | `sourceString`, `sourceListStr` | List&lt;String&gt; |
| `RemoveObjectFromListAction` | `sourceList`, `sourceObjectToRemove` | boolean |
| `AddObjectToMapAction` | `sourceMap`, `keyMap`, `sourceObjectToAdd` | boolean |
| `RemoveStringFromMapAction` | `sourceList` (Map), `mapStringKey` | boolean |
| `ExtractMapKeysToListStringAction` | `sourceObject` (Map) | List |
| `ReturnObjectByIndexFromListAction` | `sourceObjectArray` (List), `indexOfObject` (default 0) | Object |
| `ReturnObjectByIndexFromArrayAction` | `sourceObjectArray` (Object[]), `indexOfObject` (default 0) | Object |

### XML

| Action | Key Fields | Output |
|---|---|---|
| `ExtractTagFromXmlAction` | `sourceObject` (XML), `tagToExtract` | XML |
| `ExtractTagValueFromXmlAction` | `sourceObject` (XML), `tagToExtract` | Object |
| `GenerateXmlPayloadAction` | `sourceObject` (Map), `xmlInput` (template) | XML |

### Local Filesystem

| Action | Key Fields | Output |
|---|---|---|
| `FileReadAction` | `filePath` | ByteStream |
| `FileWriteAction` | `filePath`, `contentName` | none |
| `CreateNewFolderAction` | `rootPath`, `newFolderName` | String |
| `CopyFilesToAnotherLocalFolderAction` | `originPath`, `targetPath`, `fileNameFilter` (regex) | String |
| `DeleteDirectoryFilesAction` | `directory`, `recursive`, `filterRegex` | none |

### FTP

| Action | Key Fields | Output |
|---|---|---|
| `FTPReadFileAction` | `ftpType`, `ftpMode`, `host`, `port`, `credentialName`, `fileName` | ByteStream |
| `FTPWriteFileAction` | `ftpType`, `ftpMode`, `host`, `port`, `credentialName`, `fileName`, `contentName` | none |
| `FTPCreateFolderAction` | `ftpType`, `ftpMode`, `host`, `port`, `credentialName`, `dirName` | none |
| `FTPListNamesAction` | `ftpType`, `ftpMode`, `host`, `port`, `credentialName`, `dirName`, `listOption` (FILES/DIRS/ALL) | List&lt;String&gt; |
| `SendFileToFTPAction` | `ftpAddress`, `port`, `ftpSecure`, `sftp`, `ftpCredential`, `ftpDirectory`, `filePath`, `fileName`, `addTimestampToFileName`, `ignoreErrors` | none |
| `SendFileByteArrayToFTPAction` | same + `fileSource` (byte[]) | none |
| `SendDirectoryFilesToFTPAction` | `ftpAddress`, `port`, `ftpSecure`, `sftp`, `ftpCredential`, `ftpDirectory`, `directory`, `addTimestampToFileName`, `filterRegex` | none |
| `CreateFolderFTPAction` | `ftpAddress`, `port`, `ftpSecure`, `sftp`, `ftpCredential`, `ftpDirectory`, `folderName`, `ignoreErrors` | none |

### SMB / SAMBA

| Action | Key Fields | Output |
|---|---|---|
| `ListFilesInFolderAction` (SMBv1) | `host`, `sharedDisk`, `sharedFolder`, `extensionFilter`, `credentialName` | List&lt;SeniorConnectFile&gt; |
| `MoveFileAction` (SMBv1) | `host`, `sharedDisk`, `from`, `to`, `file`, `credentialName` | String |
| `RenameFileAction` (SMBv1) | `sourceFile`, `newNameFile`, `credentialName`, `addTimestampToFileName` | Boolean |
| `LoadFileToByteArrayAction` (SMBv1) | `sourceFile` (SmbFile) | byte[] |
| `LoadFileToStringAction` (SMBv1) | `sourceFile` (SmbFile) | String |
| `SaveByteArrayIntoFileAction` (SMBv1) | `byteArrayInputContentSource`, `destinePath`, `fileName`, `credentialName`, `addTimestampToFileName` | Boolean |
| `SaveStringIntoFileAction` (SMBv1) | `stringInput`, `destinePath`, `fileName`, `credentialName`, `addTimestampToFileName` | Boolean |
| `SMBReadBytesAction` (SMBv2) | `credentialName`, `connectionString`, `encoding` | Byte[] |
| `SMBReadTextAction` (SMBv2) | `credentialName`, `connectionString`, `encoding` | String |
| `SMBWriteTextAction` (SMBv2) | `credentialName`, `connectionString`, `stringInput`, `addTimestampToFileName`, `encoding` | Boolean |
| `SMBWriteBytesAction` (SMBv2) | `credentialName`, `connectionString`, `byteArrayInputContentSource`, `addTimestampToFileName`, `encoding` | Boolean |
| `SMBDeleteAction` (SMBv2) | `credentialName`, `connectionString` | Boolean |
| `SMBListFilesAction` (SMBv2) | `credentialName`, `connectionString` | String |
| `SMBRenameAction` (SMBv2) | `credentialName`, `connectionString`, `newFileName`, `addTimestampToFileName` | Boolean |

### Email

| Action | Key Fields | Output |
|---|---|---|
| `SendMailAction` | `emailServer`, `tokenOAuth2`, `toDestinationsSource`, `copyDestinationsSource`, `blindCopyDestinationsSource`, `subject`, `content`, `contentHtml`, `fileAttachmentSource` | none |
| `CreateFileAttachmentAction` | `fileSource` (byte[]), `fileName`, `addTimestampToFileName` | FileAttachment |

### Encryption / Security

| Action | Key Fields | Output |
|---|---|---|
| `PGPEncryptionAction` | `compressionAlgorithm`, `encoding`, `symmetricKeyAlgorithm`, `armor`, `withIntegrityCheck`, `publicKeyName`, `contentToEncryptName` | ByteStream |
| `PGPDecryptionAction` | `privateKeyName`, `encoding`, `contentToDecryptName`, `passphrase` | ByteStream |
| `PDFSetPasswordAction` | `pdfContentName`, `compressionAlgorithm`, `currentPassword`, `newPassword`, `withEncryptMetadata` | ByteStream |
| `CreateRandomUUID` | — | String |

### Monitoring / Logging

| Action | Key Fields | Output |
|---|---|---|
| `ShowErrorMessageInMonitoringAction` | `objectName` (optional), `message` | boolean |
| `ShowObjectDetailsInMonitoringAction` | `objectName` (optional), `message` | boolean |
| `ThreadSleepAction` | `sleepTimeInMillis` | String |
| `TestConnectionAction` | `host`, `port`, `payload` | String |

### Senior ERP Specific

| Action | Key Fields | Output |
|---|---|---|
| `ObtemSaldoBancoHorasSeniorAction` | `databaseName`, `funcionariosParaExtracaoPath`, `diasFiltroBancoHorasTemplate`, `agruparPorBanco`, `ignorarSaldosZerados` | String |
| `ObtemCodigoProximoLocalHierarquiaSeniorAction` | `bancoVetorh`, `tabOrg`, `codigoLocalPai`, `databaseSchema` | String |

### Socket (Deprecated)

| Action | Key Fields | Output |
|---|---|---|
| `OpenSocketConnectionAction` **[deprecated]** | `serverName`, `ignoreErrors` | SocketAdapter |
| `SendSocketMessageAction` **[deprecated]** | `serverName`, `message` | void |
| `ReceiveSocketMessageAction` **[deprecated]** | `serverName`, `secondsTimeout`, `validationRegex` | String |
| `CloseSocketConnectionAction` **[deprecated]** | `serverName`, `ignoreErrors` | void |

### AI

| Action | Key Fields | Output |
|---|---|---|
| `AiPromptAssistAction` | `iaHashKey` (AI model config key), `iaPromptContent` (prompt with token substitution) | String |

---

## Supporting Services (consumed during action execution)

### Credential Store

Referenced by `credentialName` in `WebServiceRestAction` and the REST starter.

- Credentials encrypted at rest (AES-256-GCM in Go rewrite; Jasypt in legacy Java)
- Password from `CRYPTO_PASSWD` env var
- Fields: `name`, `username`, `password`, `type` (`BASIC`, `BEARER`, `DATABASE`, `EMAIL`, `SHARE`, `AUTHENTICATION_WS`, `AUTHORIZATION_WS`)
- **Public endpoint:** `GET /{client}/credentials/{credentialName}` — password blanked
- **Internal no-auth endpoint:** `GET /common/credentials/{clientPrefix}/{credentialName}` — plaintext password returned (used by Java executor at runtime)

### Parameter Store

Scoped per `clientPrefix`. Key-value store, values encrypted at rest.

- Fields: `parameterName`, `parameterValue`, `parameterDescription`, `clientPrefix`, `createdAt`, `lastModified`, `lastModifiedBy`
- **Internal no-auth endpoint:** `GET /common/{client}/parameter/{parameter}` — returns plaintext value

### Database Connections

Named `DataSource` configurations (connection string, driver, credentials). Supported drivers: PostgreSQL, MySQL, MariaDB, SQL Server, Oracle. Referenced by `tenant` field in DB actions.

### Monitoring & Logging

See DEV-WORKERS.md for full schema and verbosity control.

Every execution produces:
- Start/end timestamps, status (`RUNNING` → `SUCCESS`/`ERROR`/`CANCELLED`/`TIMEOUT`/`FATAL`)
- Log lines with level (`DEBUG`/`INFO`/`WARN`/`ERROR`). Per-line max 8 KB. Per-execution DEBUG cap 5 MB.
- Optional `details` blob (full context map at end of execution)
- `idToReintegrate` field links to `urlreintegrate`

Dashboard counters updated at start and end of every execution.

### AI Catalog

`AiPromptAssistAction` references AI configs by `iaHashKey`.

Fields: `id`, `clientPrefix`, `provider` (enum: OpenAI, Anthropic, Azure, Google, AWS, Groq, Mistral, HuggingFaceOllama, Sambanova, Watsonx, DeepSeek), `name`, `hashkey`, `active`, `json`, `createdAt`, `lastModified`, `lastModifiedBy`

**Internal no-auth endpoint:** `GET /common/{clientPrefix}/ai/{hashkey}`

### Keycloak / OIDC

Per-tenant OAuth2/OIDC config for outbound token acquisition.

Fields: `clientPrefix` (PK), `accessTokenUrl`, `clientId`, `clientSecret`, `scopes`, `grantType`, `audience`, `responseMode`, `totp`, `createdAt`, `lastModified`

### From-To Lookup

Translation table `(collection, from) → to`. Available to actions as a lookup service. `collection` stored UPPERCASE; `from` Base64-encoded in HTTP layer only.

### Events Subsystem

Every CRUD mutation on workflows, credentials, and parameters emits an `API_OPERATION` event as fire-and-forget `POST {SC_URL}/common/events`.

```json
{
  "eventType": "API_OPERATION",
  "clientPrefix": "<clientPrefix>",
  "json": "{\"module\":\"<ResourceName>\",\"id\":\"<resourceId>\",\"username\":\"<lastModifiedBy>\",\"operation\":\"<create|update|delete>\"}"
}
```

Skip if `lastModifiedBy` is empty or `"null"`. Do not fail CRUD on event POST failure.

---

## Failure Handling & Reliability

- `consecutivefailurecount` incremented on failure, reset on success
- On reaching `maxfailuresbeforedeactivation` (if > 0): set `active = 'N'`, `pendingnotificationaboutdeactivation = true`, send email, set `pendingjobschedulingremoval = true` (JOB only)
- `urlreintegrate`: called on failure if set
- `timeout`: 0/null → 14400 s cap; no unlimited execution
- `multithread`: max concurrent executions per workflow
- Kill API: `PUT /kill/{clientPrefix}/{id}` — cancels in-flight execution, responds HTTP 499

---

## REST Response Building

**Body:** serialized output of last action, or value from `ReturnActionException`.

**Content-Type:** valid JSON → `application/json`; otherwise → `text/plain`

**HTTP status:** default 200. Override via `{"status": N, "responseStatus": true}` in response JSON (`CustomStatusReturnAction`). `ValidationErrorException` → exception's `status` field. `CanceledProcessException` → 499. `ActionProcessingException` → 400. Unhandled `Throwable` → 500.

---

## Go ↔ Java Boundary

**Go owns:** HTTP routing, CRON scheduling, tenant resolution, config/credential storage, execution lifecycle (timeout, concurrency, failure counting, monitoring, dashboard), action chain orchestration, compile-time validation, staging/versioning, kill API.

**Java executor owns:** SpEL evaluation (`IfAction`, `ConditionalErrorAction`, `SetValueExpressionAction`, `SetValueConditionAction`, `SetStringConditionAction`), BeanShell execution (`ExecuteJavaAction`).

See DEV-EXECUTOR.md for the full gRPC contract.

---

## Deployment Model

- **Server (multi-tenant) mode only:** single PostgreSQL instance, one schema per `clientPrefix`
- **No external Quartz** — built-in scheduler (`job_schedule` table)
- **No AMQP** — DB-backed queue (`execution_queue` table)
- REST endpoint routing: `/{clientPrefix}/{workflowName}`
- Management API: `clientPrefix` from `senior-client-prefix` header (`<clientPrefix> <md5-of-username>` format)
- `senior-client-groups` header: comma-separated list of allowed tenants
- Tenant `"plutao"` is super-admin (bypasses all tenant checks)
- Internal service calls use `senior-api-key` header (`SENIOR_API_KEY` env var)
- Base URL: `SC_URL` env var (default `http://localhost:9000`)

### Schema Derivation

`clientPrefix` → PostgreSQL schema name:
1. Strip everything after the first `-`
2. Replace `.` with `_`
3. Lowercase

Example: `"acme-prod"` → schema `"acme"`. `DEFAULT_SCHEMA` env var overrides globally.

### Health Check

`GET /health`: DB `SELECT 1` + at least one `HEALTHY` executor in `executor_registry` for `community` pool → 200 `{"status":"ok"}` or 503.
