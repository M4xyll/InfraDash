// Package middleware contains the HTTP middlewares of the InfraDash server:
// request IDs, client IP / scheme resolution behind trusted proxies, access
// logging, panic recovery, security headers, Origin-based CSRF defence,
// per-request API timeouts and the development CORS policy.
//
// The root chain built by package app is:
//
//	RequestID -> RealIP -> Recoverer -> Logger -> SecurityHeaders
//
// and the /api/v1 sub-router adds OriginCheck and APITimeout. Every
// middleware is a plain func(http.Handler) http.Handler so it composes with
// chi and the standard library alike.
package middleware
