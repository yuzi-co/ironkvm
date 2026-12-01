package middleware

import "github.com/gin-gonic/gin"

// SecurityHeaders sets the headers every response carries.
//
// The UI must not be framed by another page. Session cookies are
// SameSite=Strict, which stops a frame from another site, but not one from
// another host of the same site, such as another service under the same
// domain: that page could frame the UI and trick a click. Nothing in the UI
// frames itself across origins, so only the device's own pages may frame it.
// A UI embedded in another site's frame (a Home Assistant panel, say) did not
// work before this either, because a Strict cookie is not sent there.
//
// nosniff makes the browser trust the declared content type, and
// same-origin keeps the device's URLs out of the Referer sent to other
// sites. A handler may replace any of these with a stricter value.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("Content-Security-Policy", "frame-ancestors 'self'")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		c.Next()
	}
}
