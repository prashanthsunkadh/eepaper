package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"

	"eepaper/internal/db"
	"eepaper/internal/models"
	"eepaper/internal/security"
)

type ctxKey string

const (
	ctxTenantKey       ctxKey = "tenant"
	ctxClaimsKey       ctxKey = "claims"
	ctxCustomDomainKey ctxKey = "is_custom_domain"
	sessionCookieName  string = "eepaper_session"
)

func TenantFromCtx(ctx context.Context) models.Tenant {
	if t, ok := ctx.Value(ctxTenantKey).(models.Tenant); ok {
		return t
	}
	return models.Tenant{}
}

func IsCustomDomainFromCtx(ctx context.Context) bool {
	if v, ok := ctx.Value(ctxCustomDomainKey).(bool); ok {
		return v
	}
	return false
}

func ClaimsFromCtx(ctx context.Context) *security.Claims {
	if c, ok := ctx.Value(ctxClaimsKey).(*security.Claims); ok {
		return c
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

const defaultCSP = "default-src 'self'; script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval' https://pagead2.googlesyndication.com; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https:; font-src 'self' data:; connect-src 'self' https:; worker-src 'self' blob:; frame-ancestors 'self'; base-uri 'self'; form-action 'self'"

func (a *App) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		w.Header().Set("Content-Security-Policy", defaultCSP)
		if a.isRequestHTTPS(r) {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}

		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
			if a.isAllowedCORSOrigin(r, origin) {
				w.Header().Add("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Tenant-Slug")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			}
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) isAllowedCORSOrigin(r *http.Request, origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	originClean := strings.TrimRight(origin, "/")
	for _, allowed := range a.cfg.CORSAllowedOrigins {
		if strings.EqualFold(originClean, allowed) {
			return true
		}
	}
	originHost := db.NormalizeDomainHost(u.Host)
	reqHost := db.NormalizeDomainHost(a.effectiveRequestHost(r))
	if originHost != "" && strings.EqualFold(originHost, reqHost) {
		return true
	}
	if !a.cfg.IsProd() && (originHost == "localhost" || originHost == "127.0.0.1") {
		return true
	}
	if _, matched, err := a.store.ResolveTenantByCustomDomain(r.Context(), originHost); err == nil && matched {
		return true
	}
	return false
}

// resolveTenantMiddleware enforces strict custom-domain tenant isolation:
//  1. If Host matches a registered client custom domain (paper1.in or www.paper1.in), locks strictly to that tenant
//     and ignores ?tenant= / X-Tenant-Slug so cross-client leakage is impossible.
//  2. On localhost, raw IP, or PLATFORM_DOMAIN, allows ?tenant= / X-Tenant-Slug selection.
//  3. In APP_ENV=production, unrecognized external Host headers do NOT fall back to Tenant #1.
func (a *App) resolveTenantMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		effHost := a.effectiveRequestHost(r)

		// 1. Registered custom domain takes absolute priority
		if t, matched, err := a.store.ResolveTenantByCustomDomain(r.Context(), effHost); err == nil && matched {
			ctx := context.WithValue(r.Context(), ctxTenantKey, t)
			ctx = context.WithValue(ctx, ctxCustomDomainKey, true)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		cleanHost := db.NormalizeDomainHost(effHost)
		isLocalOrPlatform := cleanHost == "" ||
			cleanHost == "localhost" ||
			cleanHost == "127.0.0.1" ||
			strings.HasSuffix(cleanHost, ".localhost") ||
			net.ParseIP(cleanHost) != nil ||
			(a.cfg.PlatformDomain != "" && strings.EqualFold(cleanHost, a.cfg.PlatformDomain))

		// Allow *.localhost local multi-domain testing (e.g. kolara-patrike.localhost:8080)
		if strings.HasSuffix(cleanHost, ".localhost") {
			subSlug := strings.TrimSuffix(cleanHost, ".localhost")
			if t, err := a.store.ResolveTenant(r.Context(), subSlug, ""); err == nil && strings.EqualFold(t.Slug, subSlug) {
				ctx := context.WithValue(r.Context(), ctxTenantKey, t)
				ctx = context.WithValue(ctx, ctxCustomDomainKey, true)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
		}

		// In production, block unrecognized external domains from leaking Tenant #1
		if a.cfg.IsProd() && !isLocalOrPlatform {
			next.ServeHTTP(w, r)
			return
		}

		hint := strings.TrimSpace(r.URL.Query().Get("tenant"))
		if hint == "" {
			hint = strings.TrimSpace(r.Header.Get("X-Tenant-Slug"))
		}
		if tenant, err := a.store.ResolveTenant(r.Context(), hint, effHost); err == nil {
			ctx := context.WithValue(r.Context(), ctxTenantKey, tenant)
			r = r.WithContext(ctx)
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) optionalAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tok := extractAuthToken(r); tok != "" {
			if claims, err := security.ParseToken(a.cfg.JWTSecret, tok); err == nil {
				r = r.WithContext(context.WithValue(r.Context(), ctxClaimsKey, claims))
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := extractAuthToken(r)
		if tok == "" {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		claims, err := security.ParseToken(a.cfg.JWTSecret, tok)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "invalid or expired session")
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), ctxClaimsKey, claims))
		next.ServeHTTP(w, r)
	})
}

func (a *App) requireAdmin(next http.Handler) http.Handler {
	return a.requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := ClaimsFromCtx(r.Context())
		if claims == nil || (claims.Role != "tenant_admin" && claims.Role != "editor" && claims.Role != "superadmin") {
			writeErr(w, http.StatusForbidden, "publisher admin access required")
			return
		}
		tenant := TenantFromCtx(r.Context())
		if claims.Role != "superadmin" && claims.TenantID != "" {
			if IsCustomDomainFromCtx(r.Context()) && tenant.ID != "" && claims.TenantID != tenant.ID {
				writeErr(w, http.StatusForbidden, "cross-tenant access denied on this domain")
				return
			}
			if tenant.ID == "" || claims.TenantID != tenant.ID {
				if ownTenant, err := a.store.GetTenantByID(r.Context(), claims.TenantID); err == nil {
					r = r.WithContext(context.WithValue(r.Context(), ctxTenantKey, ownTenant))
					tenant = ownTenant
				} else {
					writeErr(w, http.StatusForbidden, "cross-tenant access denied")
					return
				}
			}
		}
		if tenant.Status == "suspended" && claims.Role != "superadmin" {
			writeErr(w, http.StatusForbidden, "this publication account is currently suspended")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

func (a *App) requireSuperAdmin(next http.Handler) http.Handler {
	return a.requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := ClaimsFromCtx(r.Context())
		if claims == nil || claims.Role != "superadmin" {
			writeErr(w, http.StatusForbidden, "platform superadmin access required")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

func extractAuthToken(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		if tok := strings.TrimSpace(h[7:]); tok != "" {
			return tok
		}
	}
	if c, err := r.Cookie(sessionCookieName); err == nil && strings.TrimSpace(c.Value) != "" {
		// Enforce OWASP CSRF defense-in-depth when authenticating state-changing requests via cookie
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
				return ""
			}
			if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
				if u, pErr := url.Parse(origin); pErr != nil || !strings.EqualFold(db.NormalizeDomainHost(u.Host), db.NormalizeDomainHost(r.Host)) {
					return ""
				}
			}
		}
		return strings.TrimSpace(c.Value)
	}
	return ""
}

func (a *App) isRequestHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if a.cfg.TrustProxyHeaders && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		return true
	}
	return false
}

func (a *App) effectiveRequestHost(r *http.Request) string {
	if a.cfg.TrustProxyHeaders {
		if xfh := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); xfh != "" {
			return strings.TrimSpace(strings.Split(xfh, ",")[0])
		}
	}
	return r.Host
}

func (a *App) requestBaseURL(r *http.Request) string {
	host := a.effectiveRequestHost(r)
	if host != "" {
		scheme := "http"
		if a.isRequestHTTPS(r) {
			scheme = "https"
		}
		return scheme + "://" + host
	}
	return a.cfg.PublicBaseURL
}
