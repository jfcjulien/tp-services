// Package middleware regroupe les intercepteurs HTTP : chacun reçoit le handler suivant
// et renvoie un handler qui peut agir avant et après (cours 04, c.Next() en Gin).
package middleware

import "net/http"

// Middleware est la forme commune de tous les intercepteurs.
type Middleware func(http.Handler) http.Handler
