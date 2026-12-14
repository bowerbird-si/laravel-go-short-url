// Provenance: ported from the Builder, Validation, and Resolver exceptions in ashallendesign/short-url 8.6.0 (MIT).

package shorturl

import "errors"

var (
	// ErrInvalidConfig reports invalid settings, as in PHP's Validation::validateConfig.
	ErrInvalidConfig = errors.New("shorturl: invalid configuration")
	// ErrMissingDestinationURL reports a missing destination, as in PHP's Builder::make.
	ErrMissingDestinationURL = errors.New("shorturl: missing destination URL")
	// ErrInvalidDestinationURL reports a rejected destination, as in PHP's Builder::destinationUrl.
	ErrInvalidDestinationURL = errors.New("shorturl: invalid destination URL")
	// ErrInvalidQuery reports malformed or oversized input to PHP's ShortURLController::forwardQueryParams.
	ErrInvalidQuery = errors.New("shorturl: invalid forwarded query")
	// ErrInvalidRedirectStatusCode reports a status outside the range accepted by PHP's Builder::redirectStatusCode.
	ErrInvalidRedirectStatusCode = errors.New("shorturl: invalid redirect status code")
	// ErrInvalidActivationTime reports an invalid time passed to Builder.ActivateAt (PHP Builder::activateAt).
	ErrInvalidActivationTime = errors.New("shorturl: invalid activation time")
	// ErrInvalidDeactivationTime reports an invalid time passed to Builder.DeactivateAt (PHP Builder::deactivateAt).
	ErrInvalidDeactivationTime = errors.New("shorturl: invalid deactivation time")
	// ErrInvalidURLKey reports a key that cannot be stored as a single URL path segment.
	ErrInvalidURLKey = errors.New("shorturl: invalid URL key")
	// ErrInvalidSeed reports a negative seed passed to GenerateKeyUsing.
	ErrInvalidSeed = errors.New("shorturl: invalid key seed")
	// ErrKeyExists reports a duplicate key, as in PHP's Builder::checkKeyDoesNotExist.
	ErrKeyExists = errors.New("shorturl: URL key already exists")
	// ErrKeyGenerationFailed reports a generator failure or an exhausted random key retry budget.
	ErrKeyGenerationFailed = errors.New("shorturl: key generation failed")
	// ErrNotFound reports a missing link, as in PHP's ShortURL::findByKey returning null.
	ErrNotFound = errors.New("shorturl: short URL not found")
	// ErrSingleUseExhausted reports a used single-use link, as in PHP's Resolver::shouldAllowAccess.
	ErrSingleUseExhausted = errors.New("shorturl: single-use link already visited")
	// ErrNotActivated reports a link before its activation time, as in PHP's Resolver::shouldAllowAccess.
	ErrNotActivated = errors.New("shorturl: link not yet activated")
	// ErrDeactivated reports a link past its deactivation time, as in PHP's Resolver::shouldAllowAccess.
	ErrDeactivated = errors.New("shorturl: link deactivated")
	// ErrNilStore reports that a builder or resolver was constructed without a store.
	ErrNilStore = errors.New("shorturl: nil store")
)
