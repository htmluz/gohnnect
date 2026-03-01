package service

import (
	"context"
	"fmt"

	"gohnnect.internal/gohnnect/internal/crypto"
	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/repository"
)

// DatabaseActionConnector implements the actions.DatabaseConnector interface.
// It resolves tenant DataSource configs, fetches credentials, and delegates
// to ExternalDBConnector for actual database operations.
type DatabaseActionConnector struct {
	dbRepo        *repository.CrudDatabaseRepo
	credRepo      *repository.CredentialRepo
	connMgr       *ExternalDBConnector
	cryptoPasswd  string
	defaultSchema string
}

// NewDatabaseActionConnector creates a DatabaseActionConnector.
func NewDatabaseActionConnector(
	dbRepo *repository.CrudDatabaseRepo,
	credRepo *repository.CredentialRepo,
	connMgr *ExternalDBConnector,
	cryptoPasswd string,
	defaultSchema string,
) *DatabaseActionConnector {
	return &DatabaseActionConnector{
		dbRepo:        dbRepo,
		credRepo:      credRepo,
		connMgr:       connMgr,
		cryptoPasswd:  cryptoPasswd,
		defaultSchema: defaultSchema,
	}
}

func (d *DatabaseActionConnector) schema(clientPrefix string) string {
	if d.defaultSchema != "" {
		return d.defaultSchema
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}

// resolve looks up the DataSource config, verifies it's active, resolves
// credentials, and returns a ready-to-use ExternalDBConn.
func (d *DatabaseActionConnector) resolve(ctx context.Context, clientPrefix, tenant string) (*ExternalDBConn, error) {
	// Check the cache first.
	if cached := d.connMgr.GetCached(clientPrefix, tenant); cached != nil {
		return cached, nil
	}

	schema := d.schema(clientPrefix)

	// Load the DataSource configuration.
	dbCfg, err := d.dbRepo.GetByTenant(ctx, schema, clientPrefix, tenant)
	if err != nil {
		return nil, fmt.Errorf("database %q: %w", tenant, err)
	}

	if dbCfg.Active != "S" {
		return nil, fmt.Errorf("Configuration error: Database %s not active", tenant)
	}

	// Decrypt the connection URL.
	connURL, err := crypto.Decrypt(dbCfg.URLConnection, d.cryptoPasswd)
	if err != nil {
		return nil, fmt.Errorf("decrypt database URL: %w", err)
	}

	// Resolve credentials.
	cred, err := d.credRepo.GetByName(ctx, schema, clientPrefix, dbCfg.CredentialName)
	if err != nil {
		return nil, fmt.Errorf("credential %q for database %q: %w", dbCfg.CredentialName, tenant, err)
	}

	password, err := crypto.Decrypt(cred.Password, d.cryptoPasswd)
	if err != nil {
		return nil, fmt.Errorf("decrypt credential password: %w", err)
	}

	// Connect.
	conn, err := d.connMgr.Connect(ctx, string(dbCfg.Classname), connURL, cred.Username, password)
	if err != nil {
		return nil, err
	}

	// Cache it.
	d.connMgr.PutCached(clientPrefix, tenant, conn)
	return conn, nil
}

// Query implements actions.DatabaseConnector.
func (d *DatabaseActionConnector) Query(ctx context.Context, clientPrefix, tenant, sql string) ([]map[string]any, error) {
	conn, err := d.resolve(ctx, clientPrefix, tenant)
	if err != nil {
		return nil, err
	}
	return conn.Query(ctx, sql)
}

// Exec implements actions.DatabaseConnector.
func (d *DatabaseActionConnector) Exec(ctx context.Context, clientPrefix, tenant, sql string) (int64, error) {
	conn, err := d.resolve(ctx, clientPrefix, tenant)
	if err != nil {
		return 0, err
	}
	return conn.Exec(ctx, sql)
}

// ExecReturningKeys implements actions.DatabaseConnector.
func (d *DatabaseActionConnector) ExecReturningKeys(ctx context.Context, clientPrefix, tenant, sql string) (map[string]any, error) {
	conn, err := d.resolve(ctx, clientPrefix, tenant)
	if err != nil {
		return nil, err
	}
	return conn.ExecReturningKeys(ctx, sql)
}

// Close releases all cached connections.
func (d *DatabaseActionConnector) Close() {
	d.connMgr.CloseAll()
}
