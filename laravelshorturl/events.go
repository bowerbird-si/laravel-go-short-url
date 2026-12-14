package laravelshorturl

import "github.com/bowerbird-si/laravel-go-short-url"

// ShortURLVisited corresponds to PHP's ShortURLVisited event. Laravel
// dispatches it after a visit commits, including visits without metadata.
type ShortURLVisited struct {
	// ShortURL is the redeemed link, corresponding to PHP's ShortURL model.
	ShortURL shorturl.ShortURL
	// Visit is the stored visit, corresponding to PHP's ShortURLVisit model.
	Visit shorturl.ShortURLVisit
}
