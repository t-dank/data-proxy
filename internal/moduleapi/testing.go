package moduleapi

import "net/http"

// MountForTest serves a module without API keys, as client "test". For unit tests.
func MountForTest(name string, m Module) http.Handler {
	mux := http.NewServeMux()
	m.Routes(NewRouter(mux, "/v1/"+name, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h.ServeHTTP(w, r.WithContext(WithCaller(r.Context(), Caller{Client: "test"})))
		})
	}, nil))
	return mux
}
