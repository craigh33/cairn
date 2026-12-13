// Package config resolves machine-local settings.
package config

// Config holds local settings. Never serialise the database connection.
type Config struct {
	Driver   string
	Database string
	Root     string
}

// Load resolves environment overrides and local defaults.
func Load() (Config, error) {
	s, err := localProfile()
	return s.Config, err
}

// LoadDriver selects the database after an explicit driver override.
func LoadDriver(driver string) (Config, error) {
	s, err := localProfile()
	if err != nil {
		return Config{}, err
	}
	s.Config.Driver = driver
	s.Config.Database = s.DatabaseFor(driver)
	return s.Config, nil
}
