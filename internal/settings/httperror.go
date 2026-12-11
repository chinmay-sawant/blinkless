package settings

import "fmt"

// HttpStatusError is a load failure carrying the HTTP status.
type HttpStatusError struct { //nolint:revive // API name; load constructs it by this exact name
	Status int
	URL    string
}

func (e *HttpStatusError) Error() string {
	return fmt.Sprintf("failed to load %s: HTTP %d", e.URL, e.Status)
}
