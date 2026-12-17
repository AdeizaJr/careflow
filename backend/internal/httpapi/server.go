package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"careflow/backend/internal/audit"
	"careflow/backend/internal/auth"
	"careflow/backend/internal/config"
	"careflow/backend/internal/database"
	"careflow/backend/internal/notify"
)

type Server struct {
	cfg      config.Config
	db       *database.DB
	sessions *auth.SessionManager
	audit    *audit.Logger
	mailer   *notify.Mailer
	router   *chi.Mux
}

func NewServer(cfg config.Config, db *database.DB) *Server {
	s := &Server{
		cfg:      cfg,
		db:       db,
		sessions: auth.NewSessionManager(db, cfg.SessionTTL, cfg.CookieSecure),
		audit:    audit.NewLogger(db),
		mailer:   notify.NewMailerFromEnv(),
		router:   chi.NewRouter(),
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.router
}

func (s *Server) routes() {
	r := s.router

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(20 * time.Second))
	allowDevLAN := s.cfg.Env != "production"
	r.Use(securityHeaders(s.cfg.CookieSecure))
	r.Use(corsMiddleware(s.cfg.AppOrigin, allowDevLAN))
	r.Use(requestLogger)
	r.Use(auth.CSRFProtectWithOptions(s.cfg.AppOrigin, allowDevLAN))

	authLimiter := auth.NewRateLimiter(15, time.Minute)

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", s.handleHealth)
		r.Get("/hospitals", s.handleListPublicHospitals)
		r.Get("/hospitals/{hospitalId}/booking-options", s.handleBookingOptions)
		r.Get("/hospitals/{hospitalId}/doctors/{doctorId}/slots", s.handleDoctorSlots)

		// Authentication routes
		r.Route("/auth", func(r chi.Router) {
			r.With(authLimiter.Middleware).Post("/register", s.handleRegisterPatient)
			r.With(authLimiter.Middleware).Post("/login", s.handleLogin)
			r.With(authLimiter.Middleware).Post("/forgot-password", s.handleForgotPassword)
			r.With(authLimiter.Middleware).Post("/reset-password", s.handleResetPassword)
			r.Get("/invites/{token}", s.handleLookupStaffInvite)
			r.With(authLimiter.Middleware).Post("/accept-invite", s.handleAcceptStaffInvite)
			r.Post("/logout", s.handleLogout)
			r.With(auth.RequireAuth(s.sessions)).Post("/logout-all", s.handleLogoutAll)
			r.With(auth.RequireAuth(s.sessions)).Get("/me", s.handleMe)
			r.With(auth.RequireAuth(s.sessions)).Post("/2fa/setup", s.handle2FASetup)
			r.With(auth.RequireAuth(s.sessions)).Post("/2fa/enable", s.handle2FAEnable)
			r.With(auth.RequireAuth(s.sessions)).Post("/2fa/disable", s.handle2FADisable)
		})

		// Patient Portal routes (strictly bound to actor.PatientID via PostgreSQL RLS)
		r.Route("/patient", func(r chi.Router) {
			r.Use(auth.RequireAuth(s.sessions))
			r.Get("/profile", s.handleGetPatientProfile)
			r.Patch("/profile", s.handleUpdatePatientProfile)
			r.Post("/claim-chart", s.handlePatientClaimChart)
			r.Get("/appointments", s.handlePatientListAppointments)
			r.Post("/appointments", s.handlePatientBookAppointment)
			r.Patch("/appointments/{appointmentId}/cancel", s.handlePatientCancelAppointment)
			r.Get("/records", s.handlePatientRecords)
			r.Get("/invoices", s.handlePatientListInvoices)
			r.Get("/notifications", s.handlePatientListNotifications)
			r.Post("/notifications/read-all", s.handlePatientMarkAllNotificationsRead)
			r.Post("/notifications/{notificationId}/read", s.handlePatientMarkNotificationRead)
		})

		// Platform admin routes
		r.Route("/admin", func(r chi.Router) {
			r.Use(auth.RequireAuth(s.sessions))
			r.Use(auth.RequirePlatformAdmin)
			r.Post("/hospitals", s.handleCreateHospital)
		})

		// Tenant-scoped hospital staff workspace routes
		r.Route("/hospitals/{hospitalId}", func(r chi.Router) {
			r.Use(auth.RequireAuth(s.sessions))
			r.Use(auth.RequireHospitalMembership)
			r.Get("/overview", s.handleHospitalOverview)
			r.Get("/notifications", s.handleStaffListNotifications)
			r.Post("/notifications/read-all", s.handleStaffMarkAllNotificationsRead)
			r.Post("/notifications/{notificationId}/read", s.handleStaffMarkNotificationRead)

			// Phase 1: Departments, Staff & Audit Logs
			r.Get("/departments", s.handleAdminListDepartments)
			r.With(auth.RequirePermission(auth.PermHospitalManage)).Post("/departments", s.handleAdminCreateDepartment)
			r.With(auth.RequirePermission(auth.PermHospitalManage)).Patch("/departments/{departmentId}", s.handleAdminUpdateDepartment)

			r.With(auth.RequirePermission(auth.PermStaffManage)).Get("/staff", s.handleAdminListStaff)
			r.With(auth.RequirePermission(auth.PermStaffManage)).Post("/staff", s.handleAdminAddStaff)
			r.With(auth.RequirePermission(auth.PermStaffManage)).Patch("/staff/{membershipId}", s.handleAdminUpdateStaff)
			r.With(auth.RequirePermission(auth.PermStaffManage)).Get("/staff/invites", s.handleAdminListStaffInvites)
			r.With(auth.RequirePermission(auth.PermStaffManage)).Post("/staff/invites", s.handleAdminCreateStaffInvite)
			r.With(auth.RequirePermission(auth.PermStaffManage)).Delete("/staff/invites/{inviteId}", s.handleAdminRevokeStaffInvite)

			r.With(auth.RequirePermission(auth.PermAuditRead)).Get("/audit-logs", s.handleAdminAuditLogs)

			// Phase 1: Hospital-Scoped Patient Registration & EMR Charts
			r.With(auth.RequireAnyPermission(auth.PermPatientRegister, auth.PermChartRead)).Get("/patients", s.handleStaffListPatients)
			r.With(auth.RequirePermission(auth.PermPatientRegister)).Post("/patients", s.handleStaffCreatePatient)
			r.With(auth.RequireAnyPermission(auth.PermPatientRegister, auth.PermChartRead)).Get("/patients/search", s.handleStaffSearchPatients)
			r.With(auth.RequireAnyPermission(auth.PermPatientRegister, auth.PermChartRead)).Get("/patients/{patientChartId}", s.handleStaffGetPatient)
			r.With(auth.RequirePermission(auth.PermPatientRegister)).Patch("/patients/{patientChartId}", s.handleStaffUpdatePatient)

			// Phase 2: Schedules & Appointments Queue
			r.With(auth.RequireAnyPermission(auth.PermScheduleManage, auth.PermAppointmentManage, auth.PermChartRead)).Get("/schedules", s.handleStaffListSchedules)
			r.With(auth.RequirePermission(auth.PermScheduleManage)).Post("/schedules", s.handleStaffCreateSchedule)
			r.With(auth.RequirePermission(auth.PermScheduleManage)).Delete("/schedules/{scheduleId}", s.handleStaffDeleteSchedule)

			r.With(auth.RequireAnyPermission(auth.PermAppointmentManage, auth.PermAppointmentCheckIn, auth.PermChartRead)).Get("/appointments", s.handleStaffListAppointments)
			r.With(auth.RequirePermission(auth.PermAppointmentManage)).Post("/appointments", s.handleStaffBookAppointment)
			r.With(auth.RequirePermission(auth.PermAppointmentCheckIn)).Patch("/appointments/{appointmentId}/status", s.handleStaffUpdateAppointmentStatus)

			// Phase 3: Triage Vitals, Clinical SOAP Encounters, Addenda & Prescriptions
			r.With(auth.RequirePermission(auth.PermChartRead)).Get("/encounters", s.handleStaffListEncounters)
			r.With(auth.RequirePermission(auth.PermVitalsWrite)).Post("/encounters", s.handleStaffStartEncounter)
			r.With(auth.RequirePermission(auth.PermChartRead)).Get("/encounters/{encounterId}", s.handleStaffGetEncounter)
			r.With(auth.RequirePermission(auth.PermVitalsWrite)).Patch("/encounters/{encounterId}/vitals", s.handleStaffUpdateVitals)
			r.With(auth.RequirePermission(auth.PermEncounterWrite)).Patch("/encounters/{encounterId}/notes", s.handleStaffUpdateNotes)
			r.With(auth.RequirePermission(auth.PermEncounterSign)).Post("/encounters/{encounterId}/sign", s.handleStaffSignEncounter)
			r.With(auth.RequirePermission(auth.PermEncounterSign)).Post("/encounters/{encounterId}/addenda", s.handleStaffAddAddendum)
			r.With(auth.RequirePermission(auth.PermPrescriptionWrite)).Post("/encounters/{encounterId}/prescriptions", s.handleStaffAddPrescription)
			r.With(auth.RequirePermission(auth.PermPrescriptionWrite)).Delete("/encounters/{encounterId}/prescriptions/{prescriptionId}", s.handleStaffDeletePrescription)
			r.With(auth.RequirePermission(auth.PermChartRead)).Get("/templates", s.handleStaffListClinicalTemplates)
			r.With(auth.RequirePermission(auth.PermEncounterWrite)).Post("/templates", s.handleStaffCreateClinicalTemplate)
			r.With(auth.RequirePermission(auth.PermEncounterWrite)).Delete("/templates/{templateId}", s.handleStaffDeleteClinicalTemplate)

			// Phase 4: Lab Orders, Structured Lab Results & Pharmacy Dispensing
			r.With(auth.RequirePermission(auth.PermLabOrderWrite)).Post("/encounters/{encounterId}/lab-orders", s.handleStaffCreateLabOrder)
			r.With(auth.RequireAnyPermission(auth.PermLabResultWrite, auth.PermLabOrderWrite, auth.PermChartRead)).Get("/lab-orders", s.handleStaffListLabOrders)
			r.With(auth.RequireAnyPermission(auth.PermLabResultWrite, auth.PermLabOrderWrite, auth.PermChartRead)).Get("/lab-orders/{labOrderId}", s.handleStaffGetLabOrder)
			r.With(auth.RequireAnyPermission(auth.PermLabResultWrite, auth.PermLabOrderWrite)).Patch("/lab-orders/{labOrderId}/status", s.handleStaffUpdateLabOrderStatus)
			r.With(auth.RequirePermission(auth.PermLabResultWrite)).Post("/lab-orders/{labOrderId}/results", s.handleStaffAddLabResult)
			r.With(auth.RequirePermission(auth.PermLabResultWrite)).Delete("/lab-orders/{labOrderId}/results/{resultId}", s.handleStaffDeleteLabResult)
			r.With(auth.RequirePermission(auth.PermLabResultWrite)).Post("/lab-orders/{labOrderId}/release", s.handleStaffReleaseLabOrder)

			r.With(auth.RequireAnyPermission(auth.PermPharmacyDispense, auth.PermPrescriptionWrite, auth.PermChartRead)).Get("/pharmacy-orders", s.handleStaffListPharmacyOrders)
			r.With(auth.RequireAnyPermission(auth.PermPharmacyDispense, auth.PermPrescriptionWrite, auth.PermChartRead)).Get("/pharmacy-orders/{pharmacyOrderId}", s.handleStaffGetPharmacyOrder)
			r.With(auth.RequirePermission(auth.PermPharmacyDispense)).Patch("/pharmacy-orders/{pharmacyOrderId}/status", s.handleStaffUpdatePharmacyOrderStatus)
			r.With(auth.RequirePermission(auth.PermPharmacyDispense)).Patch("/pharmacy-orders/{pharmacyOrderId}/items/{itemId}", s.handleStaffUpdatePharmacyItem)
			r.With(auth.RequireAnyPermission(auth.PermPharmacyDispense, auth.PermHospitalManage)).Get("/pharmacy-inventory", s.handleStaffListPharmacyInventory)
			r.With(auth.RequireAnyPermission(auth.PermPharmacyDispense, auth.PermHospitalManage)).Post("/pharmacy-inventory", s.handleStaffCreatePharmacyInventoryItem)
			r.With(auth.RequireAnyPermission(auth.PermPharmacyDispense, auth.PermHospitalManage)).Patch("/pharmacy-inventory/{inventoryId}", s.handleStaffUpdatePharmacyInventoryItem)

			// Phase 5 / v2: Billing, Service Catalog, Invoices & Payment Receipts
			r.With(auth.RequirePermission(auth.PermBillingRead)).Get("/billing/catalog", s.handleStaffListServiceCatalog)
			r.With(auth.RequirePermission(auth.PermHospitalManage)).Post("/billing/catalog", s.handleStaffCreateServiceCatalogItem)
			r.With(auth.RequirePermission(auth.PermHospitalManage)).Patch("/billing/catalog/{catalogId}", s.handleStaffUpdateServiceCatalogItem)

			r.With(auth.RequirePermission(auth.PermBillingRead)).Get("/billing/invoices", s.handleStaffListInvoices)
			r.With(auth.RequirePermission(auth.PermBillingRead)).Get("/billing/hmo-claims", s.handleStaffListHMOClaims)
			r.With(auth.RequirePermission(auth.PermBillingRead)).Get("/billing/billable-encounters", s.handleStaffListBillableEncounters)
			r.With(auth.RequirePermission(auth.PermBillingWrite)).Post("/billing/invoices", s.handleStaffCreateInvoice)
			r.With(auth.RequirePermission(auth.PermBillingWrite)).Post("/billing/encounters/{encounterId}/invoice", s.handleStaffGenerateInvoiceFromEncounter)
			r.With(auth.RequirePermission(auth.PermBillingRead)).Get("/billing/invoices/{invoiceId}", s.handleStaffGetInvoice)
			r.With(auth.RequirePermission(auth.PermBillingWrite)).Post("/billing/invoices/{invoiceId}/items", s.handleStaffAddInvoiceItem)
			r.With(auth.RequirePermission(auth.PermBillingWrite)).Delete("/billing/invoices/{invoiceId}/items/{itemId}", s.handleStaffRemoveInvoiceItem)
			r.With(auth.RequirePermission(auth.PermBillingWrite)).Post("/billing/invoices/{invoiceId}/issue", s.handleStaffIssueInvoice)
			r.With(auth.RequirePermission(auth.PermBillingWrite)).Post("/billing/invoices/{invoiceId}/void", s.handleStaffVoidInvoice)
			r.With(auth.RequirePermission(auth.PermBillingWrite)).Post("/billing/invoices/{invoiceId}/payments", s.handleStaffRecordPayment)
		})
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	dbStatus := "ok"
	if err := s.db.Pool.Ping(r.Context()); err != nil {
		dbStatus = "unreachable"
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status": "degraded",
			"db":     dbStatus,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"db":     dbStatus,
	})
}

func securityHeaders(hstsEnabled bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			w.Header().Set("X-Permitted-Cross-Domain-Policies", "none")
			// Never allow browsers or shared clinic proxies to cache API/PHI responses
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
			w.Header().Set("Pragma", "no-cache")
			if hstsEnabled {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}

func corsMiddleware(allowedOrigins string, allowDevLAN bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := strings.TrimRight(r.Header.Get("Origin"), "/")
			if origin != "" && auth.IsOriginAllowed(origin, allowedOrigins, allowDevLAN) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Requested-With")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Vary", "Origin")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		// Never log request bodies, query params with PII, or cookies.
		slog.Info("http_request",
			"request_id", middleware.GetReqID(r.Context()),
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)) // 1 MiB cap
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeAPIError(w http.ResponseWriter, status int, code, message string, details map[string]any) {
	errObj := map[string]any{
		"code":    code,
		"message": message,
	}
	if len(details) > 0 {
		errObj["details"] = details
	}
	writeJSON(w, status, map[string]any{"error": errObj})
}
