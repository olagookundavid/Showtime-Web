package routes

import (
	"expvar"
	"os"
	"time"

	"pkg-common/commonAuth"

	"showtime-backend/cmd/api"
	"showtime-backend/internal/domain"
	"showtime-backend/internal/middlewares"

	"pkg-common/helpers"

	"github.com/gin-contrib/cors"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	_ "showtime-backend/docs"

	"github.com/gin-gonic/gin"
)

func Routes(app *api.Application) *gin.Engine {

	r := gin.New()

	r.Use(gin.Recovery(), cors.New(helpers.BuildCORSConfig()), gin.LoggerWithConfig(gin.LoggerConfig{
		SkipPaths: []string{"/healthcheck", "/api/v1/healthcheck"},
		Skip: func(c *gin.Context) bool {
			// Suppress successful responses (< 400, including 200 OK). Only log proper errors (status >= 400).
			return c.Writer.Status() < 400
		},
	}))

	r.NoRoute(helpers.NotFoundResponse)
	r.NoMethod(helpers.MethodNotAllowedResponse)
	// Swagger publishes the full API surface; keep it off in production.
	if os.Getenv("IS_PROD") != "true" {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}
	r.MaxMultipartMemory = 32 << 20 // 32 MB

	// Root endpoints. HEAD is registered too so uptime monitors that probe with
	// HEAD (e.g. UptimeRobot's default) get 200, not a NoRoute 404.
	r.GET("/healthcheck", helpers.HealthcheckHandler(app.Config.Env))
	r.HEAD("/healthcheck", helpers.HealthcheckHandler(app.Config.Env))

	// Public broadcast overlay WebSocket and state for vMix and browser overlay displays
	r.GET("/broadcast/:matchId/overlay/ws", app.Handlers.BroadcastHandler.ViewerWS)
	r.GET("/broadcast/:matchId/overlay/state", app.Handlers.BroadcastHandler.GetState)
	// Event-day overlay: one link per match day, showing whichever match is on air
	r.GET("/broadcast/day/:date/overlay/ws", app.Handlers.BroadcastHandler.DayViewerWS)
	r.GET("/broadcast/day/:date/overlay/state", app.Handlers.BroadcastHandler.DayOverlayState)
	// Data for the full-screen scenes (opening, facts, standings, lineup); the
	// overlay asks for whichever match its state names, per-match or event-day.
	r.GET("/broadcast/:matchId/overlay/scenes", app.Handlers.BroadcastHandler.SceneData)
	// expvar exposes runtime internals (and can leak command-line flags such as
	// the DB DSN / token key) — lock it behind admin auth instead of public.
	debugGroup := r.Group("/debug", commonAuth.TokenMiddleware(app.TokenMaker), middlewares.FeatureAccessMiddleware(app.RoleService, domain.FeatureAdministratorTools))
	debugGroup.GET("/vars", commonAuth.WrapHTTPHandler(expvar.Handler()))

	// Group: /api/v1/
	rls := commonAuth.RateLimitStruct{
		LimiterEnabled: app.Config.Limiter.Enabled,
		Rps:            int(app.Config.Limiter.Rps),
		Burst:          app.Config.Limiter.Burst,
	}
	v1_api := r.Group("/api/v1", commonAuth.RecoverPanic(), middlewares.SecurityHeaders(), commonAuth.RateLimit(rls), commonAuth.Metrics(), middlewares.AuditLoggerMiddleware(app.AuditService))
	{
		v1_api.GET("/healthcheck", helpers.HealthcheckHandler(app.Config.Env))
		v1_api.HEAD("/healthcheck", helpers.HealthcheckHandler(app.Config.Env))
	}

	// Register all subroutes
	SetupAuthRoutes(v1_api, app)
	SetupAdminRoutes(v1_api, app)
	SetupSiteEventRoutes(v1_api, app)
	SetupTeamHeadRoutes(v1_api, app)
	SetupNewsRoutes(v1_api, app)
	SetupHeroSlideRoutes(v1_api, app)
	SetupFAQRoutes(v1_api, app)
	SetupSeasonRoutes(v1_api, app)
	SetupMatchRoutes(v1_api, app)
	SetupPlayerRoutes(v1_api, app)
	SetupTicketRoutes(v1_api, app)
	SetupStatsRoutes(v1_api, app)
	SetupSellerRoutes(v1_api, app)
	SetupUploadRoutes(v1_api, app)
	SetupStoreRoutes(v1_api, app)
	SetupReliveRoutes(v1_api, app)
	SetupLiveRoutes(v1_api, app)
	SetupContractRoutes(v1_api, app)
	SetupTransferRoutes(v1_api, app)
	SetupPlayerPortalRoutes(v1_api, app)
	SetupNotificationRoutes(v1_api, app)
	SetupAppSettingRoutes(v1_api, app)
	SetupClaimRoutes(v1_api, app)
	SetupLeadRoutes(v1_api, app)
	SetupWalletRoutes(v1_api, app)
	SetupVoucherRoutes(v1_api, app)
	SetupCommentRoutes(v1_api, app)
	SetupDiscountRoutes(v1_api, app)
	SetupFantasyRoutes(v1_api, app)
	SetupPredictionRoutes(v1_api, app)
	SetupTOTWRoutes(v1_api, app)
	SetupBadgeRoutes(v1_api, app)
	if app.Arena != nil {
		app.Arena.Register(v1_api, commonAuth.TokenMiddleware(app.TokenMaker), app.RoleService)
	}
	return r
}

// SetupWalletRoutes is the signed-in user's spend wallet. Starting and verifying a
// top-up call Paystack and move money, so they sit behind the same stricter
// limiter as the other pay-in endpoints.
func SetupWalletRoutes(r *gin.RouterGroup, app *api.Application) {
	wallet := r.Group("/wallet")
	wallet.Use(commonAuth.TokenMiddleware(app.TokenMaker))
	{
		wallet.GET("", app.Handlers.WalletHandler.GetWallet)

		limited := wallet.Group("", commonAuth.RateLimit(commonAuth.RateLimitStruct{
			LimiterEnabled: true,
			Rps:            5,
			Burst:          10,
		}))
		{
			limited.POST("/topups", app.Handlers.Idempotency, app.Handlers.WalletHandler.StartTopup)
			limited.POST("/topups/verify", app.Handlers.WalletHandler.VerifyTopup)
		}
	}
}

// SetupVoucherRoutes covers vouchers: the signed-in user buying and listing their
// own, the voucher page that anyone holding a code can open, and the bar screen.
func SetupVoucherRoutes(r *gin.RouterGroup, app *api.Application) {
	// The voucher page is opened from an emailed link by people who may have no
	// account. The code is the secret, so the lookup is rate-limited per visitor
	// to make guessing codes pointless.
	public := r.Group("/vouchers", commonAuth.RateLimit(commonAuth.RateLimitStruct{
		LimiterEnabled: true,
		Rps:            2,
		Burst:          10,
	}))
	{
		public.GET("/by-code/:code", app.Handlers.VoucherHandler.GetByCode)
	}

	vouchers := r.Group("/vouchers")
	vouchers.Use(commonAuth.TokenMiddleware(app.TokenMaker))
	{
		vouchers.GET("/products", app.Handlers.VoucherHandler.ListProducts)
		vouchers.GET("/mine", app.Handlers.VoucherHandler.ListMine)
		vouchers.POST("/purchase", commonAuth.RateLimit(commonAuth.RateLimitStruct{
			LimiterEnabled: true,
			Rps:            2,
			Burst:          5,
		}), app.Handlers.Idempotency, app.Handlers.VoucherHandler.Purchase)
	}

	// The bar screen. Its own feature, so bar staff can redeem vouchers without
	// getting into the admin panel.
	bar := r.Group("/bar")
	bar.Use(commonAuth.TokenMiddleware(app.TokenMaker), middlewares.FeatureAccessMiddleware(app.RoleService, domain.FeatureVoucherRedeem))
	{
		bar.GET("/vouchers/:code", app.Handlers.VoucherHandler.BarLookup)
		bar.POST("/vouchers/:code/redeem", app.Handlers.VoucherHandler.BarRedeem)
	}
}

// SetupLeadRoutes carries the public join form. It needs no account, so it is
// rate-limited per visitor and the form has a hidden field that bots fill in.
func SetupLeadRoutes(r *gin.RouterGroup, app *api.Application) {
	rls := commonAuth.RateLimitStruct{
		LimiterEnabled: true,
		Rps:            1,
		Burst:          5,
	}
	leads := r.Group("/leads", commonAuth.RateLimit(rls))
	{
		leads.POST("", app.Handlers.LeadHandler.Join)
	}
}

// SetupClaimRoutes carries the player account claim flow.
//
// The submit/verify endpoints are unauthenticated by necessity — the whole point is
// that these players have no account yet — so they are rate-limited at the same tier as
// /auth. They are not a security boundary: the team claim code is shared with a whole
// squad and must be assumed public, and everything it exposes (player names, jersey
// numbers, positions) is already on the public roster pages. The actual gate on getting
// a player account is the team manager approving the claim, in SetupTeamHeadRoutes.
func SetupClaimRoutes(r *gin.RouterGroup, app *api.Application) {
	rls := commonAuth.RateLimitStruct{
		LimiterEnabled: true,
		Rps:            5,
		Burst:          10,
	}

	claimRoutes := r.Group("/claim", commonAuth.RateLimit(rls))
	{
		claimRoutes.POST("/verify-code", app.Handlers.ClaimHandler.VerifyCode)
		claimRoutes.POST("/submit", app.Handlers.ClaimHandler.SubmitClaim)
		claimRoutes.POST("/verify-email", app.Handlers.ClaimHandler.VerifyClaimEmail)
	}

	// The claimant's own view of their pending claim. Any signed-in user may call these;
	// they only ever resolve the claim belonging to the token's user.
	claimProtected := r.Group("/claim")
	claimProtected.Use(commonAuth.TokenMiddleware(app.TokenMaker))
	{
		claimProtected.GET("/my-status", app.Handlers.ClaimHandler.GetMyClaim)
		claimProtected.PATCH("/my-photo", app.Handlers.ClaimHandler.UpdateMyClaimPhoto)
		claimProtected.POST("/resend-verification", app.Handlers.ClaimHandler.ResendVerification)
	}
}

// SetupAppSettingRoutes exposes the site-wide display settings. The read is
// public — every visitor needs the app font before (and without) signing in.
// Writes live under /admin.
func SetupAppSettingRoutes(r *gin.RouterGroup, app *api.Application) {
	r.GET("/app-settings", app.Handlers.AppSettingHandler.GetSettings)
}

func SetupUploadRoutes(r *gin.RouterGroup, app *api.Application) {
	uploadRoutes := r.Group("/upload")
	// player_pending is an unapproved account claimant. They need presign access to
	// attach the photo their manager identifies them by; PresignUpload pins their folder
	// to claim-photos so the grant cannot reach the rest of the bucket.
	//
	// Anyone who can open the admin panel (any role holding an admin feature) is allowed
	// too: presigning alone doesn't let anyone attach
	// the file anywhere — the feature it's used by (Hero Slides, News, Store
	// products, team logos, etc.) is separately gated by FeatureAccessMiddleware, so this
	// is just "can this person reach the admin panel at all", not a per-feature check.
	// It is derived from the roles table rather than listed here, so a newly created role
	// can upload from its first request.
	//
	// Clubs Arena's club/player managers don't open the Showtime admin panel, so
	// holding arena_clubs lets them upload crests and player photos too.
	uploadRoutes.Use(commonAuth.TokenMiddleware(app.TokenMaker), middlewares.StaffRolesOrFeaturesMiddleware(app.RoleService,
		[]string{domain.RoleTeamHead, domain.RolePlayerPending, domain.RoleSeller},
		[]string{domain.FeatureArenaClubs},
	))
	{
		uploadRoutes.POST("/presign", app.Handlers.UploadHandler.PresignUpload)
		uploadRoutes.DELETE("", app.Handlers.UploadHandler.DeleteUpload)
	}
}

func SetupAdminRoutes(r *gin.RouterGroup, app *api.Application) {
	adminRoutes := r.Group("/admin")
	// Require valid token
	adminRoutes.Use(commonAuth.TokenMiddleware(app.TokenMaker))

	usersGroup := adminRoutes.Group("/users")
	usersGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "user_management"))
	{
		usersGroup.GET("", app.Handlers.AuthHandler.GetUsers)
		usersGroup.GET("/roles", app.Handlers.RoleHandler.ListRoleOptions)
		usersGroup.PUT("/:id", app.Handlers.AuthHandler.UpdateUserInfo)
		usersGroup.PUT("/:id/role", app.Handlers.AuthHandler.UpdateUserRole)
	}

	rolesGroup := adminRoutes.Group("/roles")
	rolesGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, domain.FeatureRoles))
	{
		rolesGroup.GET("", app.Handlers.RoleHandler.ListRoles)
		rolesGroup.GET("/features", app.Handlers.RoleHandler.ListFeatures)
		rolesGroup.POST("", app.Handlers.RoleHandler.CreateRole)
		rolesGroup.PUT("/:key", app.Handlers.RoleHandler.UpdateRole)
		rolesGroup.DELETE("/:key", app.Handlers.RoleHandler.DeleteRole)
	}

	teamsGroup := adminRoutes.Group("/teams")
	teamsGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "teams_standings"))
	{
		teamsGroup.GET("", app.Handlers.MatchHandler.GetTeams)
		teamsGroup.GET("/by-competition", app.Handlers.MatchHandler.GetTeamsByCompetition)
		teamsGroup.POST("", app.Handlers.MatchHandler.CreateTeam)
		teamsGroup.PUT("/:id", app.Handlers.MatchHandler.UpdateTeam)
		teamsGroup.DELETE("/:id", app.Handlers.MatchHandler.DeleteTeam)
		teamsGroup.GET("/manager-candidates", app.Handlers.TeamManagerHandler.ListManagerCandidates)
		teamsGroup.GET("/:id/managers", app.Handlers.TeamManagerHandler.GetManagersForTeam)
		teamsGroup.POST("/:id/manager", app.Handlers.TeamManagerHandler.AssignManager)
		teamsGroup.DELETE("/:id/manager/:user_id", app.Handlers.TeamManagerHandler.RemoveManager)
	}

	compGroup := adminRoutes.Group("/competitions")
	compGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "competitions"))
	{
		compGroup.GET("", app.Handlers.MatchHandler.GetCompetitions)
		compGroup.POST("", app.Handlers.MatchHandler.CreateCompetition)
		compGroup.PUT("/:id", app.Handlers.MatchHandler.UpdateCompetition)
		compGroup.DELETE("/:id", app.Handlers.MatchHandler.DeleteCompetition)
		compGroup.GET("/:id/teams", app.Handlers.MatchHandler.GetTeamsByCompetition)
		compGroup.POST("/:id/teams", app.Handlers.MatchHandler.AddTeamToCompetition)
		compGroup.DELETE("/:id/teams/:teamId", app.Handlers.MatchHandler.RemoveTeamFromCompetition)
		compGroup.POST("/:id/bracket", app.Handlers.MatchHandler.GenerateBracket)
		compGroup.DELETE("/:id/bracket", app.Handlers.MatchHandler.ResetBracket)
		compGroup.POST("/:id/cup/setup", app.Handlers.MatchHandler.SetupCup)
		compGroup.POST("/:id/cup/fill", app.Handlers.MatchHandler.FillCupRound)
		compGroup.GET("/:id/cup/state", app.Handlers.MatchHandler.GetCupState)
		// Step 3: per-competition play-by-play scoring rules.
		compGroup.GET("/:id/game-rules", app.Handlers.PlayHandler.GetRules)
		compGroup.PUT("/:id/game-rules", app.Handlers.PlayHandler.UpsertRules)
	}

	analyticsGroup := adminRoutes.Group("/analytics")
	analyticsGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "dashboard"))
	{
		analyticsGroup.GET("", app.Handlers.AnalyticsHandler.GetAnalytics)
		analyticsGroup.GET("/repeat-customers", app.Handlers.AnalyticsHandler.GetRepeatCustomers)
	}

	// Visitor traffic. Same "dashboard" feature as the sales analytics above,
	// which is admin/app_admin only — other team members get CSV exports.
	siteAnalyticsGroup := adminRoutes.Group("/site-analytics")
	siteAnalyticsGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "dashboard"))
	{
		siteAnalyticsGroup.GET("/summary", app.Handlers.SiteEventsHandler.GetSummary)
		siteAnalyticsGroup.GET("/match-days", app.Handlers.SiteEventsHandler.ListMatchDays)
		siteAnalyticsGroup.GET("/events", app.Handlers.SiteEventsHandler.ListEvents)
		siteAnalyticsGroup.GET("/export", app.Handlers.SiteEventsHandler.Export)
	}

	newsGroup := adminRoutes.Group("/news")
	newsGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "news"))
	{
		newsGroup.POST("", app.Handlers.NewsHandler.CreateNews)
		newsGroup.PUT("/:id", app.Handlers.NewsHandler.UpdateNews)
		newsGroup.DELETE("/:id", app.Handlers.NewsHandler.DeleteNews)
		newsGroup.PUT("/:id/comment-settings", app.Handlers.CommentHandler.UpdateNewsCommentSettings)
	}

	// Which category the homepage news section opens on. It is a News setting, so
	// News access is enough; it doesn't need App Settings access.
	newsSettingsGroup := adminRoutes.Group("/news-settings")
	newsSettingsGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "news"))
	{
		newsSettingsGroup.PUT("/default-category", app.Handlers.AppSettingHandler.UpdateNewsDefaultCategory)
	}

	// Hero slides — open to admin and above. Only the Administrator (gift-ticket)
	// section is reserved for app_admin; everything else an admin can manage.
	heroSlideGroup := adminRoutes.Group("/hero-slides")
	heroSlideGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "hero_slides"))
	{
		heroSlideGroup.GET("", app.Handlers.HeroSlideHandler.List)
		heroSlideGroup.POST("", app.Handlers.HeroSlideHandler.Create)
		heroSlideGroup.PUT("/:id", app.Handlers.HeroSlideHandler.Update)
		heroSlideGroup.DELETE("/:id", app.Handlers.HeroSlideHandler.Delete)
	}

	// The Fantasy page carousel: news articles an editor chose to feature.
	fantasyCarouselGroup := adminRoutes.Group("/fantasy-carousel")
	fantasyCarouselGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "fantasy_carousel"))
	{
		fantasyCarouselGroup.GET("", app.Handlers.FantasyCarouselHandler.List)
		fantasyCarouselGroup.POST("", app.Handlers.FantasyCarouselHandler.Add)
		// Quick add publishes a news article too, so it also needs News access.
		fantasyCarouselGroup.POST("/quick-add",
			middlewares.FeatureAccessMiddleware(app.RoleService, "news"),
			app.Handlers.FantasyCarouselHandler.QuickAdd)
		fantasyCarouselGroup.PUT("/:id", app.Handlers.FantasyCarouselHandler.Update)
		fantasyCarouselGroup.DELETE("/:id", app.Handlers.FantasyCarouselHandler.Remove)
	}

	// FAQs for every page that shows them, edited from one admin page.
	faqGroup := adminRoutes.Group("/faqs")
	faqGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "faqs"))
	{
		faqGroup.GET("/pages", app.Handlers.FAQHandler.ListPages)
		faqGroup.POST("/pages", app.Handlers.FAQHandler.CreatePage)
		faqGroup.GET("/pages/:pageKey", app.Handlers.FAQHandler.GetAdminPage)
		faqGroup.PUT("/pages/:pageKey", app.Handlers.FAQHandler.UpdatePage)
		faqGroup.DELETE("/pages/:pageKey", app.Handlers.FAQHandler.DeletePage)
		faqGroup.POST("/pages/:pageKey/categories", app.Handlers.FAQHandler.CreateCategory)
		faqGroup.POST("/pages/:pageKey/items", app.Handlers.FAQHandler.CreateItem)
		faqGroup.PUT("/categories/:id", app.Handlers.FAQHandler.UpdateCategory)
		faqGroup.DELETE("/categories/:id", app.Handlers.FAQHandler.DeleteCategory)
		faqGroup.PUT("/items/:id", app.Handlers.FAQHandler.UpdateItem)
		faqGroup.DELETE("/items/:id", app.Handlers.FAQHandler.DeleteItem)
		faqGroup.PUT("/reorder", app.Handlers.FAQHandler.Reorder)
	}

	// Media library: files uploaded to R2 at fixed URLs, to link to from anywhere.
	mediaGroup := adminRoutes.Group("/media")
	mediaGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, domain.FeatureMedia))
	{
		mediaGroup.GET("", app.Handlers.MediaHandler.List)
		mediaGroup.POST("/presign", app.Handlers.MediaHandler.Presign)
		mediaGroup.POST("", app.Handlers.MediaHandler.Create)
		mediaGroup.PUT("/:id", app.Handlers.MediaHandler.UpdateTitle)
		mediaGroup.PUT("/:id/file", app.Handlers.MediaHandler.Replace)
		mediaGroup.DELETE("/:id", app.Handlers.MediaHandler.Delete)
	}

	// Team of the Season graphics + MVPs — admin/app_admin managed content.
	seasonGroup := adminRoutes.Group("/season")
	seasonGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "season_mvps"))
	{
		seasonGroup.GET("/graphics", app.Handlers.SeasonHandler.ListGraphics)
		seasonGroup.PUT("/graphics", app.Handlers.SeasonHandler.UpsertGraphic)
		seasonGroup.GET("/mvps", app.Handlers.SeasonHandler.ListMVPsAdmin)
		seasonGroup.POST("/mvps", app.Handlers.SeasonHandler.CreateMVP)
		seasonGroup.PUT("/mvps/:id", app.Handlers.SeasonHandler.UpdateMVP)
		seasonGroup.DELETE("/mvps/:id", app.Handlers.SeasonHandler.DeleteMVP)
	}

	// Team of the Week — admin/app_admin managed
	totwAdminGroup := adminRoutes.Group("/totw")
	totwAdminGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "totw"))
	{
		totwAdminGroup.GET("", app.Handlers.TOTWHandler.ListAllAdminTOTW)
		totwAdminGroup.GET("/player-stats", app.Handlers.TOTWHandler.GetPlayerDayStats)
		totwAdminGroup.GET("/:id", app.Handlers.TOTWHandler.GetTOTWByID)
		totwAdminGroup.POST("", app.Handlers.TOTWHandler.CreateTOTW)
		totwAdminGroup.PUT("/:id", app.Handlers.TOTWHandler.UpdateTOTW)
		totwAdminGroup.PUT("/:id/article", app.Handlers.TOTWHandler.SaveTOTWArticle)
		totwAdminGroup.DELETE("/:id", app.Handlers.TOTWHandler.DeleteTOTW)
		totwAdminGroup.PATCH("/:id/publish", app.Handlers.TOTWHandler.PublishTOTW)

		// Player of the Week fan vote for an edition (:id is the TOTW edition)
		totwAdminGroup.GET("/:id/potw", app.Handlers.POTWHandler.GetAdminPoll)
		totwAdminGroup.PUT("/:id/potw", app.Handlers.POTWHandler.SaveAdminPoll)
		totwAdminGroup.DELETE("/:id/potw", app.Handlers.POTWHandler.DeleteAdminPoll)
		totwAdminGroup.POST("/:id/potw/override", app.Handlers.POTWHandler.OverrideWinner)
		totwAdminGroup.DELETE("/:id/potw/override", app.Handlers.POTWHandler.ClearOverride)
	}

	// Badges & Honors — admin/app_admin managed
	badgesAdminGroup := adminRoutes.Group("/badges")
	badgesAdminGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "badges"))
	{
		badgesAdminGroup.GET("", app.Handlers.BadgeHandler.ListBadges)
		badgesAdminGroup.GET("/awards", app.Handlers.BadgeHandler.ListAwards)
		// The artwork library badges pick their image from.
		badgesAdminGroup.GET("/icons", app.Handlers.BadgeHandler.ListBadgeIcons)
		badgesAdminGroup.POST("/icons", app.Handlers.BadgeHandler.CreateBadgeIcon)
		badgesAdminGroup.PUT("/icons/:iconId", app.Handlers.BadgeHandler.UpdateBadgeIcon)
		badgesAdminGroup.DELETE("/icons/:iconId", app.Handlers.BadgeHandler.DeleteBadgeIcon)
		badgesAdminGroup.GET("/:id", app.Handlers.BadgeHandler.GetBadgeByID)
		badgesAdminGroup.POST("", app.Handlers.BadgeHandler.CreateBadge)
		badgesAdminGroup.PUT("/:id", app.Handlers.BadgeHandler.UpdateBadge)
		badgesAdminGroup.DELETE("/:id", app.Handlers.BadgeHandler.DeleteBadge)
		badgesAdminGroup.POST("/award", app.Handlers.BadgeHandler.AwardBadge)
		badgesAdminGroup.DELETE("/awards/:id", app.Handlers.BadgeHandler.DeleteAward)
		badgesAdminGroup.POST("/backfill-mvps", app.Handlers.BadgeHandler.BackfillMVPBadges)
	}

	inventoryGroup := adminRoutes.Group("/inventory")
	inventoryGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "inventory"))
	{
		inventoryGroup.GET("/products", app.Handlers.InventoryHandler.ListProducts)
		inventoryGroup.GET("/products/:id", app.Handlers.InventoryHandler.GetProduct)
		inventoryGroup.POST("/products", app.Handlers.InventoryHandler.CreateProduct)
		inventoryGroup.PUT("/products/:id", app.Handlers.InventoryHandler.UpdateProduct)
		inventoryGroup.DELETE("/products/:id", app.Handlers.InventoryHandler.DeleteProduct)
		inventoryGroup.GET("/low-stock", app.Handlers.InventoryHandler.GetLowStockAlerts)
		inventoryGroup.GET("/sales", app.Handlers.InventoryHandler.ListSales)
		inventoryGroup.GET("/reports", app.Handlers.InventoryHandler.GetSalesReport)

		inventoryGroup.GET("/payment-methods", app.Handlers.InventoryHandler.ListPaymentMethods)
		inventoryGroup.POST("/payment-methods", app.Handlers.InventoryHandler.CreatePaymentMethod)
		inventoryGroup.PATCH("/payment-methods/:id/toggle", app.Handlers.InventoryHandler.TogglePaymentMethod)
	}

	adminStoreGroup := adminRoutes.Group("/store")
	adminStoreGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "store"))
	{
		adminStoreGroup.GET("/products", app.Handlers.StoreHandler.ListAllStoreProducts)
		adminStoreGroup.GET("/products/:id", app.Handlers.StoreHandler.GetStoreProduct)
		adminStoreGroup.POST("/products", app.Handlers.StoreHandler.CreateStoreProduct)
		adminStoreGroup.PUT("/products/:id", app.Handlers.StoreHandler.UpdateStoreProduct)
		adminStoreGroup.DELETE("/products/:id", app.Handlers.StoreHandler.DeleteStoreProduct)
		adminStoreGroup.POST("/products/:id/variants", app.Handlers.StoreHandler.SaveProductVariants)
		adminStoreGroup.POST("/products/:id/images", app.Handlers.StoreHandler.SaveProductImages)
		adminStoreGroup.GET("/orders", app.Handlers.StoreHandler.ListOrders)
		adminStoreGroup.GET("/orders/:id", app.Handlers.StoreHandler.GetOrder)
		adminStoreGroup.PATCH("/orders/:id/fulfillment", app.Handlers.StoreHandler.UpdateFulfillment)
		adminStoreGroup.POST("/orders/:id/verify", app.Handlers.StoreHandler.VerifyOrder)
		adminStoreGroup.POST("/orders/:id/cancel", app.Handlers.StoreHandler.CancelOrder)
		adminStoreGroup.DELETE("/reviews/:id", app.Handlers.StoreHandler.DeleteProductReview)
	}

	matchesGroup := adminRoutes.Group("/matches")
	matchesGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "matches"))
	{
		matchesGroup.POST("", app.Handlers.MatchHandler.CreateMatch)
		matchesGroup.PUT("/:id", app.Handlers.MatchHandler.UpdateMatch)
		matchesGroup.PUT("/:id/mvp", app.Handlers.MatchHandler.OverrideMatchMVP)
		matchesGroup.DELETE("/:id", app.Handlers.MatchHandler.DeleteMatch)
		matchesGroup.POST("/:id/team-sheets", app.Handlers.MatchHandler.SaveTeamSheet)
		matchesGroup.GET("/:id/team-sheets", app.Handlers.MatchHandler.GetAdminTeamSheet)
		// Play-by-play entry (Step 1) has its own, narrower feature role set than
		// the rest of /matches (e.g. broadcast can manage matches but not log plays),
		// so it gets an inline override on top of the group-level "matches" check.
		pbpAccess := middlewares.FeatureAccessMiddleware(app.RoleService, "play_by_play")
		matchesGroup.GET("/:id/plays", pbpAccess, app.Handlers.PlayHandler.ListPlays)
		matchesGroup.POST("/:id/plays", pbpAccess, app.Handlers.PlayHandler.CreatePlay)
		matchesGroup.PUT("/:id/plays/:playId", pbpAccess, app.Handlers.PlayHandler.UpdatePlay)
		matchesGroup.DELETE("/:id/plays/:playId", pbpAccess, app.Handlers.PlayHandler.DeletePlay)
		matchesGroup.POST("/:id/plays/rederive-situations", pbpAccess, app.Handlers.PlayHandler.ReDeriveSituations)
		// Play-by-play is locked per match by default; only an admin (not
		// referee/stats, who merely log plays) can unlock it. Audited globally.
		matchesGroup.POST("/:id/pbp-lock", middlewares.FeatureAccessMiddleware(app.RoleService, domain.FeaturePlayByPlayLock), app.Handlers.PlayHandler.LockPBP)
		matchesGroup.POST("/:id/pbp-unlock", middlewares.FeatureAccessMiddleware(app.RoleService, domain.FeaturePlayByPlayLock), app.Handlers.PlayHandler.UnlockPBP)
		// Step 2: derive box-score stats from the play log + commit them.
		matchesGroup.GET("/:id/stats-compare", pbpAccess, app.Handlers.PlayHandler.CompareStats)
		matchesGroup.POST("/:id/stats-commit", middlewares.FeatureAccessMiddleware(app.RoleService, "play_by_play_commit"), app.Handlers.PlayHandler.CommitStats)
		// Step 3: scoring rules for this match's competition + recompute score.
		matchesGroup.GET("/:id/rules", pbpAccess, app.Handlers.PlayHandler.GetMatchRules)
		matchesGroup.POST("/:id/recompute-score", pbpAccess, app.Handlers.PlayHandler.RecomputeScore)
		matchesGroup.POST("/:id/commit-score", middlewares.FeatureAccessMiddleware(app.RoleService, "play_by_play_commit"), app.Handlers.PlayHandler.CommitScore)
		matchesGroup.POST("/:id/import", app.Handlers.ImportHandler.ImportMatch)
		// Standings live under /matches for routing convenience, but belong to the
		// "Teams & Standings" feature in the chairman's matrix, not "Matches" — its
		// role set differs (e.g. no broadcast/referee), so it gets its own override
		// rather than inheriting the group-level "matches" check.
		standingsAccess := middlewares.FeatureAccessMiddleware(app.RoleService, "teams_standings")
		matchesGroup.POST("/standings", standingsAccess, app.Handlers.MatchHandler.CreateStanding)
		matchesGroup.PUT("/standings/:id", standingsAccess, app.Handlers.MatchHandler.UpdateStanding)
		matchesGroup.DELETE("/standings/:id", standingsAccess, app.Handlers.MatchHandler.DeleteStanding)
	}

	broadcastAdminGroup := adminRoutes.Group("/matches/:id/broadcast")
	broadcastAdminGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "broadcast_studio"))
	{
		broadcastAdminGroup.GET("/state", app.Handlers.BroadcastHandler.GetState)
		broadcastAdminGroup.PUT("/state", app.Handlers.BroadcastHandler.UpdateState)
		broadcastAdminGroup.GET("/players", app.Handlers.BroadcastHandler.GetPlayers)
		broadcastAdminGroup.GET("/ws", app.Handlers.BroadcastHandler.ProducerWS)
	}

	// Event days: pick which of a day's matches the day's overlay shows
	broadcastDaysGroup := adminRoutes.Group("/broadcast/days")
	broadcastDaysGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "broadcast_studio"))
	{
		broadcastDaysGroup.GET("", app.Handlers.BroadcastHandler.ListDays)
		broadcastDaysGroup.GET("/:date", app.Handlers.BroadcastHandler.GetDay)
		broadcastDaysGroup.PUT("/:date/on-air", app.Handlers.BroadcastHandler.SetDayOnAir)
	}

	playersGroup := adminRoutes.Group("/players")
	playersGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "players"))
	{
		playersGroup.POST("", app.Handlers.PlayerHandler.CreatePlayer)
		playersGroup.PUT("/:id", app.Handlers.PlayerHandler.UpdatePlayer)
		playersGroup.DELETE("/:id", app.Handlers.PlayerHandler.DeletePlayer)
		// Deleting only deactivates (migration 088), so it is reversible.
		playersGroup.POST("/:id/restore", app.Handlers.PlayerHandler.RestorePlayer)
		playersGroup.POST("/assign-jersey-numbers", app.Handlers.PlayerHandler.AssignRandomJerseyNumbers)
		playersGroup.POST("/:id/move-to-reserve", app.Handlers.PlayerHandler.MoveToReserve)
		playersGroup.POST("/:id/graduate", app.Handlers.PlayerHandler.GraduatePlayer)
		playersGroup.GET("/roster-summary", app.Handlers.PlayerHandler.GetRosterSummary)
	}

	// Manual stat editing (play-by-play is the primary path).
	statsGroup := adminRoutes.Group("/stats")
	statsGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "stats_edit"))
	{
		statsGroup.POST("/players", app.Handlers.StatsHandler.UpsertPlayerStat)
		// Bulk re-derive of stats for every match that has a play log — the way a
		// derivation change (new stat columns, corrected rule) lands everywhere at
		// once. Stats only; never touches scores or standings. Supports
		// ?dry_run=true and ?competition_id=.
		statsGroup.POST("/recompute-all", app.Handlers.PlayHandler.RecomputeAllStats)
	}

	eventDaysGroup := adminRoutes.Group("/event-days")
	eventDaysGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "event_days"))
	{
		eventDaysGroup.GET("/all", app.Handlers.TicketHandler.ListAllEventDays)
		eventDaysGroup.POST("", app.Handlers.TicketHandler.CreateEventDay)
		eventDaysGroup.PUT("/:id", app.Handlers.TicketHandler.UpdateEventDay)
		eventDaysGroup.DELETE("/:id", app.Handlers.TicketHandler.DeleteEventDay)
	}

	// Ticket products (5K, VIP, VVIP...) and the days they are sold on. Managed by
	// whoever manages tickets, not by everyone who can edit a match day.
	ticketProductsGroup := adminRoutes.Group("/ticket-products")
	ticketProductsGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "tickets"))
	{
		ticketProductsGroup.GET("", app.Handlers.TicketHandler.ListProductsAdmin)
		ticketProductsGroup.POST("", app.Handlers.TicketHandler.CreateProduct)
		ticketProductsGroup.PUT("/:id", app.Handlers.TicketHandler.UpdateProduct)
		ticketProductsGroup.DELETE("/:id", app.Handlers.TicketHandler.DeleteProduct)
	}

	seasonPassGroup := adminRoutes.Group("/season-passes")
	seasonPassGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "tickets"))
	{
		seasonPassGroup.GET("", app.Handlers.TicketHandler.ListSeasonPassesAdmin)
		seasonPassGroup.POST("", app.Handlers.TicketHandler.CreateSeasonPass)
		seasonPassGroup.PUT("/:id", app.Handlers.TicketHandler.UpdateSeasonPass)
		seasonPassGroup.DELETE("/:id", app.Handlers.TicketHandler.DeleteSeasonPass)
	}

	gamePassGroup := adminRoutes.Group("/game-pass")
	gamePassGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "tickets"))
	{
		gamePassGroup.PUT("/rules", app.Handlers.TicketHandler.SaveGamePassRules)
	}

	allocationsGroup := adminRoutes.Group("/allocations")
	allocationsGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "event_days"))
	{
		allocationsGroup.POST("", app.Handlers.TeamTicketAllocationHandler.CreateOrUpdateAllocation)
		allocationsGroup.GET("/event-day/:id", app.Handlers.TeamTicketAllocationHandler.GetAllocationsByEventDay)
		allocationsGroup.DELETE("/:id", app.Handlers.TeamTicketAllocationHandler.DeleteAllocation)
	}

	// Player tickets for every team, by match day: ticketers print them for the gate.
	playerTicketsGroup := adminRoutes.Group("/player-tickets")
	playerTicketsGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "tickets"))
	{
		playerTicketsGroup.GET("/days", app.Handlers.PlayerTicketHandler.ListSheetDays)
		playerTicketsGroup.GET("/days/:id", app.Handlers.PlayerTicketHandler.GetDaySheets)
		playerTicketsGroup.GET("/matches/:matchId/teams/:teamId", app.Handlers.PlayerTicketHandler.GetSheet)
		playerTicketsGroup.POST("/matches/:matchId/teams/:teamId/issue", app.Handlers.PlayerTicketHandler.IssueSheet)
	}

	ticketsGroup := adminRoutes.Group("/tickets")
	ticketsGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "tickets"))
	{
		ticketsGroup.POST("/:id/admin-checkin", app.Handlers.TicketHandler.AdminCheckin)
		ticketsGroup.POST("/:id/checkin", app.Handlers.TicketHandler.Checkin)
		ticketsGroup.GET("", app.Handlers.TicketHandler.ListTickets)
		ticketsGroup.GET("/search", app.Handlers.TicketHandler.SearchByEmail)
		ticketsGroup.GET("/lookup/:code", app.Handlers.TicketHandler.LookupByCode)
	}

	// People who asked to hear from Showtime through the join page. Shown with the
	// ticketing pages because they are a source of ticket sales.
	leadsGroup := adminRoutes.Group("/leads")
	leadsGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, domain.FeatureLeads))
	{
		leadsGroup.GET("", app.Handlers.LeadHandler.List)
		leadsGroup.GET("/summary", app.Handlers.LeadHandler.Summary)
		leadsGroup.GET("/export", app.Handlers.LeadHandler.Export)
	}

	// Staff view of a user's wallet, and manual credits and debits. Every change
	// needs a reason and is recorded in the wallet's ledger.
	walletsGroup := adminRoutes.Group("/wallets")
	walletsGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, domain.FeatureWallets))
	{
		walletsGroup.GET("/users", app.Handlers.WalletHandler.AdminSearchUsers)
		walletsGroup.GET("/users/:id", app.Handlers.WalletHandler.AdminGetWallet)
		// Idempotent so a retried request can't credit or debit twice.
		walletsGroup.POST("/users/:id/adjust", app.Handlers.Idempotency, app.Handlers.WalletHandler.AdminAdjust)
	}

	// Voucher bundles, giving vouchers away, cancelling them, and what was redeemed.
	vouchersGroup := adminRoutes.Group("/vouchers")
	vouchersGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, domain.FeatureVouchers))
	{
		vouchersGroup.GET("", app.Handlers.VoucherHandler.AdminList)
		vouchersGroup.POST("", app.Handlers.Idempotency, app.Handlers.VoucherHandler.AdminIssue)
		vouchersGroup.GET("/products", app.Handlers.VoucherHandler.AdminListProducts)
		vouchersGroup.POST("/products", app.Handlers.VoucherHandler.AdminCreateProduct)
		vouchersGroup.PUT("/products/:id", app.Handlers.VoucherHandler.AdminUpdateProduct)
		vouchersGroup.GET("/redemptions", app.Handlers.VoucherHandler.AdminRedemptions)
		vouchersGroup.GET("/users", app.Handlers.VoucherHandler.AdminSearchUsers)
		vouchersGroup.POST("/:id/void", app.Handlers.VoucherHandler.AdminVoid)
	}

	// Referrals has a wider role set than Tickets itself (store_manager gets
	// referrals but not ticket check-in/lookup), so it's its own group.
	referralsGroup := adminRoutes.Group("/tickets")
	referralsGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "referrals"))
	{
		referralsGroup.GET("/referrals", app.Handlers.TicketHandler.ListReferralStats)
	}

	// Administrator section — only App Admins can issue complimentary tickets
	administratorGroup := adminRoutes.Group("/administrator")
	administratorGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "administrator_tools"))
	{
		administratorGroup.POST("/gift-ticket", app.Handlers.TicketHandler.GiftTicket)
	}

	// The audit trail is read-only: a role with view access is enough.
	auditGroup := adminRoutes.Group("/audit-logs")
	auditGroup.Use(middlewares.FeatureAccessMiddleware(app.RoleService, domain.FeatureAuditLog))
	{
		auditGroup.GET("", app.Handlers.AuditHandler.ListAuditLogs)
	}

	adminContracts := adminRoutes.Group("/contracts")
	adminContracts.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "contracts"))
	{
		adminContracts.GET("", app.Handlers.ContractHandler.GetTeamContracts)
		adminContracts.GET("/:id", app.Handlers.ContractHandler.GetContractByID)
		adminContracts.PUT("/:id/override", app.Handlers.ContractHandler.AdminOverrideContract)
		adminContracts.POST("/:id/force-accept", app.Handlers.ContractHandler.AdminForceAcceptContract)
	}

	adminTransfers := adminRoutes.Group("/transfers")
	adminTransfers.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "transfers"))
	{
		adminTransfers.GET("", app.Handlers.TransferHandler.GetTeamTransfers)
		adminTransfers.GET("/:id", app.Handlers.TransferHandler.GetTransferByID)
		adminTransfers.PUT("/:id/override", app.Handlers.TransferHandler.AdminOverrideTransfer)
	}

	adminWindows := adminRoutes.Group("/transfer-windows")
	adminWindows.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "transfer_windows"))
	{
		adminWindows.GET("", app.Handlers.TransferHandler.GetAllWindows)
		adminWindows.POST("", app.Handlers.TransferHandler.CreateWindow)
		adminWindows.PUT("/:id", app.Handlers.TransferHandler.UpdateWindow)
		adminWindows.DELETE("/:id", app.Handlers.TransferHandler.DeleteWindow)
	}

	adminSettings := adminRoutes.Group("/app-settings")
	adminSettings.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "app_settings"))
	{
		adminSettings.GET("", app.Handlers.AppSettingHandler.GetAdminSettings)
		adminSettings.GET("/staff", app.Handlers.AppSettingHandler.SearchStaff)
		adminSettings.PUT("/font", app.Handlers.AppSettingHandler.UpdateAppFont)
		adminSettings.PUT("/contracts", app.Handlers.AppSettingHandler.UpdateContractSettings)
		adminSettings.PUT("/notifications", app.Handlers.AppSettingHandler.UpdateNotificationSettings)
		adminSettings.PUT("/fantasy", app.Handlers.AppSettingHandler.UpdateFantasySettings)
		adminSettings.PUT("/wallet", app.Handlers.AppSettingHandler.UpdateWalletSettings)
	}

	// Live stream control — read the current state (including what auto
	// detection sees) and force the hero on or off.
	adminLive := adminRoutes.Group("/live")
	adminLive.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "live_stream"))
	{
		adminLive.GET("", app.Handlers.LiveHandler.GetAdminStatus)
		adminLive.PUT("", app.Handlers.LiveHandler.UpdateOverride)
	}

	// Relive — which YouTube playlist the homepage highlights section shows.
	adminRelive := adminRoutes.Group("/relive")
	adminRelive.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "live_stream"))
	{
		adminRelive.GET("", app.Handlers.ReliveHandler.GetAdminStatus)
		adminRelive.PUT("", app.Handlers.ReliveHandler.UpdatePlaylist)
	}

	adminBudgets := adminRoutes.Group("/team-budgets")
	adminBudgets.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "team_budgets"))
	{
		adminBudgets.GET("", app.Handlers.TransferHandler.GetAllTeamBudgets)
		adminBudgets.PUT("/:teamId", app.Handlers.TransferHandler.AdminAdjustBudget)
		adminBudgets.POST("/seed", app.Handlers.TransferHandler.AdminSeedBudgets)
	}

	// Cross-team oversight of the claim flow. Same approve/reject as a team head, plus
	// revoke — the escape hatch for an approval that turns out to be the wrong person.
	adminClaims := adminRoutes.Group("/claims")
	adminClaims.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "claims"))
	{
		adminClaims.GET("", app.Handlers.ClaimHandler.ListClaims)
		adminClaims.POST("/:id/approve", app.Handlers.ClaimHandler.ApproveClaim)
		adminClaims.POST("/:id/reject", app.Handlers.ClaimHandler.RejectClaim)
		adminClaims.POST("/:id/revoke", app.Handlers.ClaimHandler.RevokeClaim)
	}

	adminClaimCodes := adminRoutes.Group("/claim-codes")
	adminClaimCodes.Use(middlewares.FeatureAccessMiddleware(app.RoleService, "claims"))
	{
		adminClaimCodes.GET("", app.Handlers.ClaimHandler.ListClaimCodes)
		adminClaimCodes.POST("", app.Handlers.ClaimHandler.CreateClaimCode)
		adminClaimCodes.DELETE("/:id", app.Handlers.ClaimHandler.RevokeClaimCode)
	}
}

func SetupTeamHeadRoutes(r *gin.RouterGroup, app *api.Application) {
	thRoutes := r.Group("/team-head")
	thRoutes.Use(commonAuth.TokenMiddleware(app.TokenMaker), middlewares.TeamHeadOrFeatureMiddleware(app.RoleService, app.TeamManagerService, domain.FeatureTeamPortal))

	// Get the team head's own team info
	thRoutes.GET("/my-team", app.Handlers.TeamManagerHandler.GetMyTeam)

	// Scoped player management (middleware injects team_id for team_heads).
	//
	// Team managers cannot create, delete or restore players. A player joins a team only
	// through an approved claim (see the claim routes below): the player asks with the
	// team's code, the manager vouches, and approval creates the player, their account
	// and their first contract together. Creating and deleting players directly is left
	// to the league office under /admin/players.
	thRoutes.GET("/players", app.Handlers.PlayerHandler.GetPlayers)
	thRoutes.GET("/players/:id", app.Handlers.PlayerHandler.GetPlayerByID)
	thRoutes.PUT("/players/:id", app.Handlers.PlayerHandler.UpdatePlayer)
	thRoutes.POST("/players/assign-jersey-numbers", app.Handlers.PlayerHandler.AssignRandomJerseyNumbers)
	thRoutes.POST("/players/:id/move-to-reserve", app.Handlers.PlayerHandler.MoveToReserve)
	thRoutes.POST("/players/:id/graduate", app.Handlers.PlayerHandler.GraduatePlayer)
	thRoutes.GET("/roster-summary", app.Handlers.PlayerHandler.GetRosterSummary)

	// Allocations
	// Player tickets: the team's sheets with every player's ticket code, to print
	// and hand to the gate. Codes are issued when a sheet is saved; issue fills gaps.
	thRoutes.GET("/player-tickets", app.Handlers.PlayerTicketHandler.ListMySheets)
	thRoutes.GET("/player-tickets/:matchId", app.Handlers.PlayerTicketHandler.GetMySheet)
	thRoutes.POST("/player-tickets/:matchId/issue", app.Handlers.PlayerTicketHandler.IssueMySheet)
	// The team's other slots: extra tickets for reserves or anyone else, and taking
	// a ticket back so its slot can go to someone else.
	thRoutes.POST("/player-tickets/:matchId/extras", app.Handlers.PlayerTicketHandler.AddMyExtraTicket)
	thRoutes.DELETE("/player-tickets/:matchId/tickets/:ticketId", app.Handlers.PlayerTicketHandler.RevokeMyTicket)
	thRoutes.POST("/player-tickets/:matchId/restore", app.Handlers.PlayerTicketHandler.RestoreMyTicket)

	thRoutes.GET("/allocations", app.Handlers.TeamTicketAllocationHandler.GetTeamAllocations)
	thRoutes.POST("/allocations/issue", app.Handlers.TeamTicketAllocationHandler.IssueTeamTicket)

	// Player account claims. This is where a player account is actually minted: the
	// manager vouching for someone they know personally is the only identity check the
	// system has, because the historical player import carried no contact details.
	// Approvals sit inside the AuditLoggerMiddleware group, so each one is attributable.
	thRoutes.GET("/claims", app.Handlers.ClaimHandler.ListClaims)
	thRoutes.GET("/claims/pending-count", app.Handlers.ClaimHandler.CountMyPendingClaims)
	thRoutes.POST("/claims/:id/approve", app.Handlers.ClaimHandler.ApproveClaim)
	thRoutes.POST("/claims/:id/reject", app.Handlers.ClaimHandler.RejectClaim)
	// Requests from people not on the roster are decided by the league office. A
	// manager's part is to say whether they know the person — the service refuses
	// approve/reject on those, so this is their only verb there.
	thRoutes.POST("/claims/:id/endorse", app.Handlers.ClaimHandler.EndorseClaim)

	// The code a manager hands to their squad. Generating rotates: the previous code is
	// revoked so a team only ever has one live code.
	thRoutes.GET("/claim-codes", app.Handlers.ClaimHandler.GetMyClaimCode)
	thRoutes.POST("/claim-codes", app.Handlers.ClaimHandler.CreateClaimCode)
	thRoutes.DELETE("/claim-codes/:id", app.Handlers.ClaimHandler.RevokeClaimCode)

	// Match Team Sheets
	thRoutes.GET("/matches/:id/team-sheet", app.Handlers.MatchHandler.GetAdminTeamSheet)
	thRoutes.POST("/matches/:id/team-sheet", app.Handlers.MatchHandler.SaveTeamHeadTeamSheet)
}

func SetupAuthRoutes(r *gin.RouterGroup, app *api.Application) {
	authRoutes := r.Group("/auth")
	{
		rls := commonAuth.RateLimitStruct{
			LimiterEnabled: true,
			Rps:            5,
			Burst:          10,
		}
		limitedAuth := authRoutes.Group("", commonAuth.RateLimit(rls))
		{
			// Sign-ups are also capped per IP per hour: each extra account is a way
			// to vote again in fan polls. 10/hour leaves room for a family or a
			// venue's wifi sharing one address.
			limitedAuth.POST("/register", middlewares.WindowLimit("sign-up", 10, time.Hour, middlewares.ByIP), app.Handlers.SiteEventsHandler.TrackOnSuccess("signup"), app.Handlers.AuthHandler.Register)
			limitedAuth.POST("/login", app.Handlers.SiteEventsHandler.TrackOnSuccess("login"), app.Handlers.AuthHandler.Login)
			limitedAuth.POST("/forgot-password", app.Handlers.AuthHandler.SendPasswordResetOTP)
			// reset-password MUST be rate-limited — it's the OTP brute-force surface.
			limitedAuth.POST("/reset-password", app.Handlers.AuthHandler.ResetPassword)
		}

		authRoutes.POST("/logout", app.Handlers.AuthHandler.Logout)
	}

	// Authenticated routes
	authProtected := r.Group("/auth")
	authProtected.Use(commonAuth.TokenMiddleware(app.TokenMaker))
	{
		authProtected.GET("/profile", app.Handlers.AuthHandler.ReturnUserProfile)
		authProtected.PUT("/profile", app.Handlers.AuthHandler.UpdateOwnProfile)

		// Email verification (needed to vote in fan polls). Codes are capped per
		// account so the mailer can't be used to spam an inbox. Confirmations are
		// capped at 10 an hour, which is what stops the 6 digits being guessed
		// (a wrong guess no longer burns the code).
		authProtected.POST("/verify-email/send",
			middlewares.WindowLimit("verification code", 5, time.Hour, middlewares.ByUser),
			middlewares.WindowLimit("verification code", 30, time.Hour, middlewares.ByIP),
			app.Handlers.AuthHandler.SendEmailVerification)
		authProtected.POST("/verify-email/confirm",
			middlewares.WindowLimit("verification", 10, time.Hour, middlewares.ByUser),
			app.Handlers.AuthHandler.ConfirmEmailVerification)
	}
}

func SetupNewsRoutes(r *gin.RouterGroup, app *api.Application) {
	newsRoutes := r.Group("/news")
	{
		newsRoutes.GET("", app.Handlers.NewsHandler.GetNews)
		newsRoutes.GET("/slug/:slug", app.Handlers.NewsHandler.GetNewsBySlug)
		newsRoutes.GET("/:id", app.Handlers.NewsHandler.GetNewsByID)
	}
}

func SetupHeroSlideRoutes(r *gin.RouterGroup, app *api.Application) {
	heroSlideRoutes := r.Group("/hero-slides")
	{
		// Public: only active slides for the homepage carousel.
		heroSlideRoutes.GET("", app.Handlers.HeroSlideHandler.ListPublic)
	}
}

func SetupFAQRoutes(r *gin.RouterGroup, app *api.Application) {
	faqRoutes := r.Group("/faqs")
	{
		// Public: one page's active FAQs, e.g. /faqs/game-pass.
		faqRoutes.GET("/:pageKey", app.Handlers.FAQHandler.GetPublicPage)
	}
}

func SetupReliveRoutes(r *gin.RouterGroup, app *api.Application) {
	reliveRoutes := r.Group("/relive")
	{
		reliveRoutes.GET("", app.Handlers.ReliveHandler.GetRelivePlaylist)
	}
}

// SetupLiveRoutes exposes the live-stream status. The read is public — every
// visitor polls it to decide between the hero carousel and the live player.
func SetupLiveRoutes(r *gin.RouterGroup, app *api.Application) {
	r.GET("/live", app.Handlers.LiveHandler.GetStatus)
}

func SetupSeasonRoutes(r *gin.RouterGroup, app *api.Application) {
	seasonRoutes := r.Group("/season")
	{
		// Public: the two Team-of-the-Season graphics and the active MVPs.
		seasonRoutes.GET("/graphics", app.Handlers.SeasonHandler.ListGraphics)
		seasonRoutes.GET("/mvps", app.Handlers.SeasonHandler.ListMVPsPublic)
	}
}

func SetupMatchRoutes(r *gin.RouterGroup, app *api.Application) {
	matchRoutes := r.Group("/matches")
	{
		matchRoutes.GET("/competitions", app.Handlers.MatchHandler.GetCompetitions)
		matchRoutes.GET("/competitions/:id/cup/state", app.Handlers.MatchHandler.GetCupState)
		matchRoutes.GET("", app.Handlers.MatchHandler.GetMatches)
		matchRoutes.GET("/:id", app.Handlers.MatchHandler.GetMatchDetail)
		matchRoutes.GET("/:id/plays", app.Handlers.PlayHandler.ListPlays)
		matchRoutes.GET("/:id/plays/stream", app.Handlers.PlayHandler.StreamPlays)
		// Box score for the public match page. The equivalent admin route
		// (/admin/matches/:id/stats-compare) is gated to admin/referee/stats, so
		// pointing the public page at it left the stats blank for everyone who
		// wasn't signed in as staff — while the play log right beside it, served
		// from this same public group, rendered fine.
		matchRoutes.GET("/:id/stats", app.Handlers.PlayHandler.PublicMatchStats)
		matchRoutes.GET("/standings", app.Handlers.MatchHandler.GetStandings)
		matchRoutes.GET("/teams", app.Handlers.MatchHandler.GetAllTeams)
		matchRoutes.GET("/days", app.Handlers.MatchHandler.GetMatchDays)
		matchRoutes.GET("/eligible-players", app.Handlers.MatchHandler.GetEligiblePlayersForMatchDay)
	}
}

func SetupPlayerRoutes(r *gin.RouterGroup, app *api.Application) {
	playerRoutes := r.Group("/players")
	{
		playerRoutes.GET("", app.Handlers.PlayerHandler.GetPlayers)
		playerRoutes.GET("/:id", app.Handlers.PlayerHandler.GetPlayerByID)
	}
}

func SetupStatsRoutes(r *gin.RouterGroup, app *api.Application) {
	statsRoutes := r.Group("/stats")
	{
		statsRoutes.GET("/players", app.Handlers.StatsHandler.GetPlayerStats)
		statsRoutes.GET("/players/:id", app.Handlers.StatsHandler.GetPlayerStatByID)
		statsRoutes.GET("/teams", app.Handlers.StatsHandler.GetTeamStats)
		statsRoutes.GET("/dates", app.Handlers.StatsHandler.GetStatDates)
	}
}

func SetupTicketRoutes(r *gin.RouterGroup, app *api.Application) {
	// Event Day routes (Public)
	eventDayRoutes := r.Group("/event-days")
	{
		eventDayRoutes.GET("", app.Handlers.TicketHandler.ListEventDays)
		eventDayRoutes.GET("/:id", app.Handlers.TicketHandler.GetEventDay)
		eventDayRoutes.GET("/by-date/:date", app.Handlers.TicketHandler.GetEventDayByDate)
	}

	rls := commonAuth.RateLimitStruct{
		LimiterEnabled: true,
		Rps:            5,
		Burst:          10,
	}

	// Ticket products (Public)
	productRoutes := r.Group("/ticket-products")
	{
		productRoutes.GET("", app.Handlers.TicketHandler.ListPublicProducts)
		productRoutes.GET("/game-pass-rules", app.Handlers.TicketHandler.GetGamePassRules)
		productRoutes.POST("/quote", commonAuth.RateLimit(rls), app.Handlers.TicketHandler.QuotePrice)
	}

	// Season passes (Public): a standalone pass with an admin-set price and end date
	seasonRoutes := r.Group("/season-passes")
	{
		seasonRoutes.GET("", app.Handlers.TicketHandler.ListSeasonPasses)
		seasonRoutes.GET("/:id", app.Handlers.TicketHandler.GetSeasonPass)
	}

	// Ticket routes
	// The Paystack webhook. Set this URL on the Paystack dashboard; it takes ticket,
	// store and fantasy league payments alike.
	r.POST("/paystack/webhook", app.Handlers.PaystackWebhookHandler.Webhook)

	ticketRoutes := r.Group("/tickets")
	{

		limitedTickets := ticketRoutes.Group("", commonAuth.RateLimit(rls))
		{
			// Optional auth: guests still buy tickets, but a signed-in buyer is
			// recognised so members-only discount codes work and the ticket is
			// linked to their account.
			limitedTickets.POST("/season-pass", commonAuth.OptionalTokenMiddleware(app.TokenMaker), app.Handlers.Idempotency, app.Handlers.TicketHandler.PurchaseSeasonPass)
			limitedTickets.POST("/purchase", commonAuth.OptionalTokenMiddleware(app.TokenMaker), app.Handlers.Idempotency, app.Handlers.SiteEventsHandler.TrackOnSuccess("ticket_checkout_started"), app.Handlers.TicketHandler.Purchase)
		}

		// Paystack calls one URL for every payment; every old webhook path goes to
		// the same handler, which finds what the payment was for.
		ticketRoutes.POST("/webhook", app.Handlers.PaystackWebhookHandler.Webhook)
		ticketRoutes.POST("/verify/:reference", app.Handlers.TicketHandler.VerifyTicket)
		ticketRoutes.GET("/:reference", app.Handlers.TicketHandler.GetTicket)
		ticketRoutes.POST("/referrals", app.Handlers.TicketHandler.CreateReferralCode)
		ticketRoutes.GET("/referrals/lookup", app.Handlers.TicketHandler.LookupReferralByName)
	}
}

func SetupSellerRoutes(r *gin.RouterGroup, app *api.Application) {
	sellerRoutes := r.Group("/seller")
	sellerRoutes.Use(commonAuth.TokenMiddleware(app.TokenMaker), middlewares.FeatureAccessMiddleware(app.RoleService, "seller_tools"))
	{
		sellerRoutes.POST("/sales", app.Handlers.InventoryHandler.LogSale)
		sellerRoutes.GET("/sales", app.Handlers.InventoryHandler.ListSales)
		sellerRoutes.GET("/products", app.Handlers.InventoryHandler.ListProducts)
		sellerRoutes.GET("/payment-methods", app.Handlers.InventoryHandler.ListPaymentMethods)
	}
}

func SetupStoreRoutes(r *gin.RouterGroup, app *api.Application) {
	storeRoutes := r.Group("/store")
	{
		storeRoutes.GET("/products", app.Handlers.StoreHandler.ListStoreProducts)
		storeRoutes.GET("/products/:id", app.Handlers.StoreHandler.GetStoreProduct)

		// Stricter limiter on the write/payment endpoints — guards against
		// runaway clients exhausting Paystack quota or spawning orphan orders.
		rls := commonAuth.RateLimitStruct{
			LimiterEnabled: true,
			Rps:            5,
			Burst:          10,
		}
		// OptionalTokenMiddleware lets logged-in customers' user_id be stamped
		// onto orders so they show up in My Orders, while still allowing
		// guest checkouts to go through unauthenticated.
		limited := storeRoutes.Group("", commonAuth.RateLimit(rls), commonAuth.OptionalTokenMiddleware(app.TokenMaker))
		{
			limited.POST("/checkout", app.Handlers.Idempotency, app.Handlers.SiteEventsHandler.TrackOnSuccess("store_checkout_started"), app.Handlers.StoreHandler.Checkout)
			limited.POST("/verify", app.Handlers.StoreHandler.VerifyPayment)
		}

		storeRoutes.POST("/webhook", app.Handlers.PaystackWebhookHandler.Webhook)
		storeRoutes.GET("/orders/by-ref/:reference", app.Handlers.StoreHandler.GetOrderByReference)

		// Public reviews list — anyone can read reviews.
		storeRoutes.GET("/products/:id/reviews", app.Handlers.StoreHandler.ListProductReviews)

		// Authenticated protected customer actions
		protected := storeRoutes.Group("")
		protected.Use(commonAuth.TokenMiddleware(app.TokenMaker))
		{
			protected.GET("/addresses", app.Handlers.StoreHandler.ListSavedAddresses)
			protected.POST("/addresses", app.Handlers.StoreHandler.SaveAddress)
			protected.GET("/orders", app.Handlers.StoreHandler.ListCustomerOrders)
			protected.POST("/products/:id/reviews", app.Handlers.StoreHandler.CreateProductReview)
			protected.GET("/products/:id/reviews/mine", app.Handlers.StoreHandler.GetMyProductReview)
		}
	}
}

func SetupContractRoutes(r *gin.RouterGroup, app *api.Application) {
	contractGroup := r.Group("/contracts")
	contractGroup.Use(commonAuth.TokenMiddleware(app.TokenMaker), middlewares.TeamHeadOrFeatureMiddleware(app.RoleService, app.TeamManagerService, domain.FeatureTeamPortal))
	{
		contractGroup.POST("", app.Handlers.ContractHandler.IssueContract)
		contractGroup.GET("/team", app.Handlers.ContractHandler.GetTeamContracts)
		contractGroup.GET("/free-agents", app.Handlers.ContractHandler.GetFreeAgents)
		contractGroup.GET("/resignable", app.Handlers.ContractHandler.GetResignablePlayers)
		contractGroup.GET("/:id", app.Handlers.ContractHandler.GetContractByID)
		contractGroup.POST("/:id/renew", app.Handlers.ContractHandler.RenewContract)
		contractGroup.POST("/:id/cancel", app.Handlers.ContractHandler.CancelContract)
		contractGroup.DELETE("/:id/cancel", app.Handlers.ContractHandler.CancelContract)
		contractGroup.DELETE("/:id/release", app.Handlers.ContractHandler.ReleasePlayer)
	}
}

func SetupTransferRoutes(r *gin.RouterGroup, app *api.Application) {
	transferGroup := r.Group("/transfers")

	// Public window check & player transfer history endpoints
	transferGroup.GET("/window", app.Handlers.TransferHandler.GetActiveWindow)
	transferGroup.GET("/player/:player_id", commonAuth.TokenMiddleware(app.TokenMaker), app.Handlers.TransferHandler.GetPlayerTransfers)

	// Protected transfer operations
	protectedTransfers := transferGroup.Group("")
	protectedTransfers.Use(commonAuth.TokenMiddleware(app.TokenMaker), middlewares.TeamHeadOrFeatureMiddleware(app.RoleService, app.TeamManagerService, domain.FeatureTeamPortal))
	{
		protectedTransfers.POST("/request", app.Handlers.TransferHandler.CreateTransferRequest)
		protectedTransfers.POST("/listing", app.Handlers.TransferHandler.CreatePlayerListing)
		protectedTransfers.POST("/direct-sale", app.Handlers.TransferHandler.CreateDirectSale)
		protectedTransfers.GET("/market", app.Handlers.TransferHandler.GetMarketListings)
		protectedTransfers.GET("/team", app.Handlers.TransferHandler.GetTeamTransfers)
		protectedTransfers.GET("/budget", app.Handlers.TransferHandler.GetTeamBudget)
		protectedTransfers.GET("/:id", app.Handlers.TransferHandler.GetTransferByID)
		protectedTransfers.PUT("/:id/respond", app.Handlers.TransferHandler.RespondToTransfer)
		protectedTransfers.POST("/:id/bid", app.Handlers.TransferHandler.PlaceBid)
		protectedTransfers.PUT("/:id/bids/:bidId/respond", app.Handlers.TransferHandler.RespondToBid)
	}
}

func SetupPlayerPortalRoutes(r *gin.RouterGroup, app *api.Application) {
	ppGroup := r.Group("/player-portal")
	ppGroup.Use(commonAuth.TokenMiddleware(app.TokenMaker), middlewares.RolesAllowedMiddleware(app.RoleService, domain.RolePlayer))
	{
		ppGroup.GET("/contracts", app.Handlers.ContractHandler.GetMyContracts)
		ppGroup.GET("/contracts/:id", app.Handlers.ContractHandler.GetContractByID)
		ppGroup.PUT("/contracts/:id/respond", app.Handlers.ContractHandler.RespondToContract)
		ppGroup.GET("/transfers", app.Handlers.TransferHandler.GetMyTransfers)
		// The player's own ticket code for each match they are named for.
		ppGroup.GET("/tickets", app.Handlers.PlayerTicketHandler.GetMyTickets)
	}
}

func SetupNotificationRoutes(r *gin.RouterGroup, app *api.Application) {
	notifGroup := r.Group("/notifications")
	notifGroup.Use(commonAuth.TokenMiddleware(app.TokenMaker))
	{
		notifGroup.GET("", app.Handlers.NotificationHandler.GetUserNotifications)
		notifGroup.GET("/unread-count", app.Handlers.NotificationHandler.GetUnreadCount)
		notifGroup.PUT("/:id/read", app.Handlers.NotificationHandler.MarkAsRead)
		notifGroup.PUT("/read-all", app.Handlers.NotificationHandler.MarkAllAsRead)
	}
}

func SetupDiscountRoutes(r *gin.RouterGroup, app *api.Application) {
	// Public preview. Optional auth because a code can be restricted to
	// signed-in customers, and the preview must reflect the same answer the
	// checkout will give.
	r.POST("/discounts/preview", commonAuth.OptionalTokenMiddleware(app.TokenMaker), app.Handlers.DiscountHandler.Preview)

	// Admin management, alongside the rest of the store administration.
	adminDiscounts := r.Group("/admin/discount-codes")
	adminDiscounts.Use(commonAuth.TokenMiddleware(app.TokenMaker), middlewares.FeatureAccessMiddleware(app.RoleService, "store"))
	{
		adminDiscounts.GET("", app.Handlers.DiscountHandler.List)
		adminDiscounts.GET("/targets", app.Handlers.DiscountHandler.ListTargets)
		adminDiscounts.GET("/:id", app.Handlers.DiscountHandler.Get)
		adminDiscounts.POST("", app.Handlers.DiscountHandler.Create)
		adminDiscounts.PUT("/:id", app.Handlers.DiscountHandler.Update)
		adminDiscounts.DELETE("/:id", app.Handlers.DiscountHandler.Delete)
	}
}

func SetupCommentRoutes(r *gin.RouterGroup, app *api.Application) {
	// Public GET comments endpoint (uses OptionalTokenMiddleware so logged in callers get is_liked_by_caller)
	r.GET("/comments", commonAuth.OptionalTokenMiddleware(app.TokenMaker), app.Handlers.CommentHandler.GetComments)

	// Protected comment mutation endpoints (require TokenMiddleware)
	commentGroup := r.Group("/comments")
	commentGroup.Use(commonAuth.TokenMiddleware(app.TokenMaker))
	{
		commentGroup.POST("", app.Handlers.CommentHandler.CreateComment)
		commentGroup.DELETE("/:id", app.Handlers.CommentHandler.DeleteComment)
		commentGroup.POST("/:id/like", app.Handlers.CommentHandler.ToggleLike)
	}
}

// SetupPredictionRoutes mounts the fan predictions API: the public game under
// /predictions and the admin tooling under /admin/predictions. The contract is
// documented at the top of internal/dto/prediction.go.
func SetupPredictionRoutes(r *gin.RouterGroup, app *api.Application) {
	h := app.Handlers.PredictionHandler

	predictions := r.Group("/predictions")
	{
		// Anyone can look at the card and the boards; a signed-in viewer also gets
		// their own picks and rank back.
		optionalAuth := commonAuth.OptionalTokenMiddleware(app.TokenMaker)
		predictions.GET("/rounds", h.ListRounds)
		predictions.GET("/rounds/:id", optionalAuth, h.GetCard)
		predictions.GET("/rounds/:id/leaderboard", optionalAuth, h.RoundLeaderboard)
		predictions.GET("/rounds/:id/stream", h.StreamRound)
		predictions.GET("/leaderboard", optionalAuth, h.SeasonLeaderboard)
		predictions.GET("/points", h.PointsInfo)

		// Making picks needs an account.
		predictions.PUT("/rounds/:id/card", commonAuth.TokenMiddleware(app.TokenMaker), h.SaveCard)
	}

	admin := r.Group("/admin/predictions")
	admin.Use(commonAuth.TokenMiddleware(app.TokenMaker), middlewares.FeatureAccessMiddleware(app.RoleService, domain.FeaturePredictions))
	{
		admin.GET("/rounds", h.AdminListRounds)
		admin.POST("/rounds", h.AdminCreateRound)
		admin.GET("/rounds/:id", h.AdminGetRound)
		admin.PUT("/rounds/:id", h.AdminUpdateRound)
		// Deleting wipes fans' picks and points, so it is the admin role only (not every
		// role that can edit predictions).
		admin.DELETE("/rounds/:id", middlewares.RolesAllowedMiddleware(app.RoleService, "admin"), h.AdminDeleteRound)
		admin.POST("/rounds/:id/generate", h.AdminGenerateMarkets)
		admin.POST("/rounds/:id/markets", h.AdminCreateMarket)
		admin.POST("/rounds/:id/publish", h.AdminPublishRound)
		admin.POST("/rounds/:id/close", h.AdminCloseRound)
		admin.PUT("/markets/:id", h.AdminUpdateMarket)
		admin.DELETE("/markets/:id", h.AdminDeleteMarket)
		admin.PUT("/markets/:id/answer", h.AdminSetMarketAnswer)
		admin.GET("/matches/pending", h.AdminPendingMatches)
		admin.POST("/matches/:id/confirm", h.AdminConfirmMatch)
		admin.POST("/matches/:id/void", h.AdminVoidMatch)
		admin.GET("/event-days/:id/matches", h.AdminEventDayMatches)
		admin.GET("/matches/:id/players", h.AdminMatchPlayers)
		admin.GET("/settings", h.AdminGetSettings)
		admin.PUT("/settings", h.AdminSaveSettings)
	}
}

func SetupFantasyRoutes(r *gin.RouterGroup, app *api.Application) {
	fantasyRoutes := r.Group("/fantasy")
	{
		// Public Catalog & Leaderboards
		fantasyRoutes.GET("/season", app.Handlers.FantasyHandler.GetActiveSeason)
		fantasyRoutes.GET("/season/:id/gameweeks", app.Handlers.FantasyHandler.GetGameweeks)
		fantasyRoutes.GET("/season/:id/market", app.Handlers.FantasyHandler.ListPlayerMarket)
		fantasyRoutes.GET("/season/:id/market/filters", app.Handlers.FantasyHandler.ListMarketFilters)
		fantasyRoutes.GET("/season/:id/players/leaderboard", app.Handlers.FantasyHandler.GetPlayerLeaderboard)
		fantasyRoutes.GET("/season/:id/players/:player_id", app.Handlers.FantasyHandler.GetFantasyPlayerDetail)
		fantasyRoutes.GET("/carousel", app.Handlers.FantasyCarouselHandler.ListPublic)
		fantasyRoutes.GET("/players/:id/gameweek/:gwId/breakdown", app.Handlers.FantasyHandler.GetPlayerBreakdown)
		fantasyRoutes.GET("/players/:id/price-history", app.Handlers.FantasyHandler.GetPlayerPriceHistory)
		fantasyRoutes.GET("/players/:id/form", app.Handlers.FantasyHandler.GetPlayerForm)
		fantasyRoutes.GET("/leagues/public", app.Handlers.FantasyLeagueHandler.ListPublicLeagues)
		// Optional auth so a signed-in viewer's own rank comes back with the
		// table; anonymous visitors still get the public standings.
		fantasyRoutes.GET("/leagues/:id/leaderboard", commonAuth.OptionalTokenMiddleware(app.TokenMaker), app.Handlers.FantasyLeagueHandler.GetLeaderboard)
		// The terms of a league, read before committing to it. The by-code form
		// covers private leagues, which are never listed.
		fantasyRoutes.GET("/platform-cut", app.Handlers.FantasyPayoutHandler.GetPlatformCut)
		fantasyRoutes.GET("/leagues/preview", commonAuth.OptionalTokenMiddleware(app.TokenMaker), app.Handlers.FantasyPayoutHandler.GetLeagueJoinPreviewByCode)
		fantasyRoutes.GET("/leagues/:id/preview", commonAuth.OptionalTokenMiddleware(app.TokenMaker), app.Handlers.FantasyPayoutHandler.GetLeagueJoinPreview)
		fantasyRoutes.GET("/season/:id/leaderboard", commonAuth.OptionalTokenMiddleware(app.TokenMaker), app.Handlers.FantasyLeagueHandler.GetOverallLeaderboard)
		fantasyRoutes.GET("/teams/:team_id/gameweeks/:gw_id", commonAuth.OptionalTokenMiddleware(app.TokenMaker), app.Handlers.FantasyHandler.GetTeamLineup)
		fantasyRoutes.GET("/seasons/:season_id/gameweeks/:gw_id/report", app.Handlers.FantasyHandler.GetGameweekReport)

		// Webhook (Unauthenticated, HMAC signature validated)
		fantasyRoutes.POST("/leagues/webhook", app.Handlers.PaystackWebhookHandler.Webhook)

		// Authenticated User Operations
		protected := fantasyRoutes.Group("")
		protected.Use(commonAuth.TokenMiddleware(app.TokenMaker))
		{
			protected.GET("/dashboard", app.Handlers.FantasyHandler.GetDashboard)
			protected.POST("/seasons/:id/enter", app.Handlers.FantasyHandler.EnterSeason)
			protected.POST("/lineups", app.Handlers.FantasyHandler.SaveLineup)
			protected.GET("/lineups/mine", app.Handlers.FantasyHandler.GetMyLineup)
			protected.GET("/points-history", app.Handlers.FantasyHandler.GetMyPointsHistory)

			protected.POST("/leagues", app.Handlers.FantasyLeagueHandler.CreateLeague)
			protected.GET("/leagues/mine", app.Handlers.FantasyLeagueHandler.ListMyLeagues)

			// Squad & trading: a manager owns players and buys and sells out of
			// a bank, then fields a lineup from what they own.
			protected.GET("/squad", app.Handlers.FantasySquadHandler.GetSquad)
			protected.POST("/squad/buy", app.Handlers.FantasySquadHandler.BuyPlayer)
			protected.POST("/squad/sell", app.Handlers.FantasySquadHandler.SellPlayer)
			protected.POST("/squad/transfers/confirm", app.Handlers.FantasySquadHandler.ConfirmTransfers)
			protected.POST("/leagues/:id/leave", app.Handlers.FantasyLeagueHandler.LeaveLeague)

			// Stricter limiter on the Paystack-initiating endpoints — guards
			// against runaway clients exhausting Paystack quota or spawning
			// orphan pending memberships.
			rls := commonAuth.RateLimitStruct{
				LimiterEnabled: true,
				Rps:            5,
				Burst:          10,
			}
			limitedLeagues := protected.Group("", commonAuth.RateLimit(rls))
			{
				limitedLeagues.POST("/leagues/join", app.Handlers.Idempotency, app.Handlers.FantasyLeagueHandler.JoinLeague)
				limitedLeagues.POST("/leagues/verify", app.Handlers.FantasyLeagueHandler.VerifyLeaguePayment)

				// Withdrawals move real money out, so they sit behind the same
				// stricter limiter as the pay-in endpoints.
				limitedLeagues.POST("/payouts", app.Handlers.FantasyPayoutHandler.RequestPayout)

				// Moving prize winnings into the spend wallet is one-way, so it gets
				// the same limiter.
				limitedLeagues.POST("/wallet/transfer-to-wallet", app.Handlers.Idempotency, app.Handlers.FantasyPayoutHandler.TransferToWallet)
			}

			protected.GET("/wallet", app.Handlers.FantasyPayoutHandler.GetWallet)
			protected.GET("/payouts", app.Handlers.FantasyPayoutHandler.ListMyPayouts)
			protected.POST("/payouts/:id/cancel", app.Handlers.FantasyPayoutHandler.CancelPayout)
		}
	}

	// Admin Fantasy Operations
	adminFantasy := r.Group("/admin/fantasy")
	adminFantasy.Use(commonAuth.TokenMiddleware(app.TokenMaker), middlewares.FeatureAccessMiddleware(app.RoleService, "fantasy"))
	{
		adminFantasy.GET("/seasons", app.Handlers.FantasyHandler.AdminListSeasons)
		adminFantasy.POST("/seasons", app.Handlers.FantasyHandler.AdminCreateSeason)
		adminFantasy.POST("/seasons/:id/activate", app.Handlers.FantasyHandler.AdminActivateSeason)
		adminFantasy.DELETE("/seasons/:id", app.Handlers.FantasyHandler.AdminDeleteSeason)
		adminFantasy.POST("/seasons/:id/gameweeks", app.Handlers.FantasyHandler.AdminCreateGameweek)
		adminFantasy.GET("/seasons/:id/match-days", app.Handlers.FantasyHandler.AdminGetScheduledMatchDays)
		adminFantasy.POST("/seasons/:id/gameweeks/auto-schedule", app.Handlers.FantasyHandler.AdminAutoScheduleGameweeks)
		adminFantasy.POST("/seasons/:id/prices/initialize", app.Handlers.FantasyHandler.AdminInitializePrices)
		adminFantasy.GET("/seasons/:id/prices", app.Handlers.FantasyHandler.AdminListPlayerPrices)
		adminFantasy.PUT("/seasons/:id/prices/:playerId", app.Handlers.FantasyHandler.AdminOverridePlayerPrice)
		adminFantasy.POST("/gameweeks/:id/finalize", app.Handlers.FantasyHandler.AdminFinalizeGameweek)
		adminFantasy.POST("/gameweeks/:id/deadline", app.Handlers.FantasyHandler.AdminUpdateGameweekDeadline)
		adminFantasy.DELETE("/gameweeks/:id", app.Handlers.FantasyHandler.AdminDeleteGameweek)

		// Oversight
		adminFantasy.GET("/seasons/:id/overview", app.Handlers.FantasyPayoutHandler.AdminGetOverview)
		adminFantasy.GET("/seasons/:id/managers", app.Handlers.FantasyPayoutHandler.AdminListManagers)
		adminFantasy.GET("/seasons/:id/leagues", app.Handlers.FantasyPayoutHandler.AdminListLeagues)
		adminFantasy.POST("/seasons/:id/settle", app.Handlers.FantasyPayoutHandler.AdminSettleSeason)
		adminFantasy.POST("/seasons/:id/complete", app.Handlers.FantasyPayoutHandler.AdminCompleteSeason)

		// League finance & prize settlement
		adminFantasy.GET("/leagues/:id/finance", app.Handlers.FantasyPayoutHandler.AdminGetLeagueFinance)
		adminFantasy.GET("/leagues/:id/members", app.Handlers.FantasyPayoutHandler.AdminListLeagueMembers)
		adminFantasy.PUT("/leagues/:id/prizes", app.Handlers.FantasyPayoutHandler.AdminSetPrizeStructure)
		adminFantasy.POST("/leagues/:id/settle", app.Handlers.FantasyPayoutHandler.AdminSettleLeague)

		// Payout queue
		adminFantasy.GET("/payouts", app.Handlers.FantasyPayoutHandler.AdminListPayouts)
		adminFantasy.GET("/owed", app.Handlers.FantasyPayoutHandler.AdminGetMoneyOwed)
		adminFantasy.PUT("/payouts/:id/status", app.Handlers.FantasyPayoutHandler.AdminUpdatePayoutStatus)
		adminFantasy.GET("/users/:id/wallet", app.Handlers.FantasyPayoutHandler.AdminGetUserWallet)
	}
}

func SetupTOTWRoutes(r *gin.RouterGroup, app *api.Application) {
	totwRoutes := r.Group("/totw")
	{
		totwRoutes.GET("/latest", app.Handlers.TOTWHandler.GetLatestPublishedTOTW)
		totwRoutes.GET("/archive", app.Handlers.TOTWHandler.ListTOTWArchive)
		totwRoutes.GET("/:id", app.Handlers.TOTWHandler.GetPublicTOTWByID)
	}

	// Player of the Week fan vote. Anyone can view (a logged-in viewer also sees
	// their own vote); only logged-in users can vote.
	potwRoutes := r.Group("/potw")
	{
		optional := commonAuth.OptionalTokenMiddleware(app.TokenMaker)
		potwRoutes.GET("", app.Handlers.POTWHandler.ListPolls)
		potwRoutes.GET("/winners", app.Handlers.POTWHandler.ListWinners)
		potwRoutes.GET("/current", optional, app.Handlers.POTWHandler.GetCurrentPoll)
		potwRoutes.GET("/:id", optional, app.Handlers.POTWHandler.GetPoll)
		// One vote per account is enforced in the database; these caps stop a
		// single account or address hammering the endpoint. The IP cap is loose on
		// purpose: mobile carriers put many fans behind one address.
		potwRoutes.POST("/:id/vote",
			commonAuth.TokenMiddleware(app.TokenMaker),
			middlewares.WindowLimit("vote", 20, time.Hour, middlewares.ByUser),
			middlewares.WindowLimit("vote", 300, time.Hour, middlewares.ByIP),
			app.Handlers.POTWHandler.Vote)
	}
}

func SetupBadgeRoutes(r *gin.RouterGroup, app *api.Application) {
	badgeRoutes := r.Group("/badges")
	{
		badgeRoutes.GET("", app.Handlers.BadgeHandler.ListBadges)
		badgeRoutes.GET("/:id", app.Handlers.BadgeHandler.GetBadgeByID)
		badgeRoutes.GET("/players/:id", app.Handlers.BadgeHandler.GetPlayerBadges)
	}
}

// SetupSiteEventRoutes registers the public analytics beacon. It is capped per
// IP so one noisy client can't flood the table, and it is the only analytics
// route that needs no login — everything that reads the data is under /admin.
func SetupSiteEventRoutes(r *gin.RouterGroup, app *api.Application) {
	r.POST("/events", middlewares.WindowLimit("site-events", 120, time.Minute, middlewares.ByIP), app.Handlers.SiteEventsHandler.Track)
}
