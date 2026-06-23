package storage

type JSONFileOptions struct {
	Indent          string
	Prefix          string
	TrailingNewline bool
	CreateDirs      bool
	AtomicWrite     bool
}

func DefaultJSONFileOptions() JSONFileOptions {
	return JSONFileOptions{
		Indent:          "  ",
		Prefix:          "",
		TrailingNewline: true,
		CreateDirs:      true,
		AtomicWrite:     true,
	}
}
