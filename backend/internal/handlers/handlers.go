package handlers

import (
	"context"

	"github.com/gin-gonic/gin"

	"showtime-backend/internal/broadcast"
	"showtime-backend/internal/transport"
)

type Handlers struct {
	AuthHandler                 transport.IAuthHandler
	RoleHandler                 transport.IRoleHandler
	NewsHandler                 transport.INewsHandler
	MatchHandler                transport.IMatchHandler
	PlayerHandler               transport.IPlayerHandler
	TicketHandler               transport.ITicketHandler
	TeamManagerHandler          transport.ITeamManagerHandler
	AnalyticsHandler            transport.IAnalyticsHandler
	SiteEventsHandler           transport.ISiteEventsHandler
	TeamTicketAllocationHandler transport.ITeamTicketAllocationHandler
	PlayerTicketHandler         transport.IPlayerTicketHandler
	AuditHandler                transport.IAuditHandler
	PaystackWebhookHandler      *transport.PaystackWebhookHandler
	LeadHandler                 *transport.LeadHandler
	WalletHandler               transport.IWalletHandler
	VoucherHandler              transport.IVoucherHandler
	// Idempotency makes money-moving requests that carry an Idempotency-Key
	// happen once (middlewares.Idempotency). Place it after the token middleware.
	Idempotency gin.HandlerFunc
	// StaleOrders cleans up store orders left unpaid by a crash (see cronjobs).
	StaleOrders interface {
		AbandonStaleWalletOrders(ctx context.Context) (int, error)
	}
	StatsHandler           transport.IStatsHandler
	InventoryHandler       transport.IInventoryHandler
	UploadHandler          transport.IUploadHandler
	StoreHandler           transport.IStoreHandler
	ImportHandler          transport.IImportHandler
	HeroSlideHandler       transport.IHeroSlideHandler
	FantasyCarouselHandler transport.IFantasyCarouselHandler
	FAQHandler             transport.IFAQHandler
	MediaHandler           transport.IMediaHandler
	SeasonHandler          transport.ISeasonHandler
	PlayHandler            transport.IPlayHandler
	PredictionHandler      transport.IPredictionHandler
	ReliveHandler          transport.IReliveHandler
	ContractHandler        transport.IContractHandler
	TransferHandler        transport.ITransferHandler
	NotificationHandler    transport.INotificationHandler
	AppSettingHandler      transport.IAppSettingHandler
	ClaimHandler           transport.IClaimHandler
	CommentHandler         transport.ICommentHandler
	DiscountHandler        transport.IDiscountHandler
	LiveHandler            transport.ILiveHandler
	FantasyHandler         transport.IFantasyHandler
	FantasyLeagueHandler   transport.IFantasyLeagueHandler
	FantasySquadHandler    transport.IFantasySquadHandler
	FantasyPayoutHandler   transport.IFantasyPayoutHandler
	BadgeHandler           transport.IBadgeHandler
	TOTWHandler            transport.ITOTWHandler
	POTWHandler            transport.IPOTWHandler
	BroadcastHandler       broadcast.IBroadcastHandler
}

func NewHandlers(
	authHandler transport.IAuthHandler,
	roleHandler transport.IRoleHandler,
	newsHandler transport.INewsHandler,
	matchHandler transport.IMatchHandler,
	playerHandler transport.IPlayerHandler,
	ticketHandler transport.ITicketHandler,
	teamManagerHandler transport.ITeamManagerHandler,
	analyticsHandler transport.IAnalyticsHandler,
	siteEventsHandler transport.ISiteEventsHandler,
	teamTicketAllocationHandler transport.ITeamTicketAllocationHandler,
	statsHandler transport.IStatsHandler,
	inventoryHandler transport.IInventoryHandler,
	uploadHandler transport.IUploadHandler,
	storeHandler transport.IStoreHandler,
	importHandler transport.IImportHandler,
	heroSlideHandler transport.IHeroSlideHandler,
	fantasyCarouselHandler transport.IFantasyCarouselHandler,
	faqHandler transport.IFAQHandler,
	mediaHandler transport.IMediaHandler,
	seasonHandler transport.ISeasonHandler,
	playHandler transport.IPlayHandler,
	reliveHandler transport.IReliveHandler,
	contractHandler transport.IContractHandler,
	transferHandler transport.ITransferHandler,
	notificationHandler transport.INotificationHandler,
	appSettingHandler transport.IAppSettingHandler,
	claimHandler transport.IClaimHandler,
	commentHandler transport.ICommentHandler,
	discountHandler transport.IDiscountHandler,
	liveHandler transport.ILiveHandler,
	fantasyHandler transport.IFantasyHandler,
	fantasyLeagueHandler transport.IFantasyLeagueHandler,
	fantasyPayoutHandler transport.IFantasyPayoutHandler,
	fantasySquadHandler transport.IFantasySquadHandler,
	badgeHandler transport.IBadgeHandler,
	totwHandler transport.ITOTWHandler,
	potwHandler transport.IPOTWHandler,
	broadcastHandler broadcast.IBroadcastHandler,
) Handlers {
	return Handlers{
		AuthHandler:                 authHandler,
		RoleHandler:                 roleHandler,
		NewsHandler:                 newsHandler,
		MatchHandler:                matchHandler,
		PlayerHandler:               playerHandler,
		TicketHandler:               ticketHandler,
		TeamManagerHandler:          teamManagerHandler,
		AnalyticsHandler:            analyticsHandler,
		SiteEventsHandler:           siteEventsHandler,
		TeamTicketAllocationHandler: teamTicketAllocationHandler,
		StatsHandler:                statsHandler,
		InventoryHandler:            inventoryHandler,
		UploadHandler:               uploadHandler,
		StoreHandler:                storeHandler,
		ImportHandler:               importHandler,
		HeroSlideHandler:            heroSlideHandler,
		FantasyCarouselHandler:      fantasyCarouselHandler,
		FAQHandler:                  faqHandler,
		MediaHandler:                mediaHandler,
		SeasonHandler:               seasonHandler,
		PlayHandler:                 playHandler,
		ReliveHandler:               reliveHandler,
		ContractHandler:             contractHandler,
		TransferHandler:             transferHandler,
		NotificationHandler:         notificationHandler,
		AppSettingHandler:           appSettingHandler,
		ClaimHandler:                claimHandler,
		CommentHandler:              commentHandler,
		DiscountHandler:             discountHandler,
		LiveHandler:                 liveHandler,
		FantasyHandler:              fantasyHandler,
		FantasyLeagueHandler:        fantasyLeagueHandler,
		FantasySquadHandler:         fantasySquadHandler,
		FantasyPayoutHandler:        fantasyPayoutHandler,
		BadgeHandler:                badgeHandler,
		TOTWHandler:                 totwHandler,
		POTWHandler:                 potwHandler,
		BroadcastHandler:            broadcastHandler,
	}
}
