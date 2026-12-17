package workbook

// DBConnectionSpec stores a saved external database query connection (without passwords).
// Passwords are only held in volatile session memory and are never persisted to .xlsx XML.
type DBConnectionSpec struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Driver      string `json:"driver"` // "sqlite", "postgres", "mysql", "clickhouse", "mssql"
	Host        string `json:"host,omitempty"`
	Port        int    `json:"port,omitempty"`
	Database    string `json:"database,omitempty"`
	Username    string `json:"username,omitempty"`
	SSLMode     string `json:"sslMode,omitempty"`
	FilePath    string `json:"filePath,omitempty"` // SQLite file path
	SavedQuery  string `json:"savedQuery"`
	TargetSheet string `json:"targetSheet,omitempty"`
}

// CloneDBConnections returns a copy of db connection specs.
func CloneDBConnections(src []DBConnectionSpec) []DBConnectionSpec {
	if len(src) == 0 {
		return nil
	}
	out := make([]DBConnectionSpec, len(src))
	copy(out, src)
	return out
}
