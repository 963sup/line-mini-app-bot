package httptransport

import "net/http"

// AuthenticatePublicRead allows a credential-free reader only for read methods.
// Identity still validates every supplied credential, including on public routes.
func AuthenticatePublicRead(auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}, w http.ResponseWriter, r *http.Request) (string, string, bool) {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		if optional, ok := auth.(interface {
			AuthenticateOptional(http.ResponseWriter, *http.Request) (string, string, bool)
		}); ok {
			return optional.AuthenticateOptional(w, r)
		}
	}
	return auth.Authenticate(w, r)
}
