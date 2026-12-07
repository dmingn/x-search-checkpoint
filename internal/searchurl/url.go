// Package searchurl builds https://x.com/search links. It does not call X.
package searchurl

import (
	"net/url"
	"strconv"
)

// Build returns a Latest-tab search URL. since is omitted when the condition has no checkpoint.
func Build(query string, since *int64) string {
	q := query
	if since != nil {
		q += " since_time:" + strconv.FormatInt(*since, 10)
	}

	values := url.Values{}
	values.Set("f", "live")
	values.Set("q", q)
	return "https://x.com/search?" + values.Encode()
}
