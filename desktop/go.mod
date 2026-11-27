module ryadom/desktop

go 1.26.0

require (
	github.com/jezek/xgb v1.3.1
	golang.org/x/image v0.47.0
	golang.org/x/sys v0.49.0
)

require golang.org/x/text v0.43.0 // indirect

// Go rejects import of ryadom/host/internal/proto from this module.
// Codec is duplicated in internal/proto. Keep replace for the assigned layout.
replace ryadom/host => ../host
