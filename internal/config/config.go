// Package config reads and writes QNibbler's settings file, config.json, in the
// usual settings folder of the system:
//
//	macOS    ~/Library/Application Support/QNibbler/config.json
//	Windows  %AppData%\QNibbler\config.json
//	Linux    ~/.config/QNibbler/config.json
//
// Files written by QNibble 1 still load: the keys QueryFile and DefaultReport
// are the same. The old development_settings key is read but ignored: QNibbler
// never stores or fills in a password any more.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// AppName is the folder name in the settings folder.
const AppName = "QNibbler"

// LegacyAppName is the name before 2.0.0 (QNibble): its settings are copied
// once into the new folder.
const LegacyAppName = "QNibble"

// Connection is the last used connection, without the password.
type Connection struct {
	Host     string `json:"Host"`
	Port     string `json:"Port"`
	User     string `json:"User"`
	Database string `json:"Database"`
	SSLMode  string `json:"SSLMode"`
}

// Config holds all settings.
type Config struct {
	// QueryFile is the JSON file with the query tree; empty = queries.json in
	// the shared data folder (or the built-in starter library while there is none).
	QueryFile string `json:"QueryFile"`
	// KeepQueryFile: the user chose to keep QueryFile outside the data folder
	// (QNibbler then stops offering to move it).
	KeepQueryFile bool `json:"KeepQueryFile,omitempty"`
	// DefaultReport is the file name offered for the HTML report.
	DefaultReport string `json:"DefaultReport"`
	// LastReport is the title of the report generated last (the Health report
	// dialog picks it again); built-in reports end in " (built-in)".
	LastReport string `json:"LastReport,omitempty"`
	// MaxRows is the most rows kept in the grid (the rest is counted, not kept).
	MaxRows int `json:"MaxRows"`
	// StatementTimeoutSeconds stops a statement on the server after this long (0 = never).
	StatementTimeoutSeconds int `json:"StatementTimeoutSeconds"`
	// AllowWrites starts sessions writable; false (default) = read-only sessions.
	AllowWrites bool `json:"AllowWrites"`
	// AutoRun runs a read-only query as soon as it is clicked in the tree (QNibble 1 behaviour).
	AutoRun *bool `json:"AutoRun,omitempty"`
	// GoToData: a query run for the first time always shows the Data tab, and
	// running the same query again keeps the current tab (default off: a query
	// with a chart opens the Chart tab).
	GoToData bool `json:"GoToData,omitempty"`
	// StorageColour is what colours the Storage treemap when it opens:
	// "dead" (dead rows, the default) or "index" (index share).
	StorageColour string `json:"StorageColour,omitempty"`
	// IndexWarnPct and IndexCritPct: a table is orange from this share of its
	// size in indexes, red from that; IndexMinMB: smaller tables stay green.
	IndexWarnPct int `json:"IndexWarnPct"`
	IndexCritPct int `json:"IndexCritPct"`
	IndexMinMB   int `json:"IndexMinMB"`
	// LastConnection fills in the connection form (never the password).
	LastConnection Connection `json:"LastConnection"`

	// Legacy (QNibble 1): read, ignored, not written again.
	LegacyDevSettings bool `json:"development_settings,omitempty"`
}

// Defaults.
const (
	DefaultMaxRows          = 5000
	DefaultStatementTimeout = 120
	DefaultIndexWarnPct     = 50
	DefaultIndexCritPct     = 75
	DefaultIndexMinMB       = 8
	StorageByDead           = "dead"
	StorageByIndex          = "index"
)

// CheckIndexLimits says what is wrong with limits of the index share, or nil.
func CheckIndexLimits(warn, crit, minMB int) error {
	switch {
	case warn < 1 || warn > 99 || crit < 1 || crit > 99:
		return errors.New("the index share limits must be from 1 to 99 %")
	case warn >= crit:
		return errors.New("the warning limit of the index share must be below the critical limit")
	case minMB < 0:
		return errors.New("the smallest table size must be 0 MB or more")
	}
	return nil
}

// StorageByIndexAtStart: the Storage treemap opens coloured by index share.
func (c Config) StorageByIndexAtStart() bool { return c.StorageColour == StorageByIndex }

// Defaults returns the settings of a first start.
func Defaults() Config {
	home, _ := os.UserHomeDir()
	return Config{
		DefaultReport:           filepath.Join(home, "QNibbler-report.html"),
		MaxRows:                 DefaultMaxRows,
		StatementTimeoutSeconds: DefaultStatementTimeout,
		IndexWarnPct:            DefaultIndexWarnPct,
		IndexCritPct:            DefaultIndexCritPct,
		IndexMinMB:              DefaultIndexMinMB,
		LastConnection:          Connection{Port: "5432", SSLMode: "prefer"},
	}
}

// AutoRunEnabled: default true (as QNibble 1).
func (c Config) AutoRunEnabled() bool { return c.AutoRun == nil || *c.AutoRun }

// SetAutoRun stores the auto-run choice.
func (c *Config) SetAutoRun(on bool) { c.AutoRun = &on }

// normalise fills in missing or impossible values.
func (c *Config) normalise() {
	d := Defaults()
	if c.DefaultReport == "" {
		c.DefaultReport = d.DefaultReport
	}
	if c.MaxRows <= 0 {
		c.MaxRows = d.MaxRows
	}
	if c.StatementTimeoutSeconds < 0 {
		c.StatementTimeoutSeconds = 0
	}
	if CheckIndexLimits(c.IndexWarnPct, c.IndexCritPct, c.IndexMinMB) != nil {
		c.IndexWarnPct, c.IndexCritPct, c.IndexMinMB = d.IndexWarnPct, d.IndexCritPct, d.IndexMinMB
	}
	if c.StorageColour != StorageByIndex {
		c.StorageColour = "" // dead rows
	}
	if c.LastConnection.Port == "" {
		c.LastConnection.Port = "5432"
	}
	if c.LastConnection.SSLMode == "" {
		c.LastConnection.SSLMode = "prefer"
	}
	c.LegacyDevSettings = false
}

// Path is the settings file of this user (the folder is created). Settings of
// QNibble (the name before 2.0.0) are copied once when there are none yet; the
// old file stays where it is.
func Path() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return pathIn(base)
}

func pathIn(base string) (string, error) {
	dir := filepath.Join(base, AppName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(dir, "config.json")
	if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
		if data, err := os.ReadFile(filepath.Join(base, LegacyAppName, "config.json")); err == nil {
			_ = os.WriteFile(p, data, 0o600)
		}
	}
	return p, nil
}

// Load reads the settings file; a missing file gives the defaults without an error.
// On a broken file it returns the defaults and the error.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Defaults(), nil
	}
	if err != nil {
		return Defaults(), err
	}
	c := Defaults()
	if err := json.Unmarshal(data, &c); err != nil {
		return Defaults(), fmt.Errorf("settings file %s is not valid JSON: %w", path, err)
	}
	c.normalise()
	return c, nil
}

// Save writes the settings (via a temporary file, so a crash never leaves half a file).
func Save(path string, c Config) error {
	c.normalise()
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
