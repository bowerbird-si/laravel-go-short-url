package shorturl_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-short-url"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	fmt.Println(shorturl.Version != "")
	// Output: true
}
