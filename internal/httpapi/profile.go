package httpapi

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

type Profile string

const (
	ProfileUnified   Profile = "unified"
	ProfilePlatform  Profile = "platform"
	ProfileEmergency Profile = "emergency"
	ProfileFirstAid  Profile = "firstaid"
	ProfileAesthetic Profile = "aesthetic"
)

func normalizeProfile(profile Profile) Profile {
	switch profile {
	case ProfilePlatform, ProfileEmergency, ProfileFirstAid, ProfileAesthetic:
		return profile
	default:
		return ProfileUnified
	}
}

func (s *Server) serviceBoundaryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		profile := normalizeProfile(s.profile)
		if r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		kind := serviceForPath(r.URL.Path)
		switch profile {
		case ProfileUnified:
			// The compatibility process still hosts the legacy emergency and
			// first-aid handlers, but aesthetic has always been an independent
			// service. Forward it instead of letting the generic project route
			// misclassify the request as an unsupported project-maintenance API.
			if kind == ProfileAesthetic {
				s.proxyBusinessRequest(w, r, s.config.Services.AestheticURL)
				return
			}
			next.ServeHTTP(w, r)
		case ProfilePlatform:
			switch kind {
			case ProfileEmergency:
				s.proxyBusinessRequest(w, r, s.config.Services.EmergencyURL)
				return
			case ProfileFirstAid:
				s.proxyBusinessRequest(w, r, s.config.Services.FirstAidURL)
				return
			case ProfileAesthetic:
				s.proxyBusinessRequest(w, r, s.config.Services.AestheticURL)
				return
			}
			next.ServeHTTP(w, r)
		case ProfileEmergency:
			if kind != ProfileEmergency {
				s.writeAPIError(w, http.StatusNotFound, "SERVICE_ROUTE_NOT_FOUND", "接口不属于急诊服务")
				return
			}
			next.ServeHTTP(w, r)
		case ProfileFirstAid:
			if kind != ProfileFirstAid {
				s.writeAPIError(w, http.StatusNotFound, "SERVICE_ROUTE_NOT_FOUND", "接口不属于急救服务")
				return
			}
			next.ServeHTTP(w, r)
		case ProfileAesthetic:
			if kind != ProfileAesthetic {
				s.writeAPIError(w, http.StatusNotFound, "SERVICE_ROUTE_NOT_FOUND", "接口不属于医美服务")
				return
			}
			next.ServeHTTP(w, r)
		}
	})
}

func (s *Server) proxyBusinessRequest(w http.ResponseWriter, r *http.Request, rawTarget string) {
	target, err := url.Parse(strings.TrimSpace(rawTarget))
	if err != nil || target.Scheme == "" || target.Host == "" {
		s.writeAPIError(w, http.StatusServiceUnavailable, "BUSINESS_SERVICE_UNAVAILABLE", "业务服务地址未配置")
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(writer http.ResponseWriter, _ *http.Request, _ error) {
		s.writeAPIError(writer, http.StatusBadGateway, "BUSINESS_SERVICE_UNAVAILABLE", "业务服务暂时不可用")
	}
	proxy.ServeHTTP(w, r)
}

func serviceForPath(path string) Profile {
	if path == "/api/v1/dynamic-forms" || strings.HasPrefix(path, "/api/v1/dynamic-forms/") ||
		strings.HasPrefix(path, "/firstaid/") || strings.HasPrefix(path, "/cdr/firstaid/") {
		return ProfileFirstAid
	}
	if strings.HasPrefix(path, "/emis/") || strings.HasPrefix(path, "/cdr/emis/") {
		return ProfileEmergency
	}
	marker := "/api/v1/projects/"
	if !strings.HasPrefix(path, marker) {
		return ProfilePlatform
	}
	remainder := strings.TrimPrefix(path, marker)
	slash := strings.IndexByte(remainder, '/')
	if slash < 0 {
		return ProfilePlatform
	}
	suffix := remainder[slash:]
	if suffix == "/aesthetic" || strings.HasPrefix(suffix, "/aesthetic/") {
		return ProfileAesthetic
	}
	if suffix == "/application-center/applications" || strings.HasPrefix(suffix, "/application-center/applications/") ||
		suffix == "/application-center/application-catalog" || suffix == "/application-center/application-copies" {
		return ProfilePlatform
	}
	for _, prefix := range []string{"/first-aid", "/dynamic-forms", "/dynamic-form-records"} {
		if suffix == prefix || strings.HasPrefix(suffix, prefix+"/") {
			return ProfileFirstAid
		}
	}
	for _, prefix := range []string{
		"/application-center", "/emergency-homepage", "/emergency-coordination",
		"/timeline-maintenance", "/gradeforms", "/base-data", "/nursing-management",
		"/personnel-maintenance", "/notification-maintenance", "/quality", "/registration-edit",
		"/pre-triage", "/room-observation", "/patient-operations", "/document-center",
		"/patients", "/triage-room", "/triage", "/equipment", "/nurse-workstation",
		"/doctor-workstation", "/registrations", "/consultation-registration",
		"/personnel", "/frist", "/rescue-observation",
	} {
		if suffix == prefix || strings.HasPrefix(suffix, prefix+"/") {
			return ProfileEmergency
		}
	}
	return ProfilePlatform
}

func (s *Server) apiServiceHealth(w http.ResponseWriter, _ *http.Request) {
	service := "emis-unified"
	switch normalizeProfile(s.profile) {
	case ProfilePlatform:
		service = "emis-platform"
	case ProfileEmergency:
		service = "emis-emergency"
	case ProfileFirstAid:
		service = "emis-firstaid"
	case ProfileAesthetic:
		service = "emis-aesthetic"
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "status": "ok", "service": service})
}
