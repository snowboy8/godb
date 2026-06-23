package core

type Option func(*config)

type config struct {
	defaultTable      string
	queryCache        bool
	schemaEnforcement bool
}

func defaultConfig() config {
	return config{
		defaultTable:      DefaultTableName,
		queryCache:        false,
		schemaEnforcement: false,
	}
}

func WithDefaultTable(name string) Option {
	return func(cfg *config) {
		cfg.defaultTable = name
	}
}

func WithQueryCache(enabled bool) Option {
	return func(cfg *config) {
		cfg.queryCache = enabled
	}
}

func WithSchemaEnforcement(enabled bool) Option {
	return func(cfg *config) {
		cfg.schemaEnforcement = enabled
	}
}

func applyOptions(options []Option) config {
	cfg := defaultConfig()
	for _, option := range options {
		if option == nil {
			continue
		}
		option(&cfg)
	}
	return cfg
}
