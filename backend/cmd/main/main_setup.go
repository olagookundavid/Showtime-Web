package main

import (
	"context"
	"database/sql"
	"errors"
	"expvar"
	"flag"
	"fmt"
	"strconv"

	"pkg-common/infrastructure/queue"
	"pkg-common/token"
	"pkg-common/vcs"
	"showtime-backend/cmd/api"
	"showtime-backend/config"
	"showtime-backend/internal/broadcast"
	"showtime-backend/internal/handlers"
	"showtime-backend/internal/middlewares"
	"showtime-backend/internal/ports"
	"showtime-backend/internal/services"
	"showtime-backend/internal/storage"
	"showtime-backend/internal/transport"
	"showtime-backend/pkg/email"

	"pkg-common/logger"

	"github.com/redis/go-redis/v9"

	"os"
	"runtime"
	"time"

	sqlembed "showtime-backend/internal/sql"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"github.com/pressly/goose/v3"
	"github.com/robfig/cron"
)

var (
	version = vcs.Version()
)

func expvarSetup() {
	expvar.NewString("version").Set(version)
	expvar.Publish("goroutines", expvar.Func(func() any {
		return runtime.NumGoroutine()
	}))
	expvar.Publish("timestamp", expvar.Func(func() any {
		return time.Now().Unix()
	}))
}

func openDB(cfg config.Config, ctx context.Context) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(cfg.Db.Dsn)
	if err != nil {
		return nil, err
	}

	// Disable prepared statements for compatibility with PgBouncer in transaction mode
	poolConfig.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	// Size the pool explicitly. pgxpool defaults to max(4, numCPU) connections,
	// which on a small single instance silently caps throughput exactly when
	// launch-day traffic spikes. Driven by env so it can be tuned against the
	// DB/pooler limit without a redeploy.
	poolConfig.MaxConns = int32(envInt("DB_MAX_CONNS", 20))
	poolConfig.MinConns = int32(envInt("DB_MIN_CONNS", 2))
	poolConfig.MaxConnIdleTime = 5 * time.Minute

	// Opening a connection gets its own deadline, well inside the few seconds a
	// typical query allows itself. Without one, a database that is unreachable
	// rather than slow — a laptop waking from sleep, a network blip — leaves
	// every caller blocked until their own deadline expires, and they all report
	// a query timeout for what is really a connection problem.
	poolConfig.ConnConfig.ConnectTimeout = 5 * time.Second

	// Recycle connections rather than holding them forever. A connection that
	// survived a suspend is often dead on the other side, and the health check
	// is what notices before a caller does.
	poolConfig.MaxConnLifetime = time.Hour
	poolConfig.HealthCheckPeriod = 30 * time.Second

	// Pin session timezone to Lagos so CURRENT_DATE / NOW() match the
	// timezone admins and users expect. Without this, on a UTC-hosted DB
	// (Koyeb default), events would appear/disappear an hour around
	// midnight Lagos time and game-day cut-offs would land on the wrong day.
	poolConfig.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "SET TIME ZONE 'Africa/Lagos'")
		return err
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, err
	}
	return pool, nil
}

func displayVersion(flagStr string) {
	displayVersion := flag.Bool(flagStr, false, "Display version and exit")
	flag.Parse()
	if *displayVersion {
		fmt.Printf("Version:\t%s\n", version)
		os.Exit(0)
	}
}

func loadDbUrl(log *logger.Logger) string {
	godotenv.Load()
	dbUrl := os.Getenv("DB_URL")
	if dbUrl == "" {
		log.Fatal("DB_URL env variable missing", nil)
	}
	return dbUrl
}

func loadPort() int {
	port, err := strconv.Atoi(os.Getenv("PORT"))
	if err != nil {
		port = 8080
	}
	return port
}

// envInt reads an int env var, falling back to def when unset/invalid.
func envInt(key string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

// envFloat reads a float env var, falling back to def when unset/invalid.
func envFloat(key string, def float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(key), 64); err == nil {
		return v
	}
	return def
}

// envBool reads a bool env var. Only the literal "false" disables; any other
// value (including unset) yields def — so a flag that defaults true stays true
// unless explicitly turned off.
func envBool(key string, def bool) bool {
	switch os.Getenv(key) {
	case "true":
		return true
	case "false":
		return false
	default:
		return def
	}
}

func loadModeEnv() bool {
	godotenv.Load()
	return (os.Getenv("IS_PROD")) == "true"
}

func loadTokenDetails(log *logger.Logger) map[string]string {

	godotenv.Load()
	tokenKey := os.Getenv("TOKEN_KEY")
	accessTokenDuration := os.Getenv("ACCESS_TOKEN_DURATION")

	if tokenKey == "" || accessTokenDuration == "" {
		log.Fatal("Couldn't load token details", nil)
	}
	tokenMap := map[string]string{
		"token_key":             tokenKey,
		"access_token_duration": accessTokenDuration,
	}
	return tokenMap
}

func flagSetup(dbUrl, env string, tokenDeets map[string]string) *config.Config {

	var cfg config.Config

	//env and port
	flag.IntVar(&cfg.Port, "port", loadPort(), "API server port")
	flag.StringVar(&cfg.Env, "env", env, "Environment (dev|prod)")
	//db and settings
	flag.StringVar(&cfg.Db.Dsn, "db-dsn", dbUrl, "PostgreSQL DSN")
	// Rate limiter driven by env so it's actually ON in prod (the previous
	// default of disabled left every non-auth/non-checkout endpoint open to
	// floods on a scale-to-zero instance). Defaults are generous enough that
	// normal users never hit them; the stricter per-route limiters on
	// auth/purchase/checkout still apply on top.
	flag.Float64Var(&cfg.Limiter.Rps, "limiter-rps", envFloat("LIMITER_RPS", 20), "Rate limiter maximum requests per second")
	flag.IntVar(&cfg.Limiter.Burst, "limiter-burst", envInt("LIMITER_BURST", 40), "Rate limiter maximum burst")
	flag.BoolVar(&cfg.Limiter.Enabled, "limiter-enabled", envBool("LIMITER_ENABLED", true), "Enable rate limiter")

	//tokenDeets
	flag.StringVar(&cfg.Token.TokenKey, "token-key", tokenDeets["token_key"], "Token Key")
	flag.StringVar(&cfg.Token.AccessTokenDuration, "access-token-duration", tokenDeets["access_token_duration"], "Access Token Duration")
	flag.StringVar(&cfg.Token.RefreshTokenDuration, "refresh-token-duration", tokenDeets["refresh_token_duration"], "Refresh Token Duration")

	return &cfg
}

// cronjobs wires up and starts the background scheduler. All jobs share ctx so a
// shutdown that cancels ctx aborts any in-flight job (releasing its DB
// connection) instead of leaving pool.Close() to block forever. The scheduler
// and its cancel func are stored on app so shutdown can stop them.
func cronjobs(app *api.Application, ctx context.Context, cancel context.CancelFunc) {
	c := cron.New()

	// unreachableDB reports whether err means the job never got to talk to the
	// database, as opposed to the database answering with a problem.
	//
	// A *pgconn.ConnectError is unambiguous: the dial or startup handshake did
	// not complete. A bare DeadlineExceeded is the same class of failure seen
	// one layer up — with the shared context still live, the only deadline left
	// is the per-query one, so the database took too long to answer rather than
	// answering wrongly. Neither says anything about the job's own logic.
	unreachableDB := func(err error) bool {
		var connErr *pgconn.ConnectError
		return errors.As(err, &connErr) || errors.Is(err, context.DeadlineExceeded)
	}

	// run wraps a scheduled job so every one behaves the same way about the
	// three things they all have to get right.
	//
	// It skips if the shared context is already done, and does not report a
	// failure as an error when the cause is that context going away. Shutdown
	// cancels this context deliberately to free the DB connection a running job
	// is holding, so the job's query failing is the intended outcome of
	// stopping the server, not a fault. Logging it at error with a stack trace
	// made an orderly shutdown look like a crash.
	//
	// It also logs an unreachable database at warn rather than error. The
	// logger attaches a stack trace from error upwards, and a stack trace
	// through cron's internals says nothing useful about a database that was
	// briefly not there — a dev laptop in a Power Nap wake window, or a blip in
	// front of a pooler. The job is scheduled, so the next tick retries anyway.
	// A query that genuinely fails still logs at error.
	run := func(name string, job func(context.Context) error) func() {
		return func() {
			if ctx.Err() != nil {
				return
			}
			if err := job(ctx); err != nil {
				if ctx.Err() != nil {
					app.Logger.Info(fmt.Sprintf("%s stopped early: server is shutting down", name), nil)
					return
				}
				if unreachableDB(err) {
					app.Logger.Warn(fmt.Sprintf("%s skipped: database unreachable, retrying on next tick: %v", name, err), nil)
					return
				}
				app.Logger.Error(fmt.Sprintf("%s failed: %v", name, err), nil)
			}
		}
	}

	// add registers a job using standard 5-field crontab semantics.
	//
	// It exists because cron v1's AddFunc parses with a leading seconds field
	// and an optional day-of-week, so a 5-field spec is accepted but shifted
	// one place: "*/5 * * * *" schedules every 5 *seconds*, and "0 0 * * *"
	// runs hourly rather than at midnight. That turned three DB-backed jobs
	// into a tight loop that exhausted the connection pool and then reported
	// itself as a connect timeout. ParseStandard reads these specs the way
	// crontab(5) does.
	//
	// A spec that fails to parse is fatal at boot on purpose: AddFunc's error
	// was previously discarded, which let a bad spec disable a job silently.
	add := func(spec, name string, job func(context.Context) error) {
		sched, err := cron.ParseStandard(spec)
		if err != nil {
			app.Logger.Fatal(fmt.Sprintf("invalid cron spec %q for %s: %v", spec, name, err), nil)
			return
		}
		c.Schedule(sched, cron.FuncJob(run(name, job)))
	}

	// Run every day at midnight (00:00)
	add("0 0 * * *", "Ticket expiration", func(ctx context.Context) error {
		return app.TicketService.ExpirePastTickets(ctx)
	})

	// Send match-day reminders that have come due. Rows are claimed with
	// SKIP LOCKED, so overlapping ticks or a second instance cannot double-send.
	add("*/5 * * * *", "Ticket reminders", func(ctx context.Context) error {
		return app.TicketService.ProcessDueReminders(ctx)
	})

	// Run daily at 01:00 AM to cleanup OTPs
	add("0 1 * * *", "OTP cleanup", func(ctx context.Context) error {
		return app.AuthService.CleanupExpiredOTPs(ctx)
	})

	// Run daily at 02:00 AM to sweep orphaned images from object storage.
	// No-op unless R2_GC_ENABLED=true; logs candidates only until R2_GC_DRY_RUN=false.
	add("0 2 * * *", "Image GC sweep", func(ctx context.Context) error {
		if app.ImageGCService == nil || !app.ImageGCService.Enabled {
			return nil
		}
		return app.ImageGCService.SweepOrphans(ctx)
	})

	// Run every 10 minutes to auto-expire contracts that reached match length
	add("*/10 * * * *", "Contract expiration check", func(ctx context.Context) error {
		if app.ContractService == nil {
			return nil
		}
		count, err := app.ContractService.CheckAndExpireContracts(ctx)
		if err == nil && count > 0 {
			app.Logger.Info(fmt.Sprintf("Auto-expired %d contracts", count), nil)
		}
		return err
	})

	// Mondays 07:00 UTC (08:00 Lagos): commissioners get the week's league-wide summary
	// of contracts in their last three matches or just expired. Team managers get
	// theirs from the expiry check above, as their own matches finish.
	add("0 7 * * 1", "Contract expiry digest", func(ctx context.Context) error {
		if app.ContractService == nil {
			return nil
		}
		return app.ContractService.SendLeagueExpiryDigest(ctx)
	})

	// Hourly: a cup round that finished a week ago and that no admin has
	// filled fills the next round's fixtures itself.
	add("20 * * * *", "Cup auto-fill", func(ctx context.Context) error {
		if app.MatchService == nil {
			return nil
		}
		return app.MatchService.AutoFillCupRounds(ctx)
	})

	// Run every 5 minutes to lock scheduled fantasy gameweeks and roll over unedited lineups
	add("*/5 * * * *", "Fantasy auto-lock job", func(ctx context.Context) error {
		if app.FantasyService == nil {
			return nil
		}
		return app.FantasyService.AutoLockGameweeks(ctx)
	})

	// Every 5 minutes, nudge (bell + email) managers who have not set, finished or
	// published their lineup for a gameweek whose deadline is within 24 hours. The
	// 24-hour mark decides when it goes out, so the cadence only sets how close to
	// it; the per-team, per-gameweek claim in RemindIncompleteLineups means each
	// team is reminded once for each gameweek, however often this runs.
	add("*/5 * * * *", "Fantasy lineup reminder", func(ctx context.Context) error {
		if app.FantasyService == nil {
			return nil
		}
		return app.FantasyService.RemindIncompleteLineups(ctx)
	})

	// Run every minute to close Player of the Week votes whose deadline has passed
	// and crown the winner. Page loads also finalize the poll they show; this makes
	// sure the badge and Team of the Week update even if nobody visits.
	add("* * * * *", "Player of the Week finalize", func(ctx context.Context) error {
		if app.POTWService == nil {
			return nil
		}
		n, err := app.POTWService.FinalizeDuePolls(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			app.Logger.Info(fmt.Sprintf("Finalized %d Player of the Week vote(s)", n), nil)
		}
		// Then tell fans about votes that just opened or were just decided.
		sent, err := app.POTWService.AnnouncePolls(ctx)
		if sent > 0 {
			app.Logger.Info(fmt.Sprintf("Sent %d Player of the Week announcement(s)", sent), nil)
		}
		return err
	})

	// Run every 2 minutes to score live fantasy matches and auto-finalize completed gameweeks.
	// Built-in smart guard: skips immediately (< 1ms) with zero work on weekdays when no match day is active.
	add("*/2 * * * *", "Fantasy match-day ticker", func(ctx context.Context) error {
		if app.FantasyService == nil {
			return nil
		}
		return app.FantasyService.AutoScoreAndFinalizeMatchDays(ctx)
	})

	// Every 10 minutes, free the stock held by wallet orders whose payment never
	// happened (the server stopped between creating the order and paying for it).
	add("*/10 * * * *", "Stale wallet orders", func(ctx context.Context) error {
		if app.Handlers.StaleOrders == nil {
			return nil
		}
		n, err := app.Handlers.StaleOrders.AbandonStaleWalletOrders(ctx)
		if n > 0 {
			app.Logger.Info(fmt.Sprintf("Released %d unpaid wallet order(s)", n), nil)
		}
		return err
	})

	app.Logger.Info("Starting scheduler...", nil)
	c.Start()

	app.Cron = c
	app.CronCancel = cancel
}

func runMigrations(dsn string, log *logger.Logger) {

	goose.SetLogger(log) // Optional: use default logger

	sqlDB, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatal(fmt.Sprintf("failed to open DB for migrations: %v", err), nil)
	}
	defer sqlDB.Close()

	if err := goose.SetDialect("postgres"); err != nil {
		log.Fatal(fmt.Sprintf("goose dialect error: %v", err), nil)
	}

	migrationsDir := "migrations"

	goose.SetBaseFS(sqlembed.EmbedMigrations)
	if err := goose.Up(sqlDB, migrationsDir); err != nil {
		log.Fatal(fmt.Sprintf("failed to apply migrations: %v", err), nil)
	}

	log.Info("Migrations applied successfully.", nil)
}

func redisSetup() *redis.Client {
	redisAddr := os.Getenv("REDIS_URL")
	redisPass := os.Getenv("REDIS_PASS")

	return redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: redisPass,
		DB:       0,
	})
}

func ExampleQueueProducer(log *logger.Logger) queue.MessagePublisher {
	rabbitMqUrl := os.Getenv("RABBIT_MQ_URL")
	examplePub, err := queue.NewRabbitMQPublisher(rabbitMqUrl, "example_topic")
	if err != nil {
		log.Fatal(err.Error(), nil)
	}
	return examplePub
}

// wireDependencies initializes and injects all dependencies (Repository -> Service -> Handler)
// returning the fully assembled Handlers struct, the AuditService, and the TicketService.
func wireDependencies(pool *pgxpool.Pool, tokenMaker token.Maker, log *logger.Logger) (handlers.Handlers, services.IAuditService, services.IAuthService, services.IRoleService, services.ITeamManagerService, *services.TicketService, ports.StorageService, services.IContractService, services.ITransferService, services.INotificationService, services.ITransferWindowService, services.IFantasyService, services.IBadgeService, services.ITOTWService, services.IPOTWService, *broadcast.Hub, services.ISiteEventsService, services.IMatchService) {
	// Infrastructure
	auditRepo := ports.NewAuditRepository(pool)
	authRepo := ports.NewAuthRepository(pool)
	roleRepo := ports.NewRoleRepository(pool)
	newsRepo := ports.NewNewsRepository(pool)
	matchRepo := ports.NewMatchRepository(pool)
	playerRepo := ports.NewPlayerRepository(pool)
	eventDayRepo := ports.NewEventDayRepository(pool)
	productRepo := ports.NewTicketProductRepository(pool)
	scheduledEmailRepo := ports.NewScheduledEmailRepository(pool)
	seasonPassRepo := ports.NewSeasonPassRepository(pool)
	ticketRepo := ports.NewTicketRepository(pool)
	tmRepo := ports.NewTeamManagerRepository(pool)
	analyticsRepo := ports.NewAnalyticsRepository(pool)
	siteEventsRepo := ports.NewSiteEventsRepository(pool)
	tmAllocRepo := ports.NewTeamTicketAllocationRepository(pool)
	statsRepo := ports.NewStatsRepository(pool)
	inventoryRepo := ports.NewInventoryRepository(pool)
	storeRepo := ports.NewStoreRepository(pool)
	importRepo := ports.NewImportRepository(pool)
	heroSlideRepo := ports.NewHeroSlideRepository(pool)
	fantasyCarouselRepo := ports.NewFantasyCarouselRepository(pool)
	faqRepo := ports.NewFAQRepository(pool)
	mediaRepo := ports.NewMediaRepository(pool)
	seasonRepo := ports.NewSeasonRepository(pool)
	playRepo := ports.NewPlayRepository(pool)
	appSettingRepo := ports.NewAppSettingRepository(pool)

	// Transfer & Contract System Repositories
	contractRepo := ports.NewContractRepository(pool)
	transferRepo := ports.NewTransferRepository(pool)
	windowRepo := ports.NewTransferWindowRepository(pool)
	notifRepo := ports.NewNotificationRepository(pool)
	claimRepo := ports.NewClaimRepository(pool)
	commentRepo := ports.NewCommentRepository(pool)
	discountRepo := ports.NewDiscountRepository(pool)

	// Fantasy Repositories
	fantasyRepo := ports.NewFantasyRepository(pool)
	fantasySquadRepo := ports.NewFantasySquadRepository(pool)
	fantasyLeagueRepo := ports.NewFantasyLeagueRepository(pool)
	fantasyPayoutRepo := ports.NewFantasyPayoutRepository(pool)

	// Badge & TOTW Repositories
	badgeRepo := ports.NewBadgeRepository(pool)
	totwRepo := ports.NewTOTWRepository(pool)

	// External Clients
	paystackClient := services.NewPaystackClient()
	storageService, err := storage.NewR2StorageService()
	if err != nil {
		log.Fatal(fmt.Sprintf("FATAL: R2 Storage Service failed to initialize. Check R2 environment variables. Error: %v", err), nil)
	}

	// Services
	auditService := services.NewAuditService(auditRepo, authRepo)
	emailService := email.NewResendService() // Move this up
	roleService := services.NewRoleService(roleRepo, authRepo)
	authService := services.NewAuthService(authRepo, playerRepo, tokenMaker, emailService, roleService).WithContactSyncer(emailService)
	notifService := services.NewNotificationService(notifRepo)
	windowService := services.NewTransferWindowService(windowRepo)
	digestRepo := ports.NewContractDigestRepository(pool)
	appSettingService := services.NewAppSettingService(appSettingRepo, digestRepo)
	contractService := services.NewContractService(contractRepo, playerRepo, notifService, auditService,
		services.NewContractDigestService(digestRepo, emailService, notifService, appSettingService), appSettingService)
	transferService := services.NewTransferService(transferRepo, contractRepo, playerRepo, windowRepo, notifService, tmRepo, appSettingService)
	claimService := services.NewClaimService(claimRepo, tmRepo, notifService, emailService, tokenMaker)
	commentService := services.NewCommentService(commentRepo, newsRepo, matchRepo)
	discountService := services.NewDiscountService(discountRepo)

	newsService := services.NewNewsService(newsRepo, storageService)
	matchService := services.NewMatchService(matchRepo, storageService, contractService)
	playerService := services.NewPlayerService(playerRepo, storageService)
	ticketService := services.NewTicketService(eventDayRepo, productRepo, ticketRepo, scheduledEmailRepo, seasonPassRepo, matchRepo, paystackClient, emailService, discountService, discountRepo).WithUserPhoneSaver(authRepo).WithContactSyncer(emailService)
	tmService := services.NewTeamManagerService(tmRepo, authRepo, roleService)
	analyticsService := services.NewAnalyticsService(authRepo, ticketRepo, analyticsRepo)
	siteEventsService := services.NewSiteEventsService(siteEventsRepo)
	tmAllocService := services.NewTeamTicketAllocationService(tmAllocRepo, ticketRepo, productRepo, ticketService)

	// Player tickets: saving a team sheet hands every player named on it a ticket,
	// and the gate shows which player a code belongs to.
	playerTicketRepo := ports.NewPlayerTicketRepository(pool)
	playerTicketService := services.NewPlayerTicketService(playerTicketRepo, ticketRepo, ticketService)
	ticketService.WithPlayerHolders(playerTicketRepo)
	if ms, ok := matchService.(*services.MatchService); ok {
		ms.WithPlayerTickets(playerTicketService)
	}
	statsService := services.NewStatsService(statsRepo, matchRepo)
	inventoryService := services.NewInventoryService(inventoryRepo)
	storeService := services.NewStoreService(storeRepo, paystackClient, emailService, storageService, discountService, discountRepo, authRepo)
	importService := services.NewImportService(importRepo, matchRepo)
	heroSlideService := services.NewHeroSlideService(heroSlideRepo, newsRepo)
	faqService := services.NewFAQService(faqRepo)
	mediaService := services.NewMediaService(mediaRepo, storageService)
	seasonService := services.NewSeasonService(seasonRepo)
	playService := services.NewPlayService(playRepo, matchRepo, statsRepo)

	fantasyService := services.NewFantasyService(fantasyRepo, fantasyLeagueRepo, playerRepo, matchRepo, fantasySquadRepo)

	// Lets the fantasy lineup reminder (RemindIncompleteLineups) notify and
	// email managers. Optional by design: the maintenance CLIs build a
	// FantasyService without ever calling these setters.
	if fs, ok := fantasyService.(*services.FantasyService); ok {
		fs.WithNotificationService(notifService).WithEmail(emailService).WithUsers(authRepo)
	}

	if ps, ok := playService.(*services.PlayService); ok {
		ps.WithFantasyService(fantasyService)
	}

	// Fan predictions: regraded whenever a match's plays, score, status or team
	// sheet change. Wired after the services it hooks into, like fantasy above.
	predictionService := services.NewPredictionService(ports.NewPredictionRepository(pool))
	if ps, ok := playService.(*services.PlayService); ok {
		ps.WithPredictions(predictionService)
	}
	if ms, ok := matchService.(*services.MatchService); ok {
		ms.WithPredictions(predictionService)
	}

	// A fantasy gameweek is one date the competition plays on, so editing a
	// fixture can change the season's shape. Wired after both exist because the
	// dependency runs the other way during construction.
	if ms, ok := matchService.(*services.MatchService); ok {
		ms.WithFantasyResync(fantasyService, log)
	}

	fantasyLeagueService := services.NewFantasyLeagueService(fantasyLeagueRepo, fantasyRepo, fantasyPayoutRepo, authRepo, paystackClient)
	fantasyPayoutService := services.NewFantasyPayoutService(fantasyPayoutRepo, fantasyLeagueRepo, fantasyRepo, appSettingRepo)

	// Transport / Handlers
	authHandler := transport.NewAuthHandler(authService)
	roleHandler := transport.NewRoleHandler(roleService)
	newsHandler := transport.NewNewsHandler(newsService)
	matchHandler := transport.NewMatchHandler(matchService)
	playerHandler := transport.NewPlayerHandler(playerService, contractService, authRepo)
	ticketHandler := transport.NewTicketHandler(ticketService, paystackClient)
	tmHandler := transport.NewTeamManagerHandler(tmService, matchService)
	analyticsHandler := transport.NewAnalyticsHandler(analyticsService)
	siteEventsHandler := transport.NewSiteEventsHandler(siteEventsService)
	tmAllocHandler := transport.NewTeamTicketAllocationHandler(tmAllocService)
	statsHandler := transport.NewStatsHandler(statsService)
	inventoryHandler := transport.NewInventoryHandler(inventoryService)
	uploadHandler := transport.NewUploadHandler(storageService, log)
	storeHandler := transport.NewStoreHandler(storeService, paystackClient)
	importHandler := transport.NewImportHandler(importService)
	heroSlideHandler := transport.NewHeroSlideHandler(heroSlideService)
	fantasyCarouselHandler := transport.NewFantasyCarouselHandler(
		services.NewFantasyCarouselService(fantasyCarouselRepo, newsService, newsRepo))
	faqHandler := transport.NewFAQHandler(faqService)
	mediaHandler := transport.NewMediaHandler(mediaService)
	seasonHandler := transport.NewSeasonHandler(seasonService)
	playHandler := transport.NewPlayHandler(playService)
	contractHandler := transport.NewContractHandler(contractService, authRepo, auditService)
	transferHandler := transport.NewTransferHandler(transferService, windowService, playerRepo)
	notifHandler := transport.NewNotificationHandler(notifService)
	appSettingHandler := transport.NewAppSettingHandler(appSettingService)
	claimHandler := transport.NewClaimHandler(claimService)
	commentHandler := transport.NewCommentHandler(commentService, roleService)
	discountHandler := transport.NewDiscountHandler(discountService, storeService, productRepo)

	reliveService := services.NewReliveService(appSettingRepo)
	reliveHandler := transport.NewReliveHandler(reliveService)

	liveService := services.NewLiveService(appSettingRepo)
	liveHandler := transport.NewLiveHandler(liveService)

	fantasyHandler := transport.NewFantasyHandler(fantasyService)
	fantasyLeagueHandler := transport.NewFantasyLeagueHandler(fantasyLeagueService)
	fantasyPayoutHandler := transport.NewFantasyPayoutHandler(fantasyPayoutService)
	fantasySquadHandler := transport.NewFantasySquadHandler(
		services.NewFantasySquadService(fantasySquadRepo, fantasyRepo),
	)

	badgeService := services.NewBadgeService(badgeRepo)
	totwService := services.NewTOTWService(totwRepo, badgeService, newsRepo)
	potwRepo := ports.NewPOTWRepository(pool)
	potwService := services.NewPOTWService(potwRepo, totwRepo, badgeService, authRepo, notifRepo)
	totwService.SetPOTWPollChecker(potwRepo)

	badgeHandler := transport.NewBadgeHandler(badgeService)
	totwHandler := transport.NewTOTWHandler(totwService)
	potwHandler := transport.NewPOTWHandler(potwService)

	broadcastRepo := ports.NewBroadcastStateRepository(pool)
	broadcastHub := broadcast.NewHub(broadcastRepo)
	// Sync the on-air scoreboard to the match record and tell anyone watching
	// (AdminMatches, the public match pages) as soon as the producer changes it.
	broadcastHub.OnScoreChange = func(matchID string, home, away int) {
		if err := matchService.SetMatchScore(context.Background(), matchID, home, away); err != nil {
			log.Error("failed to sync broadcast score to match", map[string]interface{}{"match_id": matchID, "error": err.Error()})
			return
		}
		services.GlobalSSEBroker.Broadcast(matchID, "score_updated", map[string]int{"home_score": home, "away_score": away})
	}
	broadcastHandler := broadcast.NewBroadcastHandler(broadcastHub, matchService, playService, statsService, broadcastRepo)

	h := handlers.NewHandlers(
		authHandler, roleHandler, newsHandler, matchHandler, playerHandler,
		ticketHandler, tmHandler, analyticsHandler, siteEventsHandler, tmAllocHandler, statsHandler,
		inventoryHandler, uploadHandler, storeHandler, importHandler,
		heroSlideHandler, fantasyCarouselHandler, faqHandler, mediaHandler, seasonHandler, playHandler, reliveHandler,
		contractHandler, transferHandler, notifHandler, appSettingHandler,
		claimHandler, commentHandler, discountHandler, liveHandler,
		fantasyHandler, fantasyLeagueHandler, fantasyPayoutHandler, fantasySquadHandler,
		badgeHandler, totwHandler, potwHandler, broadcastHandler,
	)
	h.PredictionHandler = transport.NewPredictionHandler(predictionService)
	h.PlayerTicketHandler = transport.NewPlayerTicketHandler(playerTicketService)
	h.AuditHandler = transport.NewAuditHandler(auditService)
	h.LeadHandler = transport.NewLeadHandler(
		services.NewLeadService(ports.NewLeadRepository(pool)).WithContactSyncer(emailService))
	// The spend wallet: top-ups through Paystack, spent on vouchers and more.
	walletRepo := ports.NewWalletRepository(pool)
	walletService := services.NewWalletService(walletRepo, paystackClient, authRepo, appSettingRepo).
		WithEmail(emailService)
	h.WalletHandler = transport.NewWalletHandler(walletService)
	ticketService.WithWallet(walletService) // tickets can be paid from the wallet
	// Fantasy league entry fees can be paid from the wallet. The league service was
	// built earlier, but it is a pointer, so the handler already holds this instance.
	if ls, ok := fantasyLeagueService.(*services.FantasyLeagueService); ok {
		ls.WithWallet(walletService)
	}
	// Store orders can be paid from the wallet too (same pointer trick).
	if ss, ok := storeService.(*services.StoreService); ok {
		ss.WithWallet(walletService)
		h.StaleOrders = ss
	}

	voucherRepo := ports.NewVoucherRepository(pool)
	voucherService := services.NewVoucherService(voucherRepo, authRepo, walletService).WithEmail(emailService).WithNotifications(notifService)
	h.VoucherHandler = transport.NewVoucherHandler(voucherService)
	h.Idempotency = middlewares.Idempotency(ports.NewIdempotencyRepository(pool))
	// One Paystack webhook for every kind of payment: Paystack calls a single URL.
	h.PaystackWebhookHandler = transport.NewPaystackWebhookHandler(
		paystackClient.GetSecretKey,
		ticketRepo, ticketService,
		storeRepo, storeService,
		fantasyLeagueRepo, fantasyLeagueService,
		walletRepo, walletService,
	)
	return h, auditService, authService, roleService, tmService, ticketService, storageService, contractService, transferService, notifService, windowService, fantasyService, badgeService, totwService, potwService, broadcastHub, siteEventsService, matchService
}
