// Package laravelshorturl integrates short URL storage and redirects with
// Laravel for Go. Install [New] in laravel.Options.Packages, run the database
// migrations, and use [NewBuilder] to create links.
//
// The adapter follows the service provider, migrations, controller, and visit
// event in ashallendesign/short-url 8.6.0 (MIT).
package laravelshorturl
